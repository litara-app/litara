package httpapi_test

import (
	"testing"

	"github.com/deranjer/ebooker/apps/server/internal/apitest"
	"github.com/deranjer/ebooker/apps/server/internal/httpapi"
	"github.com/deranjer/ebooker/apps/server/internal/seed"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// ADR-0149 decision 10: administrators read what agents changed or were refused, and how often they read.
func TestAgentActivityLog(t *testing.T) {
	e := apitest.New(t, apitest.Options{Cfg: httpapi.APIConfig{DevInsecureHTTP: true}})
	admin := e.Login(seed.AdminName, "cli").AccessToken
	status(t, e.Do("PUT", "/admin/agent-access", admin, wire.AgentAccessWrite{Enabled: true,
		Policy: []wire.AgentPolicyEntry{{Capability: "upkeep:read", GrantableBy: "everyone"}}}), 200, "")
	c := newAgentClient(t, e)
	tk := connect(t, e, c, webSession(t, e, seed.UserAName), "library:read", "upkeep:read", "reading:read")
	s := mcpSession(t, e, tk.Access)
	if _, isErr := callTool(t, s, "list_attention", nil); !isErr {
		t.Fatalf("a reader's list_attention should be refused")
	}
	for range 2 {
		if text, isErr := callTool(t, s, "list_shelves", nil); isErr {
			t.Fatalf("list_shelves: %s", text)
		}
	}

	get := func(query string) wire.AgentActivityList {
		t.Helper()
		x := e.Do("GET", "/admin/agent-activity"+query, admin, nil)
		status(t, x, 200, "")
		var out wire.AgentActivityList
		x.JSON(t, &out)
		return out
	}
	refused := get("?outcome=refused")
	if refused.Total != 1 || refused.Items[0].Action != "list_attention" || refused.Items[0].Username != seed.UserAName ||
		refused.Items[0].ClientName != "Test agent" || refused.Items[0].Detail == "" || refused.Items[0].ConnectionID == "" {
		t.Fatalf("refused: %+v", refused)
	}
	all := get("?connectionId=" + refused.Items[0].ConnectionID)
	if all.Total < 2 { // the connection event and the refusal
		t.Fatalf("by connection: %+v", all)
	}
	var shelves int64
	for _, r := range all.Reads {
		if r.Tool == "list_shelves" {
			shelves = r.Calls
		}
	}
	if shelves != 2 {
		t.Fatalf("reads: %+v", all.Reads)
	}
	// Only administrators read it, and agents never.
	status(t, e.Do("GET", "/admin/agent-activity", e.Login(seed.UserAName, "phone").AccessToken, nil), 403, "")
}
