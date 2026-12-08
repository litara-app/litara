package httpapi_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/deranjer/ebooker/apps/server/internal/apitest"
	"github.com/deranjer/ebooker/apps/server/internal/httpapi"
	"github.com/deranjer/ebooker/apps/server/internal/seed"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// agentClient is a test MCP client's OAuth state.
type agentClient struct {
	id, redirect, verifier, challenge string
}

func newAgentClient(t *testing.T, e *apitest.Env) agentClient {
	t.Helper()
	body := `{"client_name":"Test agent","redirect_uris":["http://127.0.0.1:33418/callback"]}`
	resp, err := http.Post(e.Server.URL+"/oauth/register", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("register: %d %s", resp.StatusCode, b)
	}
	var reg struct {
		ClientID string `json:"client_id"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&reg)
	verifier := strings.Repeat("v", 50)
	sum := sha256.Sum256([]byte(verifier))
	return agentClient{id: reg.ClientID, redirect: "http://127.0.0.1:40001/callback", verifier: verifier,
		challenge: base64.RawURLEncoding.EncodeToString(sum[:])}
}

func (c agentClient) request(scope string) wire.AgentAuthorizationRequest {
	return wire.AgentAuthorizationRequest{ClientID: c.id, RedirectURI: c.redirect, ResponseType: "code",
		CodeChallenge: c.challenge, CodeChallengeMethod: "S256", Scope: scope, State: "xyz"}
}

// webSession signs a person in through the browser flow and returns the headers its unsafe requests need.
func webSession(t *testing.T, e *apitest.Env, username string) []string {
	t.Helper()
	origin := e.Server.URL
	r := e.Do("POST", "/auth/web/login", "", wire.Login{Username: username, Password: e.Password, DeviceName: "Browser"}, "Origin", origin)
	status(t, r, 200, "")
	cookie := strings.SplitN(r.Header.Get("Set-Cookie"), ";", 2)[0]
	var bs wire.BrowserSession
	e.Do("GET", "/auth/web/session", "", nil, "Cookie", cookie).JSON(t, &bs)
	return []string{"Cookie", cookie, "X-CSRF-Token", bs.CSRFToken, "Origin", origin}
}

type tokens struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Scope   string `json:"scope"`
	Error   string `json:"error"`
}

func tokenCall(t *testing.T, e *apitest.Env, form url.Values) (int, tokens) {
	t.Helper()
	resp, err := http.PostForm(e.Server.URL+"/oauth/token", form)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var tk tokens
	_ = json.NewDecoder(resp.Body).Decode(&tk)
	return resp.StatusCode, tk
}

// connect runs consent and the code exchange.
func connect(t *testing.T, e *apitest.Env, c agentClient, web []string, caps ...string) tokens {
	t.Helper()
	r := e.Do("POST", "/agent-authorizations", "", wire.AgentAuthorizationDecision{AgentAuthorizationRequest: c.request(""), Approve: true, Capabilities: caps}, web...)
	status(t, r, 200, "")
	var res wire.AgentAuthorizationResult
	r.JSON(t, &res)
	u, _ := url.Parse(res.RedirectURL)
	if u.Query().Get("state") != "xyz" || u.Query().Get("iss") != e.Cfg.PublicOrigin || u.Query().Get("code") == "" {
		t.Fatalf("redirect: %s", res.RedirectURL)
	}
	code, tk := tokenCall(t, e, url.Values{"grant_type": {"authorization_code"}, "client_id": {c.id}, "code": {u.Query().Get("code")},
		"redirect_uri": {c.redirect}, "code_verifier": {c.verifier}})
	if code != 200 || tk.Access == "" {
		t.Fatalf("exchange: %d %+v", code, tk)
	}
	return tk
}

type bearer struct {
	token string
	base  http.RoundTripper
}

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return b.base.RoundTrip(r)
}

func mcpSession(t *testing.T, e *apitest.Env, token string) *mcp.ClientSession {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "litara-test", Version: "1"}, nil)
	tr := &mcp.StreamableClientTransport{Endpoint: e.Server.URL + "/mcp", HTTPClient: &http.Client{Transport: bearer{token, http.DefaultTransport}}}
	s, err := client.Connect(context.Background(), tr, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func toolNames(t *testing.T, s *mcp.ClientSession) []string {
	t.Helper()
	res, err := s.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tl := range res.Tools {
		names = append(names, tl.Name)
	}
	slices.Sort(names)
	return names
}

func callTool(t *testing.T, s *mcp.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	text := ""
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			text += tc.Text
		}
	}
	return text, res.IsError
}

func TestAgentAccessIsOffUntilAnAdminTurnsItOn(t *testing.T) {
	e := apitest.New(t, apitest.Options{Cfg: httpapi.APIConfig{DevInsecureHTTP: true}})
	for _, p := range []string{"/mcp", "/.well-known/oauth-authorization-server", "/.well-known/oauth-protected-resource/mcp"} {
		resp, err := http.Get(e.Server.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("%s while off: %d", p, resp.StatusCode)
		}
	}
	admin := e.Login(seed.AdminName, "cli").AccessToken
	user := e.Login(seed.UserAName, "phone").AccessToken
	var st wire.AgentAccessSettings
	e.Do("GET", "/admin/agent-access", admin, nil).JSON(t, &st)
	if st.Enabled || !st.PublicOriginSet || st.MCPURL != e.Cfg.PublicOrigin+"/mcp" || len(st.Policy) != 9 {
		t.Fatalf("settings: %+v", st)
	}
	status(t, e.Do("PUT", "/admin/agent-access", user, wire.AgentAccessWrite{Enabled: true}), 403, "admin_required")
	status(t, e.Do("PUT", "/admin/agent-access", admin, wire.AgentAccessWrite{Enabled: true}), 200, "")

	resp, err := http.Get(e.Server.URL + "/.well-known/oauth-authorization-server")
	if err != nil {
		t.Fatal(err)
	}
	var meta map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&meta)
	resp.Body.Close()
	if meta["issuer"] != e.Cfg.PublicOrigin || meta["client_id_metadata_document_supported"] != true {
		t.Fatalf("metadata: %v", meta)
	}

	// /mcp challenges with the resource metadata address (RFC 9728).
	resp, err = http.Post(e.Server.URL+"/mcp", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 401 || !strings.Contains(resp.Header.Get("WWW-Authenticate"), "/.well-known/oauth-protected-resource/mcp") {
		t.Fatalf("challenge: %d %q", resp.StatusCode, resp.Header.Get("WWW-Authenticate"))
	}
}

func TestAgentConnectionCapabilitiesAndRevocation(t *testing.T) {
	e := apitest.New(t, apitest.Options{Cfg: httpapi.APIConfig{DevInsecureHTTP: true}})
	admin := e.Login(seed.AdminName, "cli").AccessToken
	status(t, e.Do("PUT", "/admin/agent-access", admin, wire.AgentAccessWrite{Enabled: true}), 200, "")
	c := newAgentClient(t, e)
	web := webSession(t, e, seed.AdminName)

	var consent wire.AgentConsent
	r := e.Do("POST", "/agent-authorizations/info", "", c.request("library:read upkeep:read offline_access"), web...)
	status(t, r, 200, "")
	r.JSON(t, &consent)
	if consent.ClientName != "Test agent" || consent.Verified || consent.RedirectHost != "127.0.0.1:40001" {
		t.Fatalf("consent: %+v", consent)
	}
	for _, cp := range consent.Capabilities {
		if cp.Requested != (cp.Name == "library:read" || cp.Name == "upkeep:read") || !cp.Grantable {
			t.Fatalf("capability %+v", cp)
		}
	}
	// Approving takes a browser session: an app token cannot approve a connection.
	dec := wire.AgentAuthorizationDecision{AgentAuthorizationRequest: c.request(""), Approve: true, Capabilities: []string{"library:read"}}
	status(t, e.Do("POST", "/agent-authorizations", admin, dec), 403, "browser_session_required")
	// A capability the client did not ask for cannot be granted.
	narrow := dec
	narrow.AgentAuthorizationRequest = c.request("library:read")
	narrow.Capabilities = []string{"upkeep:scan"}
	status(t, e.Do("POST", "/agent-authorizations", "", narrow, web...), 422, "validation_failed")

	tk := connect(t, e, c, web, "library:read", "upkeep:read")
	if tk.Scope != "library:read upkeep:read" {
		t.Fatalf("scope %q", tk.Scope)
	}
	// The MCP token is not an /api/v1 credential.
	status(t, e.Do("GET", "/me", tk.Access, nil), 401, "")

	s := mcpSession(t, e, tk.Access)
	if got := toolNames(t, s); !slices.Equal(got, []string{"get_title", "library_stats", "list_attention", "list_libraries", "list_scans", "search_titles", "upkeep_report", "whoami"}) {
		t.Fatalf("tools: %v", got)
	}
	text, isErr := callTool(t, s, "whoami", nil)
	if isErr || !strings.Contains(text, `"upkeep:read"`) || !strings.Contains(text, "reading:read") {
		t.Fatalf("whoami: %s", text)
	}
	if text, isErr = callTool(t, s, "list_attention", nil); isErr || !strings.Contains(text, `"items"`) {
		t.Fatalf("list_attention: %s", text)
	}
	if text, isErr = callTool(t, s, "upkeep_report", map[string]any{"report": "missing_files"}); isErr {
		t.Fatalf("upkeep_report: %s", text)
	}
	if text, isErr = callTool(t, s, "search_titles", map[string]any{"q": "zzzz-no-such-title"}); isErr {
		t.Fatalf("search_titles: %s", text)
	}
	var reads int
	_ = e.Pool.QueryRow(context.Background(), `SELECT coalesce(sum(calls), 0) FROM agent_read_counts`).Scan(&reads)
	if reads != 4 {
		t.Fatalf("read counts: %d", reads)
	}

	// A browser on another origin cannot use the token.
	req, _ := http.NewRequest("POST", e.Server.URL+"/mcp", strings.NewReader(`{}`))
	req.Header.Set("Authorization", "Bearer "+tk.Access)
	req.Header.Set("Origin", "https://evil.example")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin: %d", resp.StatusCode)
	}

	// Narrowing the policy takes the capability away from the existing connection at once.
	status(t, e.Do("PUT", "/admin/agent-access", admin, wire.AgentAccessWrite{Enabled: true,
		Policy: []wire.AgentPolicyEntry{{Capability: "upkeep:read", GrantableBy: "nobody"}}}), 200, "")
	s2 := mcpSession(t, e, tk.Access)
	if got := toolNames(t, s2); slices.Contains(got, "list_attention") {
		t.Fatalf("tools after policy change: %v", got)
	}
	var conns wire.AgentConnectionList
	e.Do("GET", "/agent-connections", admin, nil).JSON(t, &conns)
	if len(conns.Items) != 1 || !slices.Equal(conns.Items[0].Effective, []string{"library:read"}) || len(conns.Items[0].Capabilities) != 2 {
		t.Fatalf("connections: %+v", conns)
	}

	// Refresh rotates; presenting the used refresh token again ends the connection.
	code, tk2 := tokenCall(t, e, url.Values{"grant_type": {"refresh_token"}, "client_id": {c.id}, "refresh_token": {tk.Refresh}})
	if code != 200 || tk2.Access == "" || tk2.Refresh == tk.Refresh {
		t.Fatalf("refresh: %d %+v", code, tk2)
	}
	if code, tk3 := tokenCall(t, e, url.Values{"grant_type": {"refresh_token"}, "client_id": {c.id}, "refresh_token": {tk.Refresh}}); code != 400 || tk3.Error != "invalid_grant" {
		t.Fatalf("reuse: %d %+v", code, tk3)
	}
	e.Do("GET", "/agent-connections", admin, nil).JSON(t, &conns)
	if len(conns.Items) != 0 {
		t.Fatalf("connection survived refresh reuse: %+v", conns)
	}
	var events []string
	rows, _ := e.Pool.Query(context.Background(), `SELECT action FROM agent_audit WHERE outcome = 'event' ORDER BY id`)
	for rows.Next() {
		var a string
		_ = rows.Scan(&a)
		events = append(events, a)
	}
	rows.Close()
	if !slices.Equal(events, []string{"connection_approved", "refresh_reuse"}) {
		t.Fatalf("events: %v", events)
	}
}

func TestAgentsCannotExceedTheirPerson(t *testing.T) {
	e := apitest.New(t, apitest.Options{Cfg: httpapi.APIConfig{DevInsecureHTTP: true}})
	admin := e.Login(seed.AdminName, "cli").AccessToken
	// Let everyone grant upkeep:read, so only Litara's own admin check stands between a person and the tool.
	status(t, e.Do("PUT", "/admin/agent-access", admin, wire.AgentAccessWrite{Enabled: true,
		Policy: []wire.AgentPolicyEntry{{Capability: "upkeep:read", GrantableBy: "everyone"}}}), 200, "")
	c := newAgentClient(t, e)
	web := webSession(t, e, seed.UserAName)

	// The default policy keeps admin capabilities from people who are not administrators.
	dec := wire.AgentAuthorizationDecision{AgentAuthorizationRequest: c.request(""), Approve: true, Capabilities: []string{"upkeep:scan"}}
	status(t, e.Do("POST", "/agent-authorizations", "", dec, web...), 403, "capability_not_grantable")

	tk := connect(t, e, c, web, "library:read", "upkeep:read", "reading:read")
	s := mcpSession(t, e, tk.Access)
	text, isErr := callTool(t, s, "list_attention", nil)
	if !isErr || !strings.Contains(text, "dministrator") {
		t.Fatalf("non-admin list_attention: %v %s", isErr, text)
	}
	var refused int
	_ = e.Pool.QueryRow(context.Background(), `SELECT count(*) FROM agent_audit WHERE action = 'list_attention' AND outcome = 'refused'`).Scan(&refused)
	if refused != 1 {
		t.Fatalf("refused calls logged: %d", refused)
	}
	if text, isErr = callTool(t, s, "list_shelves", nil); isErr {
		t.Fatalf("list_shelves: %s", text)
	}

	// Revoking the connection ends its token at once.
	var conns wire.AgentConnectionList
	userA := e.Login(seed.UserAName, "phone").AccessToken
	e.Do("GET", "/agent-connections", userA, nil).JSON(t, &conns)
	status(t, e.Do("DELETE", "/agent-connections/"+conns.Items[0].ID, admin, nil), 404, "") // not the admin's own
	status(t, e.Do("DELETE", "/agent-connections/"+conns.Items[0].ID, userA, nil), 204, "")
	req, _ := http.NewRequest("POST", e.Server.URL+"/mcp", strings.NewReader(`{}`))
	req.Header.Set("Authorization", "Bearer "+tk.Access)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("after revoke: %d", resp.StatusCode)
	}
}
