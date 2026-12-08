package agents

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
	"github.com/deranjer/ebooker/apps/server/internal/netguard"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

const (
	codeTTL         = 5 * time.Minute
	accessTokenTTL  = time.Hour
	refreshTokenTTL = 90 * 24 * time.Hour
	maxClients      = 1000

	accessPrefix  = "lta_"
	refreshPrefix = "ltr_"
)

// ErrDisabled answers every agent endpoint while agent access is off or the public origin is unset.
var ErrDisabled = apperr.New(http.StatusNotFound, "agent_access_off", "Agent access is turned off on this server.")

// Options configure the service.
type Options struct {
	Pool *pgxpool.Pool
	// PublicOrigin (https://host) and PublicPrefix (/litara) make the issuer and the /mcp address. Agent access
	// cannot be turned on without a public origin: the OAuth issuer must not come from request headers.
	PublicOrigin string
	PublicPrefix string
	// Invoker runs /api/v1 operations for tools.
	Invoker Invoker
	// MetadataClient fetches Client ID Metadata Documents; nil builds one that contacts only public addresses.
	MetadataClient *http.Client
	Log            *slog.Logger
	Now            func() time.Time
}

// Service is agent access.
type Service struct {
	pool    *pgxpool.Pool
	q       *sqlcgen.Queries
	base    string
	invoker Invoker
	fetch   *http.Client
	log     *slog.Logger
	now     func() time.Time

	registerLimit *windowLimiter
	tokenLimit    *windowLimiter
}

// New builds the service.
func New(o Options) *Service {
	s := &Service{pool: o.Pool, q: sqlcgen.New(o.Pool), invoker: o.Invoker, fetch: o.MetadataClient, log: o.Log, now: o.Now,
		registerLimit: newWindowLimiter(10, time.Minute), tokenLimit: newWindowLimiter(60, time.Minute)}
	if o.PublicOrigin != "" {
		s.base = strings.TrimRight(o.PublicOrigin, "/") + strings.TrimRight(o.PublicPrefix, "/")
	}
	if s.fetch == nil {
		s.fetch = netguard.NewClient(netguard.Options{Timeout: 5 * time.Second, MaxRedirects: 0})
	}
	if s.log == nil {
		s.log = slog.Default()
	}
	if s.now == nil {
		s.now = func() time.Time { return time.Now().UTC() }
	}
	return s
}

// SetInvoker sets the /api/v1 runner after the HTTP handler exists.
func (s *Service) SetInvoker(i Invoker) { s.invoker = i }

// Issuer is the OAuth issuer and the base of every agent address; empty without a public origin.
func (s *Service) Issuer() string { return s.base }

// MCPURL is the address an MCP client connects to.
func (s *Service) MCPURL() string {
	if s.base == "" {
		return ""
	}
	return s.base + "/mcp"
}

// Enabled reports whether agent endpoints answer.
func (s *Service) Enabled(ctx context.Context) (bool, error) {
	if s.base == "" {
		return false, nil
	}
	st, err := s.q.GetAgentSettings(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return st.Enabled, err
}

func (s *Service) requireEnabled(ctx context.Context) error {
	on, err := s.Enabled(ctx)
	if err != nil {
		return err
	}
	if !on {
		return ErrDisabled
	}
	return nil
}

// Policy reads who may grant each capability.
func (s *Service) Policy(ctx context.Context) (Policy, error) {
	rows, err := s.q.ListAgentPolicy(ctx)
	if err != nil {
		return nil, err
	}
	p := Policy{}
	for _, r := range rows {
		p[r.Capability] = r.GrantableBy
	}
	return p, nil
}

func capabilityViews() []wire.AgentCapability {
	out := make([]wire.AgentCapability, len(Capabilities))
	for i, c := range Capabilities {
		out[i] = wire.AgentCapability{Name: c.Name, Tier: c.Tier, Title: c.Title, Description: c.Description, DefaultOn: c.DefaultOn}
	}
	return out
}

// Settings is the administrator's view.
func (s *Service) Settings(ctx context.Context) (wire.AgentAccessSettings, error) {
	on, err := s.Enabled(ctx)
	if err != nil {
		return wire.AgentAccessSettings{}, err
	}
	p, err := s.Policy(ctx)
	if err != nil {
		return wire.AgentAccessSettings{}, err
	}
	out := wire.AgentAccessSettings{Enabled: on, MCPURL: s.MCPURL(), PublicOriginSet: s.base != "", Capabilities: capabilityViews()}
	for _, c := range Capabilities {
		g := p[c.Name]
		if g == "" {
			g = GrantNobody
		}
		out.Policy = append(out.Policy, wire.AgentPolicyEntry{Capability: c.Name, GrantableBy: g})
	}
	return out, nil
}

// PutSettings changes the switch and the policy.
func (s *Service) PutSettings(ctx context.Context, admin uuid.UUID, in wire.AgentAccessWrite) (wire.AgentAccessSettings, error) {
	if in.Enabled && s.base == "" {
		return wire.AgentAccessSettings{}, apperr.New(http.StatusConflict, "public_origin_required",
			"Set LITARA_PUBLIC_ORIGIN to the address people use to reach Litara before turning on agent access; it becomes the OAuth issuer.")
	}
	for _, e := range in.Policy {
		if _, ok := Lookup(e.Capability); !ok {
			return wire.AgentAccessSettings{}, apperr.Validation("Unknown capability " + e.Capability + ".")
		}
		if !slices.Contains([]string{GrantAdmins, GrantEveryone, GrantNobody}, e.GrantableBy) {
			return wire.AgentAccessSettings{}, apperr.Validation("grantableBy must be admins, everyone or nobody.")
		}
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.SetAgentEnabled(ctx, sqlcgen.SetAgentEnabledParams{Enabled: in.Enabled, UpdatedBy: uuid.NullUUID{UUID: admin, Valid: true}}); err != nil {
			return err
		}
		for _, e := range in.Policy {
			if err := q.SetAgentPolicy(ctx, sqlcgen.SetAgentPolicyParams{Capability: e.Capability, GrantableBy: e.GrantableBy}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return wire.AgentAccessSettings{}, err
	}
	return s.Settings(ctx)
}

// Connections lists connections: one person's, or everyone's when user is nil.
func (s *Service) Connections(ctx context.Context, user *uuid.UUID) (wire.AgentConnectionList, error) {
	arg := uuid.NullUUID{}
	if user != nil {
		arg = uuid.NullUUID{UUID: *user, Valid: true}
	}
	rows, err := s.q.ListAgentConnections(ctx, arg)
	if err != nil {
		return wire.AgentConnectionList{}, err
	}
	p, err := s.Policy(ctx)
	if err != nil {
		return wire.AgentConnectionList{}, err
	}
	admins := map[uuid.UUID]bool{}
	out := wire.AgentConnectionList{Items: []wire.AgentConnection{}, Capabilities: capabilityViews()}
	for _, r := range rows {
		isAdmin, ok := admins[r.UserID]
		if !ok {
			if err := s.pool.QueryRow(ctx, `SELECT is_admin AND active FROM users WHERE id = $1`, r.UserID).Scan(&isAdmin); err != nil {
				return wire.AgentConnectionList{}, err
			}
			admins[r.UserID] = isAdmin
		}
		c := wire.AgentConnection{ID: r.ID.String(), ClientName: r.ClientName, Verified: r.MetadataUrl != nil, UserID: r.UserID.String(),
			Username: r.Username, DisplayName: r.DisplayName, Capabilities: r.Scopes, Effective: Effective(r.Scopes, p, isAdmin),
			CreatedAt: r.CreatedAt.UTC().Format(time.RFC3339)}
		if r.ClientUri != nil {
			c.ClientURI = *r.ClientUri
		}
		if r.LastUsedAt != nil {
			c.LastUsedAt = r.LastUsedAt.UTC().Format(time.RFC3339)
		}
		out.Items = append(out.Items, c)
	}
	return out, nil
}

// Revoke ends a connection and its tokens. owner, when set, limits it to that person's own connections.
func (s *Service) Revoke(ctx context.Context, actor uuid.UUID, id uuid.UUID, owner *uuid.UUID) error {
	var g sqlcgen.OauthGrant
	var err error
	if owner != nil {
		g, err = s.q.DeleteOwnOAuthGrant(ctx, sqlcgen.DeleteOwnOAuthGrantParams{ID: id, UserID: *owner})
	} else {
		g, err = s.q.DeleteOAuthGrant(ctx, id)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.ErrNotFound
	}
	if err != nil {
		return err
	}
	who := "by its owner"
	if actor != g.UserID {
		who = "by an administrator"
	}
	s.event(ctx, g.UserID, g.ID, s.clientName(ctx, g.ClientID), "connection_revoked", "Revoked "+who+".")
	return nil
}

// Narrow keeps only some of a person's own connection's capabilities.
func (s *Service) Narrow(ctx context.Context, owner, id uuid.UUID, caps []string) (wire.AgentConnection, error) {
	g, err := s.q.GetOAuthGrant(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && g.UserID != owner) {
		return wire.AgentConnection{}, apperr.ErrNotFound
	}
	if err != nil {
		return wire.AgentConnection{}, err
	}
	kept := []string{}
	for _, c := range caps {
		if !slices.Contains(g.Scopes, c) {
			return wire.AgentConnection{}, apperr.Validation("A connection can only be narrowed here; to add " + c + ", connect the app again and approve it.")
		}
		if !slices.Contains(kept, c) {
			kept = append(kept, c)
		}
	}
	if _, err := s.q.SetGrantScopes(ctx, sqlcgen.SetGrantScopesParams{ID: id, Scopes: kept}); err != nil {
		return wire.AgentConnection{}, err
	}
	s.event(ctx, owner, id, s.clientName(ctx, g.ClientID), "connection_narrowed", "Capabilities now: "+strings.Join(kept, ", ")+".")
	list, err := s.Connections(ctx, &owner)
	if err != nil {
		return wire.AgentConnection{}, err
	}
	for _, c := range list.Items {
		if c.ID == id.String() {
			return c, nil
		}
	}
	return wire.AgentConnection{}, apperr.ErrNotFound
}

func (s *Service) clientName(ctx context.Context, id uuid.UUID) string {
	c, err := s.q.GetOAuthClient(ctx, id)
	if err != nil {
		return "MCP client"
	}
	return c.Name
}

// ---- tokens ---------------------------------------------------------------

// Identity is who an MCP call acts for, resolved fresh on every request.
type Identity struct {
	UserID     uuid.UUID
	GrantID    uuid.UUID
	ClientName string
	IsAdmin    bool
	// Capabilities are the effective ones: granted, allowed by the policy, and allowed by the person's role now.
	Capabilities []string
}

// Can reports whether the identity holds a capability.
func (id *Identity) Can(capability string) bool { return slices.Contains(id.Capabilities, capability) }

var errInvalidToken = errors.New("invalid or expired token")

// Authenticate resolves an MCP access token.
func (s *Service) Authenticate(ctx context.Context, token string) (*Identity, time.Time, error) {
	if !strings.HasPrefix(token, accessPrefix) {
		return nil, time.Time{}, errInvalidToken
	}
	t, err := s.q.GetOAuthToken(ctx, hashToken(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, time.Time{}, errInvalidToken
	}
	if err != nil {
		return nil, time.Time{}, err
	}
	if t.Kind != "access" || !s.now().Before(t.ExpiresAt) || !t.UserActive {
		return nil, time.Time{}, errInvalidToken
	}
	p, err := s.Policy(ctx)
	if err != nil {
		return nil, time.Time{}, err
	}
	_ = s.q.TouchOAuthGrant(ctx, t.GrantID)
	return &Identity{UserID: t.UserID, GrantID: t.GrantID, ClientName: t.ClientName, IsAdmin: t.UserIsAdmin,
		Capabilities: Effective(t.Scopes, p, t.UserIsAdmin)}, t.ExpiresAt, nil
}

func hashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

func randomToken(prefix string) (plain string, hash []byte) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	plain = prefix + base64.RawURLEncoding.EncodeToString(b)
	return plain, hashToken(plain)
}

// ---- audit ----------------------------------------------------------------

// Audit records one changing or refused call.
func (s *Service) Audit(ctx context.Context, id *Identity, action, capability string, targets map[string]string, summary, outcome, detail string, took time.Duration) {
	t, _ := json.Marshal(targets)
	if targets == nil {
		t = []byte("{}")
	}
	var cp *string
	if capability != "" {
		cp = &capability
	}
	err := s.q.InsertAgentAudit(context.WithoutCancel(ctx), sqlcgen.InsertAgentAuditParams{
		UserID: uuid.NullUUID{UUID: id.UserID, Valid: true}, GrantID: uuid.NullUUID{UUID: id.GrantID, Valid: true},
		ClientName: id.ClientName, Action: action, Capability: cp, Targets: t, Summary: clip(summary, 500), Outcome: outcome,
		Detail: clip(detail, 500), DurationMs: int32(min(took.Milliseconds(), 1<<31-1))})
	if err != nil {
		s.log.Warn("agent audit write failed", "action", action, "error", err)
	}
}

func (s *Service) event(ctx context.Context, user, grant uuid.UUID, client, action, detail string) {
	s.Audit(ctx, &Identity{UserID: user, GrantID: grant, ClientName: client}, action, "", nil, "", "event", detail, 0)
}

// CountRead counts one read call.
func (s *Service) CountRead(ctx context.Context, id *Identity, tool string) {
	if err := s.q.CountAgentRead(context.WithoutCancel(ctx), sqlcgen.CountAgentReadParams{GrantID: id.GrantID, Tool: tool}); err != nil {
		s.log.Warn("agent read count failed", "tool", tool, "error", err)
	}
}

// Prune drops audit rows and read counts older than 90 days, and expired codes and tokens.
func (s *Service) Prune(ctx context.Context) error {
	if _, err := s.q.PruneAgentAudit(ctx); err != nil {
		return err
	}
	if _, err := s.q.PruneAgentReadCounts(ctx); err != nil {
		return err
	}
	if err := s.q.DeleteExpiredOAuthCodes(ctx); err != nil {
		return err
	}
	return s.q.DeleteExpiredOAuthTokens(ctx)
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}
