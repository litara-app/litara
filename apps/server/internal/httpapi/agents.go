package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/accounts"
	"github.com/deranjer/ebooker/apps/server/internal/agents"
	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// Agent access over MCP (ADR-0149). MCP tools reach Litara through the /api/v1 operations themselves, run in
// process as the connection's person: agentInvoker puts an agent principal in the request context, which only code
// in this process can do, and the middleware accepts it in place of a credential. Agent tokens are never accepted
// on /api/v1 from the network, and browser sessions are never accepted on /mcp.

type agentPrincipalKey struct{}

func withAgentPrincipal(ctx context.Context, p *accounts.Principal) context.Context {
	return context.WithValue(ctx, agentPrincipalKey{}, p)
}

func agentPrincipal(ctx context.Context) *accounts.Principal {
	p, _ := ctx.Value(agentPrincipalKey{}).(*accounts.Principal)
	return p
}

// agentInvoker runs an /api/v1 operation in process.
type agentInvoker struct {
	h    http.Handler
	host string
}

func (i *agentInvoker) Invoke(ctx context.Context, id *agents.Identity, method, path string, query url.Values, body any) (int, []byte, error) {
	var rd io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		rd = bytes.NewReader(raw)
	}
	target := "/api/v1" + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	p := &accounts.Principal{UserID: id.UserID, SessionID: id.GrantID, Kind: "agent", IsAdmin: id.IsAdmin, DeviceName: id.ClientName}
	req, err := http.NewRequestWithContext(withAgentPrincipal(ctx, p), method, target, rd)
	if err != nil {
		return 0, nil, err
	}
	req.Host = i.host
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	i.h.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes(), nil
}

// mountAgents adds the OAuth endpoints and /mcp when agent access is configured.
func mountAgents(mux *http.ServeMux, d APIDeps, version string) {
	if d.Agents == nil {
		return
	}
	host := "localhost"
	if u, err := url.Parse(d.Config.PublicOrigin); err == nil && u.Host != "" {
		host = u.Host
	}
	d.Agents.SetInvoker(&agentInvoker{h: mux, host: host})
	d.Agents.Mount(mux)
	mux.Handle("/mcp", d.Agents.MCPHandler(version))
}

func (a *API) registerAgents(api huma.API) {
	const tag = "agents"
	svc := func() (*agents.Service, error) {
		if a.Agents == nil {
			return nil, apperr.ErrUnavailable
		}
		return a.Agents, nil
	}

	gs := adminOp(op("getAgentAccess", http.MethodGet, "/admin/agent-access", "Agent access over MCP: the switch, the address and who may grant each capability", tag))
	gs.Security = secured
	huma.Register(api, gs, func(ctx context.Context, _ *struct{}) (*bodyOut[wire.AgentAccessSettings], error) {
		s, err := svc()
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		v, err := s.Settings(ctx)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.AgentAccessSettings]{Body: v}, nil
	})

	ps := adminOp(op("setAgentAccess", http.MethodPut, "/admin/agent-access", "Turn agent access on or off and change who may grant each capability", tag))
	ps.Security = secured
	huma.Register(api, ps, func(ctx context.Context, in *struct{ Body wire.AgentAccessWrite }) (*bodyOut[wire.AgentAccessSettings], error) {
		s, err := svc()
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		v, err := s.PutSettings(ctx, principal(ctx).UserID, in.Body)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.AgentAccessSettings]{Body: v}, nil
	})

	type connIn struct {
		ConnectionID string `path:"connectionId" format:"uuid"`
	}
	lc := adminOp(op("listAllAgentConnections", http.MethodGet, "/admin/agent-connections", "Every person's agent connections", tag))
	lc.Security = secured
	huma.Register(api, lc, func(ctx context.Context, _ *struct{}) (*bodyOut[wire.AgentConnectionList], error) {
		s, err := svc()
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		v, err := s.Connections(ctx, nil)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.AgentConnectionList]{Body: v}, nil
	})
	act := adminOp(op("listAgentActivity", http.MethodGet, "/admin/agent-activity", "What AI agents changed or were refused, newest first, kept 90 days", tag))
	act.Security = secured
	huma.Register(api, act, func(ctx context.Context, in *struct {
		ConnectionID string `query:"connectionId" format:"uuid" doc:"Only this connection."`
		Outcome      string `query:"outcome" enum:"done,refused,failed,awaiting_approval,event" doc:"Only this outcome."`
		Page         int    `query:"page" minimum:"0" default:"0"`
		Size         int    `query:"size" minimum:"1" maximum:"100" default:"25"`
	}) (*bodyOut[wire.AgentActivityList], error) {
		q := sqlcgen.New(a.Pool)
		grant := uuid.NullUUID{}
		if in.ConnectionID != "" {
			grant = uuid.NullUUID{UUID: mustUUID(in.ConnectionID), Valid: true}
		}
		var outcome *string
		if in.Outcome != "" {
			outcome = &in.Outcome
		}
		rows, err := q.ListAgentAudit(ctx, sqlcgen.ListAgentAuditParams{GrantID: grant, Outcome: outcome, Lim: int32(in.Size), Off: int32(in.Page * in.Size)})
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		out := wire.AgentActivityList{Items: []wire.AgentActivity{}, Page: in.Page, Size: in.Size, Reads: []wire.AgentReadCount{}}
		for _, r := range rows {
			out.Total = r.Total
			v := wire.AgentActivity{ID: strconv.FormatInt(r.ID, 10), At: ts(r.At), ClientName: r.ClientName, Username: r.Username,
				Action: r.Action, Summary: r.Summary, Outcome: r.Outcome, Detail: r.Detail, DurationMs: int(r.DurationMs)}
			if r.GrantID.Valid {
				v.ConnectionID = r.GrantID.UUID.String()
			}
			if r.Capability != nil {
				v.Capability = *r.Capability
			}
			_ = json.Unmarshal(r.Targets, &v.Targets)
			out.Items = append(out.Items, v)
		}
		if len(rows) == 0 && in.Page > 0 { // past the end: still say how many there are
			if all, err := q.ListAgentAudit(ctx, sqlcgen.ListAgentAuditParams{GrantID: grant, Outcome: outcome, Lim: 1}); err == nil && len(all) > 0 {
				out.Total = all[0].Total
			}
		}
		reads, err := q.SumAgentReads(ctx, grant)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		for _, r := range reads {
			out.Reads = append(out.Reads, wire.AgentReadCount{ConnectionID: r.GrantID.String(), ClientName: r.ClientName, Username: r.Username, Tool: r.Tool, Calls: r.Calls})
		}
		return &bodyOut[wire.AgentActivityList]{Body: out}, nil
	})
	rc := adminOp(op("revokeAnyAgentConnection", http.MethodDelete, "/admin/agent-connections/{connectionId}", "End anyone's agent connection", tag))
	rc.Security, rc.DefaultStatus = secured, http.StatusNoContent
	huma.Register(api, rc, func(ctx context.Context, in *connIn) (*noContent, error) {
		s, err := svc()
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		if err := s.Revoke(ctx, principal(ctx).UserID, mustUUID(in.ConnectionID), nil); err != nil {
			return nil, a.fail(ctx, err)
		}
		return nil, nil
	})

	ol := op("listAgentConnections", http.MethodGet, "/agent-connections", "Your agent connections", tag)
	ol.Security = secured
	huma.Register(api, ol, func(ctx context.Context, _ *struct{}) (*bodyOut[wire.AgentConnectionList], error) {
		s, err := svc()
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		me := principal(ctx).UserID
		v, err := s.Connections(ctx, &me)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.AgentConnectionList]{Body: v}, nil
	})
	on := op("narrowAgentConnection", http.MethodPut, "/agent-connections/{connectionId}/capabilities", "Keep only some of your connection's capabilities", tag)
	on.Security = secured
	huma.Register(api, on, func(ctx context.Context, in *struct {
		connIn
		Body wire.AgentConnectionNarrow
	}) (*bodyOut[wire.AgentConnection], error) {
		s, err := svc()
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		v, err := s.Narrow(ctx, principal(ctx).UserID, mustUUID(in.ConnectionID), in.Body.Capabilities)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.AgentConnection]{Body: v}, nil
	})
	or := op("revokeAgentConnection", http.MethodDelete, "/agent-connections/{connectionId}", "End one of your agent connections", tag)
	or.Security, or.DefaultStatus = secured, http.StatusNoContent
	huma.Register(api, or, func(ctx context.Context, in *connIn) (*noContent, error) {
		s, err := svc()
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		me := principal(ctx).UserID
		if err := s.Revoke(ctx, me, mustUUID(in.ConnectionID), &me); err != nil {
			return nil, a.fail(ctx, err)
		}
		return nil, nil
	})

	ci := op("getAgentConsent", http.MethodPost, "/agent-authorizations/info", "What the consent page shows for an MCP client's authorization request", tag)
	ci.Security = secured
	huma.Register(api, ci, func(ctx context.Context, in *struct {
		Body wire.AgentAuthorizationRequest
	}) (*bodyOut[wire.AgentConsent], error) {
		s, err := svc()
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		p := principal(ctx)
		v, err := s.Consent(ctx, p.UserID, p.IsAdmin, in.Body)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.AgentConsent]{Body: v}, nil
	})
	cd := op("decideAgentAuthorization", http.MethodPost, "/agent-authorizations", "Approve or deny an MCP client's authorization request", tag)
	cd.Security = secured
	huma.Register(api, cd, func(ctx context.Context, in *struct {
		Body wire.AgentAuthorizationDecision
	}) (*bodyOut[wire.AgentAuthorizationResult], error) {
		s, err := svc()
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		p := principal(ctx)
		if p.Kind != "web" {
			// Approving a connection takes a person at a browser, never an app token or another agent.
			return nil, a.fail(ctx, apperr.New(http.StatusForbidden, "browser_session_required", "Approve agent connections from the web app."))
		}
		v, err := s.Decide(ctx, p.UserID, p.IsAdmin, in.Body)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.AgentAuthorizationResult]{Body: v}, nil
	})
}

// agentOperations are the only /api/v1 operations an agent principal may run: the ones MCP tools call. Anything
// else, including agent-access management, sessions and accounts, is refused even if a tool asked.
var agentOperations = map[string]bool{
	"currentUser": true, "listLibraries": true, "listTitles": true, "getTitle": true, "getLibraryStats": true,
	"listAttention": true, "listDuplicates": true, "listMissingFiles": true, "listChapterHealth": true,
	"listMetadataScans": true, "listScans": true,
	"listShelves": true, "getShelfTitles": true, "getReadingStats": true, "getReadingGoal": true,
	// Changing tools: upkeep (each also needs the person to be an administrator who manages the library) and the
	// person's own shelves and title notes. Reading positions stay out.
	"recommendAttention": true, "resolveReview": true, "startScan": true, "startMetadataScan": true,
	"cancelMetadataScan": true, "refreshPodcast": true,
	"getShelf": true, "putShelf": true, "addShelfTitle": true, "removeShelfTitle": true,
	"getTitlePersonal": true, "putTitlePersonal": true,
}

func agentAllowed(op *huma.Operation) bool { return op != nil && agentOperations[op.OperationID] }
