package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Invoker runs one /api/v1 operation as the identity's person, through the same handlers, authorization checks and
// error mapping the apps use. It returns the HTTP status and body.
type Invoker interface {
	Invoke(ctx context.Context, id *Identity, method, path string, query url.Values, body any) (int, []byte, error)
}

const instructions = `Litara is a self-hosted library of ebooks, audiobooks, comics and podcasts.
You act for the person who connected you, with only the capabilities they approved; whoami lists them.
For upkeep, read list_attention and the upkeep reports first. Prefer recommending a resolution
(recommend_attention) over resolving it yourself, and check list_scans before starting a scan,
because a scan of a large library takes a while. Ids are UUIDs taken from earlier results.`

type identityKey struct{}

// MCPHandler serves /mcp: stateless Streamable HTTP behind an OAuth bearer token. It answers 404 while agent access
// is off, and 403 to a browser request from another origin.
func (s *Service) MCPHandler(version string) http.Handler {
	var cache sync.Map // capability set -> *mcp.Server
	mcpHandler := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		id := identityFrom(r.Context())
		if id == nil {
			return nil
		}
		key := strings.Join(id.Capabilities, " ")
		if srv, ok := cache.Load(key); ok {
			return srv.(*mcp.Server)
		}
		srv := s.newServer(version, id.Capabilities)
		cache.Store(key, srv)
		return srv
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, PropagateRequestCancellation: true, Logger: s.log})

	verifier := func(ctx context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
		id, exp, err := s.Authenticate(ctx, token)
		if errors.Is(err, errInvalidToken) {
			return nil, fmt.Errorf("%w: %v", auth.ErrInvalidToken, err)
		}
		if err != nil {
			return nil, err
		}
		return &auth.TokenInfo{Scopes: id.Capabilities, Expiration: exp, UserID: id.UserID.String(), Extra: map[string]any{"identity": id}}, nil
	}
	withIdentity := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ti := auth.TokenInfoFromContext(r.Context())
		id, _ := ti.Extra["identity"].(*Identity)
		mcpHandler.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), identityKey{}, id)))
	})
	protected := auth.RequireBearerToken(verifier, &auth.RequireBearerTokenOptions{ResourceMetadataURL: s.ResourceMetadataURL()})(withIdentity)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		on, err := s.Enabled(r.Context())
		if err != nil {
			http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
			return
		}
		if !on {
			http.NotFound(w, r)
			return
		}
		// DNS rebinding and cross-site requests: a browser always names its origin, and only Litara's own may call.
		if o := r.Header.Get("Origin"); o != "" && !strings.EqualFold(strings.TrimRight(o, "/"), originOf(s.base)) {
			http.Error(w, "cross-origin requests are not allowed", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		protected.ServeHTTP(w, r)
	})
}

func originOf(base string) string {
	u, err := url.Parse(base)
	if err != nil {
		return base
	}
	return u.Scheme + "://" + u.Host
}

func identityFrom(ctx context.Context) *Identity {
	id, _ := ctx.Value(identityKey{}).(*Identity)
	return id
}

// ---- tool plumbing ----

// toolDef describes a tool and the capability it needs.
type toolDef struct {
	Name        string
	Capability  string // empty: any connection
	Description string
	ReadOnly    bool
	Destructive bool
	Idempotent  bool
}

func (d toolDef) mcpTool() *mcp.Tool {
	a := &mcp.ToolAnnotations{ReadOnlyHint: d.ReadOnly, IdempotentHint: d.Idempotent || d.ReadOnly, OpenWorldHint: new(false)}
	if !d.ReadOnly {
		a.DestructiveHint = new(d.Destructive)
	}
	desc := d.Description
	if d.Capability != "" {
		desc += " Needs the " + d.Capability + " capability."
	}
	return &mcp.Tool{Name: d.Name, Description: desc, Annotations: a}
}

// call is one tool invocation's state, used by tool bodies to reach the API.
type call struct {
	s  *Service
	id *Identity
	// targets and summary describe a changing call for the audit log.
	targets map[string]string
	summary string
}

// apiError is a refused or failed /api/v1 operation.
type apiError struct {
	Status int
	Code   string
	Detail string
}

func (e *apiError) Error() string {
	if e.Detail != "" {
		return e.Detail
	}
	return fmt.Sprintf("Litara answered %d %s", e.Status, e.Code)
}

// get runs an operation and decodes its JSON body into out (which may be nil).
func (c *call) do(ctx context.Context, method, path string, query url.Values, body any, out any) error {
	if c.s.invoker == nil {
		return errors.New("tools are not available on this server")
	}
	status, raw, err := c.s.invoker.Invoke(ctx, c.id, method, path, query, body)
	if err != nil {
		return err
	}
	if status >= 400 {
		var p struct {
			Code   string `json:"code"`
			Detail string `json:"detail"`
		}
		_ = json.Unmarshal(raw, &p)
		return &apiError{Status: status, Code: p.Code, Detail: p.Detail}
	}
	if out == nil || len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, out)
}

func (c *call) get(ctx context.Context, path string, query url.Values, out any) error {
	return c.do(ctx, http.MethodGet, path, query, nil, out)
}

// addTool registers a tool whose body returns any JSON value. It checks the capability, times the call, logs
// changing and refused calls, and counts reads.
func addTool[In any](s *Service, srv *mcp.Server, d toolDef, body func(ctx context.Context, c *call, in In) (any, error)) {
	mcp.AddTool(srv, d.mcpTool(), func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		var id *Identity
		if req.Extra != nil && req.Extra.TokenInfo != nil {
			id, _ = req.Extra.TokenInfo.Extra["identity"].(*Identity)
		}
		if id == nil {
			return errorResult("not signed in"), nil, nil
		}
		start := s.now()
		c := &call{s: s, id: id}
		if d.Capability != "" && !id.Can(d.Capability) {
			msg := "This connection does not have the " + d.Capability + " capability. Ask the person to connect again and approve it, or to ask an administrator to allow it."
			s.Audit(ctx, id, d.Name, d.Capability, nil, "", "refused", msg, 0)
			return errorResult(msg), nil, nil
		}
		out, err := body(ctx, c, in)
		took := s.now().Sub(start)
		if err != nil {
			outcome := "failed"
			var ae *apiError
			if errors.As(err, &ae) && (ae.Status == http.StatusUnauthorized || ae.Status == http.StatusForbidden) {
				outcome = "refused"
			}
			if !d.ReadOnly || outcome == "refused" {
				s.Audit(ctx, id, d.Name, d.Capability, c.targets, c.summary, outcome, err.Error(), took)
			}
			return errorResult(err.Error()), nil, nil
		}
		if d.ReadOnly {
			s.CountRead(ctx, id, d.Name)
		} else {
			s.Audit(ctx, id, d.Name, d.Capability, c.targets, c.summary, "done", "", took)
		}
		raw, err := json.Marshal(out)
		if err != nil {
			return errorResult("could not encode the result"), nil, nil
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}}}, nil, nil
	})
}

func errorResult(msg string) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: msg}}}
}

// newServer builds an MCP server listing only the tools these capabilities allow.
func (s *Service) newServer(version string, caps []string) *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{Name: "litara", Title: "Litara", Version: version}, &mcp.ServerOptions{Instructions: instructions})
	allowed := func(capability string) bool {
		if capability == "" {
			return true
		}
		for _, c := range caps {
			if c == capability {
				return true
			}
		}
		return false
	}
	for _, t := range tools {
		if allowed(t.def.Capability) {
			t.add(s, srv)
		}
	}
	return srv
}

// registeredTool pairs a definition with its registration.
type registeredTool struct {
	def toolDef
	add func(s *Service, srv *mcp.Server)
}

func tool[In any](d toolDef, body func(ctx context.Context, c *call, in In) (any, error)) registeredTool {
	return registeredTool{def: d, add: func(s *Service, srv *mcp.Server) { addTool(s, srv, d, body) }}
}

// ToolNames lists every tool with its capability, for documentation and tests.
func ToolNames() map[string]string {
	out := map[string]string{}
	for _, t := range tools {
		out[t.def.Name] = t.def.Capability
	}
	return out
}
