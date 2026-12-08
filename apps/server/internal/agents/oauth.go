package agents

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// Mount adds the OAuth 2.1 authorization server's public endpoints (discovery, registration, token, revocation).
// The consent decision is an /api/v1 operation that needs a person's browser session. Every endpoint answers 404
// while agent access is off.
func (s *Service) Mount(mux *http.ServeMux) {
	mux.HandleFunc("GET /.well-known/oauth-protected-resource", s.gate(s.protectedResource))
	mux.HandleFunc("GET /.well-known/oauth-protected-resource/mcp", s.gate(s.protectedResource))
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", s.gate(s.serverMetadata))
	mux.HandleFunc("POST /oauth/register", s.gate(limit(s.registerLimit, s.register)))
	mux.HandleFunc("POST /oauth/token", s.gate(limit(s.tokenLimit, s.token)))
	mux.HandleFunc("POST /oauth/revoke", s.gate(limit(s.tokenLimit, s.revoke)))
	for _, p := range []string{"/.well-known/oauth-protected-resource", "/.well-known/oauth-protected-resource/mcp",
		"/.well-known/oauth-authorization-server", "/oauth/register", "/oauth/token", "/oauth/revoke"} {
		mux.HandleFunc("OPTIONS "+p, s.gate(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	}
}

// gate answers 404 while agent access is off, and adds CORS for browser-based MCP clients. These endpoints take no
// cookies, so a wildcard origin exposes nothing.
func (s *Service) gate(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		on, err := s.Enabled(r.Context())
		if err != nil {
			writeOAuthError(w, http.StatusServiceUnavailable, "temporarily_unavailable", "try again shortly")
			return
		}
		if !on {
			http.NotFound(w, r)
			return
		}
		h := w.Header()
		h.Set("Access-Control-Allow-Origin", "*")
		h.Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		h.Set("Access-Control-Allow-Headers", "Content-Type, Authorization, MCP-Protocol-Version")
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		next(w, r)
	}
}

func limit(l *windowLimiter, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
		if !l.Allow(host) {
			w.Header().Set("Retry-After", "60")
			writeOAuthError(w, http.StatusTooManyRequests, "rate_limited", "too many requests; try again in a minute")
			return
		}
		next(w, r)
	}
}

// ResourceMetadataURL is where /mcp's 401 challenge points (RFC 9728).
func (s *Service) ResourceMetadataURL() string {
	return s.base + "/.well-known/oauth-protected-resource/mcp"
}

func (s *Service) protectedResource(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"resource":                 s.MCPURL(),
		"authorization_servers":    []string{s.base},
		"scopes_supported":         Names(),
		"bearer_methods_supported": []string{"header"},
		"resource_name":            "Litara",
	})
}

func (s *Service) serverMetadata(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                         s.base,
		"authorization_endpoint":                         s.base + "/oauth/authorize",
		"token_endpoint":                                 s.base + "/oauth/token",
		"registration_endpoint":                          s.base + "/oauth/register",
		"revocation_endpoint":                            s.base + "/oauth/revoke",
		"scopes_supported":                               append(Names(), OfflineAccess),
		"response_types_supported":                       []string{"code"},
		"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":               []string{"S256"},
		"token_endpoint_auth_methods_supported":          []string{"none"},
		"authorization_response_iss_parameter_supported": true,
		"client_id_metadata_document_supported":          true,
	})
}

// ---- clients: dynamic registration (RFC 7591) and Client ID Metadata Documents ----

type clientMetadata struct {
	ClientID     string   `json:"client_id"`
	ClientName   string   `json:"client_name"`
	ClientURI    string   `json:"client_uri"`
	RedirectURIs []string `json:"redirect_uris"`
}

func cleanClient(m clientMetadata) (clientMetadata, error) {
	if len(m.RedirectURIs) == 0 || len(m.RedirectURIs) > 10 {
		return m, errors.New("redirect_uris must list 1 to 10 URIs")
	}
	for _, u := range m.RedirectURIs {
		if err := validateRedirectURI(u); err != nil {
			return m, err
		}
	}
	m.ClientName = strings.TrimSpace(m.ClientName)
	if m.ClientName == "" {
		m.ClientName = "MCP client"
	}
	m.ClientName = clip(m.ClientName, 100)
	if m.ClientURI != "" {
		if u, err := url.Parse(m.ClientURI); err != nil || u.Scheme != "https" || u.Host == "" {
			m.ClientURI = ""
		}
	}
	return m, nil
}

func (s *Service) register(w http.ResponseWriter, r *http.Request) {
	var req clientMetadata
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_client_metadata", "invalid JSON body")
		return
	}
	m, err := cleanClient(req)
	if err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_redirect_uri", err.Error())
		return
	}
	ctx := r.Context()
	// Registration is open, so keep the table bounded.
	_ = s.q.DeleteStaleOAuthClients(ctx)
	_ = s.q.DeleteExpiredOAuthCodes(ctx)
	if n, err := s.q.CountOAuthClients(ctx); err == nil && n >= maxClients {
		writeOAuthError(w, http.StatusServiceUnavailable, "temporarily_unavailable", "too many registered clients")
		return
	}
	var uri *string
	if m.ClientURI != "" {
		uri = &m.ClientURI
	}
	c, err := s.q.CreateOAuthClient(ctx, sqlcgen.CreateOAuthClientParams{Name: m.ClientName, ClientUri: uri, RedirectUris: m.RedirectURIs})
	if err != nil {
		writeOAuthError(w, http.StatusInternalServerError, "server_error", "could not register the client")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"client_id": c.ID.String(), "client_name": c.Name, "client_id_issued_at": c.CreatedAt.Unix(),
		"redirect_uris": c.RedirectUris, "grant_types": []string{"authorization_code", "refresh_token"},
		"response_types": []string{"code"}, "token_endpoint_auth_method": "none",
	})
}

// metadataTTL is how long a fetched Client ID Metadata Document is trusted before it is fetched again.
const metadataTTL = time.Hour

// resolveClient finds a client by its id: a registered UUID, or the https URL of a Client ID Metadata Document,
// which is fetched (public addresses only) and cached.
func (s *Service) resolveClient(ctx context.Context, clientID string) (sqlcgen.OauthClient, error) {
	if id, err := uuid.Parse(clientID); err == nil {
		c, err := s.q.GetOAuthClient(ctx, id)
		if err != nil {
			return c, errors.New("unknown client")
		}
		return c, nil
	}
	u, err := url.Parse(clientID)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.Path == "" || u.Path == "/" || u.Fragment != "" || u.User != nil {
		return sqlcgen.OauthClient{}, errors.New("unknown client")
	}
	if c, err := s.q.GetOAuthClientByMetadataURL(ctx, &clientID); err == nil && c.FetchedAt != nil && s.now().Sub(*c.FetchedAt) < metadataTTL {
		return c, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, clientID, nil)
	if err != nil {
		return sqlcgen.OauthClient{}, errors.New("unknown client")
	}
	req.Header.Set("Accept", "application/json")
	resp, err := s.fetch.Do(req)
	if err != nil {
		return sqlcgen.OauthClient{}, errors.New("the client's metadata document could not be fetched")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return sqlcgen.OauthClient{}, errors.New("the client's metadata document could not be fetched")
	}
	var m clientMetadata
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&m); err != nil {
		return sqlcgen.OauthClient{}, errors.New("the client's metadata document is not valid JSON")
	}
	if m.ClientID != clientID {
		return sqlcgen.OauthClient{}, errors.New("the client's metadata document names a different client_id")
	}
	if m, err = cleanClient(m); err != nil {
		return sqlcgen.OauthClient{}, err
	}
	var uri *string
	if m.ClientURI != "" {
		uri = &m.ClientURI
	}
	return s.q.UpsertMetadataClient(ctx, sqlcgen.UpsertMetadataClientParams{MetadataUrl: &clientID, Name: m.ClientName, ClientUri: uri, RedirectUris: m.RedirectURIs})
}

var loopbackHosts = []string{"localhost", "127.0.0.1", "::1"}

func validateRedirectURI(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Fragment != "" || u.User != nil {
		return errors.New("redirect URIs must be absolute, without credentials or a fragment")
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		if u.Host == "" {
			return errors.New("a redirect URI needs a host")
		}
	case "http":
		if !slices.Contains(loopbackHosts, u.Hostname()) {
			return errors.New("http redirect URIs are allowed only for localhost")
		}
	case "javascript", "data", "file", "vbscript", "blob", "about", "ftp", "ws", "wss":
		return errors.New("unsupported redirect URI scheme")
	}
	return nil
}

// redirectAllowed matches exactly, except that loopback http URIs may differ in port (RFC 8252 section 7.3).
func redirectAllowed(registered []string, got string) bool {
	if slices.Contains(registered, got) {
		return true
	}
	g, err := url.Parse(got)
	if err != nil || g.Scheme != "http" || !slices.Contains(loopbackHosts, g.Hostname()) {
		return false
	}
	for _, reg := range registered {
		u, err := url.Parse(reg)
		if err != nil || u.Scheme != "http" || u.Hostname() != g.Hostname() {
			continue
		}
		if u.Path == g.Path && u.RawQuery == g.RawQuery {
			return true
		}
	}
	return false
}

// ---- consent (the authorization endpoint's decision) ----

type validated struct {
	client    sqlcgen.OauthClient
	requested []string // the capabilities the client asked for
	all       bool     // it asked for none in particular
}

func (s *Service) validate(ctx context.Context, a wire.AgentAuthorizationRequest) (*validated, error) {
	if err := s.requireEnabled(ctx); err != nil {
		return nil, err
	}
	bad := func(msg string) error { return apperr.New(http.StatusBadRequest, "invalid_authorization_request", msg) }
	client, err := s.resolveClient(ctx, a.ClientID)
	if err != nil {
		return nil, bad(capitalize(err.Error()) + ".")
	}
	if !redirectAllowed(client.RedirectUris, a.RedirectURI) {
		return nil, bad("The redirect URI does not match the client's registration.")
	}
	if a.ResponseType != "code" {
		return nil, bad("response_type must be code.")
	}
	if a.CodeChallengeMethod != "S256" || len(a.CodeChallenge) < 43 || len(a.CodeChallenge) > 128 {
		return nil, bad("PKCE with code_challenge_method=S256 is required.")
	}
	if a.Resource != "" && strings.TrimRight(a.Resource, "/") != s.base && strings.TrimRight(a.Resource, "/") != s.MCPURL() {
		return nil, bad("Unknown resource.")
	}
	caps, all := ParseScope(a.Scope)
	return &validated{client: client, requested: caps, all: all}, nil
}

func (v *validated) asks(capability string) bool {
	return v.all || slices.Contains(v.requested, capability)
}

// Consent is what the consent page shows for an authorization request.
func (s *Service) Consent(ctx context.Context, user uuid.UUID, isAdmin bool, a wire.AgentAuthorizationRequest) (wire.AgentConsent, error) {
	v, err := s.validate(ctx, a)
	if err != nil {
		return wire.AgentConsent{}, err
	}
	p, err := s.Policy(ctx)
	if err != nil {
		return wire.AgentConsent{}, err
	}
	out := wire.AgentConsent{ClientName: v.client.Name, Verified: v.client.MetadataUrl != nil, RedirectHost: redirectHost(a.RedirectURI)}
	if v.client.ClientUri != nil {
		out.ClientURI = *v.client.ClientUri
	}
	for i, c := range Capabilities {
		out.Capabilities = append(out.Capabilities, wire.AgentConsentCapability{AgentCapability: capabilityViews()[i],
			Requested: v.asks(c.Name), Grantable: p.Allows(c.Name, isAdmin)})
	}
	return out, nil
}

func redirectHost(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if u.Host == "" {
		return u.Scheme + "://"
	}
	return u.Host
}

// Decide records the person's decision and returns where to send the browser.
func (s *Service) Decide(ctx context.Context, user uuid.UUID, isAdmin bool, d wire.AgentAuthorizationDecision) (wire.AgentAuthorizationResult, error) {
	v, err := s.validate(ctx, d.AgentAuthorizationRequest)
	if err != nil {
		return wire.AgentAuthorizationResult{}, err
	}
	target, _ := url.Parse(d.RedirectURI)
	params := target.Query()
	if d.State != "" {
		params.Set("state", d.State)
	}
	params.Set("iss", s.base)
	if !d.Approve {
		params.Set("error", "access_denied")
		target.RawQuery = params.Encode()
		return wire.AgentAuthorizationResult{RedirectURL: target.String()}, nil
	}
	p, err := s.Policy(ctx)
	if err != nil {
		return wire.AgentAuthorizationResult{}, err
	}
	caps := []string{}
	for _, c := range d.Capabilities {
		if _, ok := Lookup(c); !ok {
			return wire.AgentAuthorizationResult{}, apperr.Validation("Unknown capability " + c + ".")
		}
		if !v.asks(c) {
			return wire.AgentAuthorizationResult{}, apperr.Validation("The app did not ask for " + c + ".")
		}
		if !p.Allows(c, isAdmin) {
			return wire.AgentAuthorizationResult{}, apperr.New(http.StatusForbidden, "capability_not_grantable", "You are not allowed to grant "+c+".")
		}
		if !slices.Contains(caps, c) {
			caps = append(caps, c)
		}
	}
	if len(caps) == 0 {
		return wire.AgentAuthorizationResult{}, apperr.Validation("Choose at least one capability, or deny the request.")
	}
	code, hash := randomToken("")
	if err := s.q.CreateOAuthCode(ctx, sqlcgen.CreateOAuthCodeParams{CodeHash: hash, ClientID: v.client.ID, UserID: user,
		RedirectUri: d.RedirectURI, CodeChallenge: d.CodeChallenge, Scopes: caps, ExpiresAt: s.now().Add(codeTTL)}); err != nil {
		return wire.AgentAuthorizationResult{}, err
	}
	params.Set("code", code)
	target.RawQuery = params.Encode()
	return wire.AgentAuthorizationResult{RedirectURL: target.String()}, nil
}

// ---- token endpoint ----

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
}

func (s *Service) token(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", "invalid form body")
		return
	}
	clientID := r.PostForm.Get("client_id")
	if u, _, ok := r.BasicAuth(); ok && clientID == "" {
		clientID = u
	}
	client, err := s.resolveClient(r.Context(), clientID)
	if err != nil {
		writeOAuthError(w, http.StatusUnauthorized, "invalid_client", "unknown client")
		return
	}
	switch r.PostForm.Get("grant_type") {
	case "authorization_code":
		s.exchangeCode(w, r, client)
	case "refresh_token":
		s.refresh(w, r, client)
	default:
		writeOAuthError(w, http.StatusBadRequest, "unsupported_grant_type", "use authorization_code or refresh_token")
	}
}

func (s *Service) exchangeCode(w http.ResponseWriter, r *http.Request, client sqlcgen.OauthClient) {
	ctx := r.Context()
	code, err := s.q.ConsumeOAuthCode(ctx, hashToken(r.PostForm.Get("code")))
	if err != nil || !s.now().Before(code.ExpiresAt) || code.ClientID != client.ID {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "invalid or expired code")
		return
	}
	if r.PostForm.Get("redirect_uri") != code.RedirectUri {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "redirect_uri does not match the authorization request")
		return
	}
	verifier := r.PostForm.Get("code_verifier")
	sum := sha256.Sum256([]byte(verifier))
	computed := base64.RawURLEncoding.EncodeToString(sum[:])
	if len(verifier) < 43 || len(verifier) > 128 || subtle.ConstantTimeCompare([]byte(computed), []byte(code.CodeChallenge)) != 1 {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "PKCE verification failed")
		return
	}
	var resp tokenResponse
	var grant sqlcgen.OauthGrant
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		var err error
		if grant, err = q.UpsertOAuthGrant(ctx, sqlcgen.UpsertOAuthGrantParams{ClientID: code.ClientID, UserID: code.UserID, Scopes: code.Scopes}); err != nil {
			return err
		}
		if err := q.DeleteGrantTokens(ctx, grant.ID); err != nil {
			return err
		}
		resp, err = s.issueTokens(ctx, q, grant.ID, code.Scopes)
		return err
	})
	if err != nil {
		writeOAuthError(w, http.StatusInternalServerError, "server_error", "could not issue tokens")
		return
	}
	s.event(ctx, code.UserID, grant.ID, client.Name, "connection_approved", "Capabilities: "+strings.Join(code.Scopes, ", ")+".")
	writeJSON(w, http.StatusOK, resp)
}

func (s *Service) refresh(w http.ResponseWriter, r *http.Request, client sqlcgen.OauthClient) {
	ctx := r.Context()
	presented := r.PostForm.Get("refresh_token")
	t, err := s.q.GetOAuthToken(ctx, hashToken(presented))
	if err != nil || t.Kind != "refresh" || t.ClientID != client.ID || !s.now().Before(t.ExpiresAt) || !t.UserActive {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "invalid or expired refresh token")
		return
	}
	if t.UsedAt != nil {
		// A rotated refresh token came back: someone else may hold a copy. End the whole connection.
		_, _ = s.q.DeleteOAuthGrant(ctx, t.GrantID)
		s.event(ctx, t.UserID, t.GrantID, t.ClientName, "refresh_reuse", "A used refresh token was presented again; the connection was ended.")
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "refresh token reuse detected; connect again")
		return
	}
	scopes := t.Scopes
	if req := strings.Fields(r.PostForm.Get("scope")); len(req) > 0 {
		narrowed := []string{}
		for _, sc := range scopes {
			if slices.Contains(req, sc) {
				narrowed = append(narrowed, sc)
			}
		}
		if len(narrowed) == 0 {
			writeOAuthError(w, http.StatusBadRequest, "invalid_scope", "scope exceeds the original grant")
			return
		}
		scopes = narrowed
	}
	var resp tokenResponse
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		n, err := q.MarkRefreshUsed(ctx, t.TokenHash)
		if err != nil {
			return err
		}
		if n != 1 {
			return errRaced
		}
		if err := q.DeleteExpiredOAuthTokens(ctx); err != nil {
			return err
		}
		resp, err = s.issueTokens(ctx, q, t.GrantID, scopes)
		return err
	})
	if errors.Is(err, errRaced) {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "invalid or expired refresh token")
		return
	}
	if err != nil {
		writeOAuthError(w, http.StatusInternalServerError, "server_error", "could not issue tokens")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

var errRaced = errors.New("refresh token already used")

func (s *Service) issueTokens(ctx context.Context, q *sqlcgen.Queries, grant uuid.UUID, scopes []string) (tokenResponse, error) {
	access, accessHash := randomToken(accessPrefix)
	refresh, refreshHash := randomToken(refreshPrefix)
	now := s.now()
	if err := q.CreateOAuthToken(ctx, sqlcgen.CreateOAuthTokenParams{TokenHash: accessHash, GrantID: grant, Kind: "access", ExpiresAt: now.Add(accessTokenTTL)}); err != nil {
		return tokenResponse{}, err
	}
	if err := q.CreateOAuthToken(ctx, sqlcgen.CreateOAuthTokenParams{TokenHash: refreshHash, GrantID: grant, Kind: "refresh", ExpiresAt: now.Add(refreshTokenTTL)}); err != nil {
		return tokenResponse{}, err
	}
	return tokenResponse{AccessToken: access, TokenType: "Bearer", ExpiresIn: int(accessTokenTTL.Seconds()),
		RefreshToken: refresh, Scope: strings.Join(scopes, " ")}, nil
}

// revoke implements RFC 7009: revoking either token of a connection ends the whole connection. Unknown tokens are
// not an error.
func (s *Service) revoke(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err == nil {
		if t, err := s.q.GetOAuthToken(r.Context(), hashToken(r.PostForm.Get("token"))); err == nil {
			if _, err := s.q.DeleteOAuthGrant(r.Context(), t.GrantID); err == nil {
				s.event(r.Context(), t.UserID, t.GrantID, t.ClientName, "connection_revoked", "Revoked by the app.")
			}
		}
	}
	w.WriteHeader(http.StatusOK)
}

// ---- helpers ----

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeOAuthError(w http.ResponseWriter, status int, code, desc string) {
	writeJSON(w, status, map[string]string{"error": code, "error_description": desc})
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// windowLimiter allows n requests per key per window.
type windowLimiter struct {
	mu     sync.Mutex
	n      int
	window time.Duration
	hits   map[string][]time.Time
}

func newWindowLimiter(n int, window time.Duration) *windowLimiter {
	return &windowLimiter{n: n, window: window, hits: map[string][]time.Time{}}
}

func (l *windowLimiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if len(l.hits) > 10000 {
		l.hits = map[string][]time.Time{}
	}
	kept := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if now.Sub(t) < l.window {
			kept = append(kept, t)
		}
	}
	if len(kept) >= l.n {
		l.hits[key] = kept
		return false
	}
	l.hits[key] = append(kept, now)
	return true
}
