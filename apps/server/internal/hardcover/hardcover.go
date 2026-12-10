// Package hardcover connects each person's own Hardcover account to Litara (ADR-0169). A person signs in with
// Hardcover's OAuth device flow (RFC 8628): Litara asks Hardcover for a short code, the person approves it on
// hardcover.app, and Litara keeps the resulting tokens encrypted. Tokens are used only for that person's own library.
// What is synced in each direction is the person's choice, and everything starts off.
package hardcover

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
)

const (
	// DefaultOAuthBase and DefaultGraphQL are Hardcover's endpoints.
	DefaultOAuthBase = "https://api.hardcover.app/oauth2"
	DefaultGraphQL   = "https://api.hardcover.app/v1/graphql"
	// Scopes are what Litara asks for: reading the catalog and the person's library, and writing their library.
	Scopes = "read:catalog read:library write:library read:me:content"

	deviceGrant  = "urn:ietf:params:oauth:grant-type:device_code"
	userAgent    = "Litara (self-hosted library; Hardcover sync)"
	maxBody      = 1 << 20
	slowDownStep = 5
	// refreshAhead refreshes an access token this long before it runs out.
	refreshAhead = time.Minute
)

// States of a person's Hardcover account as the API reports it.
const (
	StateUnavailable  = "unavailable"  // this server has no Hardcover app id
	StateDisconnected = "disconnected" // nothing connected
	StatePending      = "pending"      // a sign-in is waiting for approval on hardcover.app
	StateConnected    = "connected"
	StateReconnect    = "reconnect" // Hardcover no longer accepts the tokens; the person signs in again
)

// Service keeps each person's Hardcover connection and sync choices.
type Service struct {
	pool *pgxpool.Pool
	aead cipher.AEAD
	// ClientID is the public id of Litara's Hardcover app; empty leaves Hardcover sign-in unavailable.
	ClientID  string
	OAuthBase string
	GraphQL   string
	HTTP      *http.Client
	Now       func() time.Time
	Log       *slog.Logger
	// Pace spaces Hardcover requests in a push (negative: no spacing, for tests); PushBatch caps titles per run.
	Pace      time.Duration
	PushBatch int

	runs  pushRuns
	locks sync.Map // user id -> *sync.Mutex, so one person's sign-in is polled once at a time
}

// New derives the token key from the server secret.
func New(pool *pgxpool.Pool, serverSecret []byte, clientID string) (*Service, error) {
	if len(serverSecret) != 32 {
		return nil, errors.New("hardcover tokens need a 32-byte server secret")
	}
	mac := hmac.New(sha256.New, serverSecret)
	mac.Write([]byte("litara-hardcover-tokens-v1"))
	block, err := aes.NewCipher(mac.Sum(nil))
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Service{pool: pool, aead: aead, ClientID: strings.TrimSpace(clientID), OAuthBase: DefaultOAuthBase, GraphQL: DefaultGraphQL,
		HTTP: &http.Client{Timeout: 20 * time.Second}, Now: time.Now}, nil
}

// Available reports whether people can connect Hardcover on this server.
func (s *Service) Available() bool { return s != nil && s.ClientID != "" }

func (s *Service) lock(user uuid.UUID) func() {
	m, _ := s.locks.LoadOrStore(user, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// ---- sealing ----------------------------------------------------------------

func aad(kind string, user uuid.UUID) []byte {
	return []byte("litara-hardcover-v1|" + kind + "|" + user.String())
}

func (s *Service) seal(kind string, user uuid.UUID, plain []byte) (nonce, ct []byte, err error) {
	nonce = make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, nil, err
	}
	return nonce, s.aead.Seal(nil, nonce, plain, aad(kind, user)), nil
}

func (s *Service) open(kind string, user uuid.UUID, nonce, ct []byte) ([]byte, error) {
	if len(nonce) != s.aead.NonceSize() {
		return nil, errors.New("invalid nonce")
	}
	return s.aead.Open(nil, nonce, ct, aad(kind, user))
}

// tokenSet is what is sealed in hardcover_accounts.tokens.
type tokenSet struct {
	Access  string `json:"access"`
	Refresh string `json:"refresh,omitempty"`
}

// ---- views ------------------------------------------------------------------

// SignIn is a sign-in waiting for approval: the code to enter on Hardcover and where.
type SignIn struct {
	UserCode                string
	VerificationURI         string
	VerificationURIComplete string
	ExpiresAt               time.Time
	Interval                int
}

// Account is a person's Hardcover connection as they see it. Tokens never leave the server.
type Account struct {
	State       string
	Username    string
	ConnectedAt *time.Time
	LastError   string
	SignIn      *SignIn
	Sync        Sync
	LastSync    *LastSync
}

// Sync is what a person syncs with Hardcover in each direction.
type Sync struct {
	PushStatus, PushProgress, PushDates, PushRating, PushReview, PushOwned bool
	PullStatus, PullDates, PullRating, PullReview                          bool
}

func (s *Service) view(ctx context.Context, q *sqlcgen.Queries, user uuid.UUID, row *sqlcgen.HardcoverAccount, lastError string) (Account, error) {
	sync, err := s.sync(ctx, q, user)
	if err != nil {
		return Account{}, err
	}
	out := Account{State: StateDisconnected, LastError: lastError, Sync: sync}
	if !s.Available() {
		out.State = StateUnavailable
	}
	if row == nil {
		return out, nil
	}
	out.State = row.State
	if row.LastError != nil && out.LastError == "" {
		out.LastError = *row.LastError
	}
	if row.HardcoverUsername != nil {
		out.Username = *row.HardcoverUsername
	}
	out.ConnectedAt = row.ConnectedAt
	if out.LastSync, err = s.lastSync(ctx, q, user, row); err != nil {
		return Account{}, err
	}
	if row.State == StatePending && row.UserCode != nil && row.DeviceExpiresAt != nil {
		si := &SignIn{UserCode: *row.UserCode, ExpiresAt: *row.DeviceExpiresAt, Interval: int(row.PollInterval)}
		if row.VerificationUri != nil {
			si.VerificationURI = *row.VerificationUri
		}
		if row.VerificationFull != nil {
			si.VerificationURIComplete = *row.VerificationFull
		}
		out.SignIn = si
	}
	return out, nil
}

func (s *Service) sync(ctx context.Context, q *sqlcgen.Queries, user uuid.UUID) (Sync, error) {
	st, err := q.GetHardcoverSyncSettings(ctx, user)
	if errors.Is(err, pgx.ErrNoRows) {
		return Sync{}, nil
	}
	if err != nil {
		return Sync{}, err
	}
	return Sync{PushStatus: st.PushStatus, PushProgress: st.PushProgress, PushDates: st.PushDates, PushRating: st.PushRating,
		PushReview: st.PushReview, PushOwned: st.PushOwned, PullStatus: st.PullStatus, PullDates: st.PullDates,
		PullRating: st.PullRating, PullReview: st.PullReview}, nil
}

func (s *Service) row(ctx context.Context, q *sqlcgen.Queries, user uuid.UUID) (*sqlcgen.HardcoverAccount, error) {
	r, err := q.GetHardcoverAccount(ctx, user)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// Get returns the person's connection and sync choices.
func (s *Service) Get(ctx context.Context, user uuid.UUID) (Account, error) {
	q := sqlcgen.New(s.pool)
	r, err := s.row(ctx, q, user)
	if err != nil {
		return Account{}, err
	}
	return s.view(ctx, q, user, r, "")
}

// SetSync stores the person's sync choices. Choices can be set before connecting.
func (s *Service) SetSync(ctx context.Context, user uuid.UUID, c Sync) (Account, error) {
	q := sqlcgen.New(s.pool)
	if _, err := q.PutHardcoverSyncSettings(ctx, sqlcgen.PutHardcoverSyncSettingsParams{UserID: user, PushStatus: c.PushStatus,
		PushProgress: c.PushProgress, PushDates: c.PushDates, PushRating: c.PushRating, PushReview: c.PushReview, PushOwned: c.PushOwned,
		PullStatus: c.PullStatus, PullDates: c.PullDates, PullRating: c.PullRating, PullReview: c.PullReview}); err != nil {
		return Account{}, err
	}
	return s.Get(ctx, user)
}

// ---- sign-in ----------------------------------------------------------------

func unavailable() error {
	return apperr.New(http.StatusServiceUnavailable, "hardcover_unavailable", "Hardcover sign-in is not set up on this server.")
}

func upstream(what string) error {
	return apperr.New(http.StatusBadGateway, "hardcover_failed", "Hardcover did not answer the "+what+". Try again in a moment.")
}

// StartSignIn asks Hardcover for a device code. It replaces any earlier sign-in or connection, which is also how a
// person reconnects.
func (s *Service) StartSignIn(ctx context.Context, user uuid.UUID) (Account, error) {
	if !s.Available() {
		return Account{}, unavailable()
	}
	unlock := s.lock(user)
	defer unlock()
	var d struct {
		DeviceCode              string `json:"device_code"`
		UserCode                string `json:"user_code"`
		VerificationURI         string `json:"verification_uri"`
		VerificationURIComplete string `json:"verification_uri_complete"`
		ExpiresIn               int    `json:"expires_in"`
		Interval                int    `json:"interval"`
	}
	code, oerr, err := s.form(ctx, "/device", url.Values{"client_id": {s.ClientID}, "scope": {Scopes}}, &d)
	if err != nil || code != http.StatusOK || oerr != "" || d.DeviceCode == "" || d.UserCode == "" || !webURL(d.VerificationURI) {
		return Account{}, upstream("sign-in request")
	}
	if !webURL(d.VerificationURIComplete) {
		d.VerificationURIComplete = ""
	}
	if d.ExpiresIn <= 0 || d.ExpiresIn > 3600 {
		d.ExpiresIn = 900
	}
	if d.Interval <= 0 || d.Interval > 60 {
		d.Interval = 5
	}
	nonce, ct, err := s.seal("device", user, []byte(d.DeviceCode))
	if err != nil {
		return Account{}, err
	}
	q := sqlcgen.New(s.pool)
	exp := s.Now().Add(time.Duration(d.ExpiresIn) * time.Second)
	r, err := q.StartHardcoverSignIn(ctx, sqlcgen.StartHardcoverSignInParams{UserID: user, DeviceNonce: nonce, DeviceCode: ct,
		UserCode: &d.UserCode, VerificationUri: &d.VerificationURI, VerificationFull: nilIfEmpty(d.VerificationURIComplete),
		DeviceExpiresAt: &exp, PollInterval: int32(d.Interval)})
	if err != nil {
		return Account{}, err
	}
	return s.view(ctx, q, user, &r, "")
}

// Poll checks once whether the person has approved the sign-in. It asks Hardcover at most once per polling
// interval; a call sooner than that returns the waiting state unchanged.
func (s *Service) Poll(ctx context.Context, user uuid.UUID) (Account, error) {
	unlock := s.lock(user)
	defer unlock()
	q := sqlcgen.New(s.pool)
	r, err := s.row(ctx, q, user)
	if err != nil || r == nil || r.State != StatePending {
		if err != nil {
			return Account{}, err
		}
		return s.view(ctx, q, user, r, "")
	}
	now := s.Now()
	if r.DeviceExpiresAt == nil || !now.Before(*r.DeviceExpiresAt) {
		return s.cancelSignIn(ctx, q, user, "The sign-in code expired before it was approved. Connect again for a new code.")
	}
	interval := int(r.PollInterval)
	if r.LastPolledAt != nil && now.Before(r.LastPolledAt.Add(time.Duration(interval)*time.Second)) {
		return s.view(ctx, q, user, r, "")
	}
	if !s.Available() {
		return Account{}, unavailable()
	}
	device, err := s.open("device", user, r.DeviceNonce, r.DeviceCode)
	if err != nil {
		return s.cancelSignIn(ctx, q, user, "The sign-in could not be read on this server. Connect again.")
	}
	var t tokenReply
	code, oerr, err := s.form(ctx, "/token", url.Values{"grant_type": {deviceGrant}, "device_code": {string(device)}, "client_id": {s.ClientID}}, &t)
	switch {
	case err != nil || code >= 500:
		return Account{}, upstream("sign-in check")
	case oerr == "authorization_pending":
	case oerr == "slow_down":
		interval = min(interval+slowDownStep, 600)
	case oerr == "access_denied":
		return s.cancelSignIn(ctx, q, user, "The sign-in was declined on Hardcover.")
	case oerr == "expired_token":
		return s.cancelSignIn(ctx, q, user, "The sign-in code expired before it was approved. Connect again for a new code.")
	case oerr != "" || code != http.StatusOK || t.AccessToken == "":
		return s.cancelSignIn(ctx, q, user, "Hardcover refused the sign-in. Connect again.")
	default:
		return s.finishSignIn(ctx, q, user, t)
	}
	if err := q.NoteHardcoverPoll(ctx, sqlcgen.NoteHardcoverPollParams{UserID: user, PolledAt: &now, PollInterval: int32(interval)}); err != nil {
		return Account{}, err
	}
	if r, err = s.row(ctx, q, user); err != nil {
		return Account{}, err
	}
	return s.view(ctx, q, user, r, "")
}

func (s *Service) cancelSignIn(ctx context.Context, q *sqlcgen.Queries, user uuid.UUID, why string) (Account, error) {
	if _, err := q.DeleteHardcoverAccount(ctx, user); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return Account{}, err
	}
	return s.view(ctx, q, user, nil, why)
}

type tokenReply struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	Scope        string `json:"scope"`
}

func (s *Service) expiry(t tokenReply) *time.Time {
	if t.ExpiresIn <= 0 {
		return nil
	}
	at := s.Now().Add(time.Duration(t.ExpiresIn) * time.Second)
	return &at
}

func (s *Service) finishSignIn(ctx context.Context, q *sqlcgen.Queries, user uuid.UUID, t tokenReply) (Account, error) {
	plain, _ := json.Marshal(tokenSet{Access: t.AccessToken, Refresh: t.RefreshToken})
	nonce, ct, err := s.seal("tokens", user, plain)
	if err != nil {
		return Account{}, err
	}
	scopes := strings.TrimSpace(t.Scope)
	if scopes == "" {
		scopes = Scopes
	}
	id, name := s.me(ctx, t.AccessToken)
	// A new sign-in may be another Hardcover account: match again from scratch (ADR-0170).
	if err := q.DeleteHardcoverLinks(ctx, user); err != nil {
		return Account{}, err
	}
	r, err := q.ConnectHardcover(ctx, sqlcgen.ConnectHardcoverParams{UserID: user, TokenNonce: nonce, Tokens: ct,
		AccessExpiresAt: s.expiry(t), Scopes: clip(scopes, 512), HardcoverUserID: id, HardcoverUsername: name})
	if err != nil {
		return Account{}, err
	}
	return s.view(ctx, q, user, &r, "")
}

// me reads who the tokens belong to. It is best effort: a connection without a name still works.
func (s *Service) me(ctx context.Context, access string) (*int64, *string) {
	body, _ := json.Marshal(map[string]string{"query": "query { me { id username } }"})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.GraphQL, bytes.NewReader(body))
	if err != nil {
		return nil, nil
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Authorization", "Bearer "+access)
	resp, err := s.HTTP.Do(req)
	if err != nil {
		return nil, nil
	}
	defer resp.Body.Close()
	var reply struct {
		Data struct {
			Me json.RawMessage `json:"me"`
		} `json:"data"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&reply) != nil {
		return nil, nil
	}
	type who struct {
		ID       int64  `json:"id"`
		Username string `json:"username"`
	}
	var one who
	var many []who // Hardcover answers me as a list of one
	if json.Unmarshal(reply.Data.Me, &many) == nil && len(many) > 0 {
		one = many[0]
	} else if json.Unmarshal(reply.Data.Me, &one) != nil {
		return nil, nil
	}
	var id *int64
	if one.ID > 0 {
		id = &one.ID
	}
	return id, nilIfEmpty(clip(strings.TrimSpace(one.Username), 128))
}

// Disconnect forgets the person's tokens and asks Hardcover to revoke them. Sync choices are kept.
func (s *Service) Disconnect(ctx context.Context, user uuid.UUID) (Account, error) {
	unlock := s.lock(user)
	defer unlock()
	q := sqlcgen.New(s.pool)
	r, err := q.DeleteHardcoverAccount(ctx, user)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return Account{}, err
	}
	// The matches belong to that Hardcover account (ADR-0170).
	if derr := q.DeleteHardcoverLinks(ctx, user); derr != nil {
		return Account{}, derr
	}
	if err == nil && r.Tokens != nil && s.Available() {
		if plain, err := s.open("tokens", user, r.TokenNonce, r.Tokens); err == nil {
			var t tokenSet
			if json.Unmarshal(plain, &t) == nil {
				s.revoke(ctx, t)
			}
		}
	}
	return s.view(ctx, q, user, nil, "")
}

// revoke is best effort: forgetting the tokens here must not depend on Hardcover answering.
func (s *Service) revoke(ctx context.Context, t tokenSet) {
	v := url.Values{"client_id": {s.ClientID}, "token": {t.Access}, "token_type_hint": {"access_token"}}
	if t.Refresh != "" {
		v.Set("token", t.Refresh)
		v.Set("token_type_hint", "refresh_token")
	}
	_, _, _ = s.form(ctx, "/revoke", v, nil)
}

// AccessToken returns a current access token for the person, refreshing it when it is about to run out. When
// Hardcover refuses the refresh, the account moves to reconnect and the error says so.
func (s *Service) AccessToken(ctx context.Context, user uuid.UUID) (string, error) {
	unlock := s.lock(user)
	defer unlock()
	q := sqlcgen.New(s.pool)
	r, err := s.row(ctx, q, user)
	if err != nil {
		return "", err
	}
	if r == nil || r.State != StateConnected || r.Tokens == nil {
		return "", apperr.New(http.StatusConflict, "hardcover_not_connected", "Hardcover is not connected.")
	}
	plain, err := s.open("tokens", user, r.TokenNonce, r.Tokens)
	var t tokenSet
	if err != nil || json.Unmarshal(plain, &t) != nil || t.Access == "" {
		return "", s.needReconnect(ctx, q, user, "The Hardcover sign-in could not be read on this server. Connect again.")
	}
	if r.AccessExpiresAt == nil || s.Now().Add(refreshAhead).Before(*r.AccessExpiresAt) {
		return t.Access, nil
	}
	if t.Refresh == "" || !s.Available() {
		return "", s.needReconnect(ctx, q, user, "The Hardcover sign-in ran out. Connect again.")
	}
	var nt tokenReply
	code, oerr, err := s.form(ctx, "/token", url.Values{"grant_type": {"refresh_token"}, "refresh_token": {t.Refresh}, "client_id": {s.ClientID}}, &nt)
	if err != nil || code >= 500 {
		return "", upstream("sign-in refresh")
	}
	if oerr != "" || code != http.StatusOK || nt.AccessToken == "" {
		return "", s.needReconnect(ctx, q, user, "Hardcover no longer accepts Litara's sign-in. Connect again.")
	}
	if nt.RefreshToken == "" {
		nt.RefreshToken = t.Refresh // Hardcover may keep the same refresh token
	}
	sealed, _ := json.Marshal(tokenSet{Access: nt.AccessToken, Refresh: nt.RefreshToken})
	nonce, ct, err := s.seal("tokens", user, sealed)
	if err != nil {
		return "", err
	}
	if err := q.StoreHardcoverTokens(ctx, sqlcgen.StoreHardcoverTokensParams{UserID: user, TokenNonce: nonce, Tokens: ct, AccessExpiresAt: s.expiry(nt)}); err != nil {
		return "", err
	}
	return nt.AccessToken, nil
}

func (s *Service) needReconnect(ctx context.Context, q *sqlcgen.Queries, user uuid.UUID, why string) error {
	if err := q.MarkHardcoverReconnect(ctx, sqlcgen.MarkHardcoverReconnectParams{UserID: user, LastError: &why}); err != nil {
		return err
	}
	return apperr.New(http.StatusConflict, "hardcover_reconnect", why)
}

// ---- transport --------------------------------------------------------------

// form posts an OAuth form to Hardcover. It returns the status, the OAuth error code of a refused request, and
// decodes a successful body into out. Response bodies are never logged or returned: they can carry tokens.
func (s *Service) form(ctx context.Context, path string, v url.Values, out any) (int, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(s.OAuthBase, "/")+path, strings.NewReader(v.Encode()))
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	resp, err := s.HTTP.Do(req)
	if err != nil {
		return 0, "", errors.New("hardcover request failed")
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return resp.StatusCode, "", errors.New("hardcover reply unreadable")
	}
	if resp.StatusCode >= 400 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(body, &e)
		if e.Error == "" {
			e.Error = "http_" + strconv.Itoa(resp.StatusCode)
		}
		return resp.StatusCode, clip(e.Error, 64), nil
	}
	if out != nil && len(bytes.TrimSpace(body)) > 0 {
		if err := json.Unmarshal(body, out); err != nil {
			return resp.StatusCode, "", fmt.Errorf("hardcover reply unreadable")
		}
	}
	return resp.StatusCode, "", nil
}

func webURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" && len(raw) <= 1024
}

func nilIfEmpty(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

func clip(v string, n int) string {
	if r := []rune(v); len(r) > n {
		return string(r[:n])
	}
	return v
}
