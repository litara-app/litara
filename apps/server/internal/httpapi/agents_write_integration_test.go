package httpapi_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/deranjer/ebooker/apps/server/internal/apitest"
	"github.com/deranjer/ebooker/apps/server/internal/httpapi"
	"github.com/deranjer/ebooker/apps/server/internal/seed"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// ADR-0149 decision 8: an agent suggests an answer, an administrator sees it on the item and applies or dismisses it;
// resolving directly needs upkeep:resolve. Every change is in the agent audit log.
func TestAgentSuggestsAndResolvesNeedsAttention(t *testing.T) {
	e := apitest.New(t, apitest.Options{Cfg: httpapi.APIConfig{DevInsecureHTTP: true}})
	root, _ := filepath.Abs(filepath.Join(e.Cfg.MediaRoot, "ebooks"))
	_ = os.MkdirAll(root, 0o755)
	admin := e.Login(seed.AdminName, "cli").AccessToken
	lib := setupLibrary(t, e, admin, root).Library.ID
	for _, dir := range []string{"A", "B"} {
		_ = os.MkdirAll(filepath.Join(root, dir), 0o755)
		for j := range 2 {
			epubIn(t, filepath.Join(root, dir, "Twin "+dir+" "+string(rune('a'+j))+".epub"), "Twin "+dir, "Author "+dir, "", "en")
		}
	}
	scanTwice(t, e, admin, lib)
	list := func() wire.AttentionList {
		t.Helper()
		var out wire.AttentionList
		x := e.Do("GET", "/admin/attention?size=10", admin, nil)
		status(t, x, 200, "")
		x.JSON(t, &out)
		return out
	}
	items := list().Items
	if len(items) < 2 {
		t.Fatalf("want two questions, got %+v", items)
	}

	status(t, e.Do("PUT", "/admin/agent-access", admin, wire.AgentAccessWrite{Enabled: true}), 200, "")
	c := newAgentClient(t, e)
	web := webSession(t, e, seed.AdminName)
	tk := connect(t, e, c, web, "upkeep:read", "upkeep:recommend")
	s := mcpSession(t, e, tk.Access)

	// A person cannot leave a suggestion through the API; only an agent can.
	status(t, e.Do("PUT", "/admin/attention/"+items[0].ID+"/recommendation", admin,
		map[string]any{"resolution": map[string]any{"action": "keep_separate"}}), 403, "agents_only")

	text, isErr := callTool(t, s, "recommend_attention", map[string]any{"itemId": items[0].ID,
		"resolution": map[string]any{"action": "keep_separate"}, "note": "Different ISBNs on each copy."})
	if isErr {
		t.Fatalf("recommend: %s", text)
	}
	// Without upkeep:resolve the direct tool is not even listed.
	if slices.Contains(toolNames(t, s), "resolve_attention") {
		t.Fatalf("resolve_attention listed without upkeep:resolve")
	}

	got := list()
	var rec *wire.AttentionRecommendation
	for _, it := range got.Items {
		if it.ID == items[0].ID {
			rec = it.Recommendation
		}
	}
	if rec == nil || rec.Resolution.Action != "keep_separate" || rec.ClientName != "Test agent" || rec.Username != seed.AdminName || rec.Note == "" {
		t.Fatalf("suggestion on the item: %+v", rec)
	}
	// Applying it is the ordinary resolve, and the suggestion goes with the question.
	status(t, e.Do("POST", "/admin/libraries/"+lib+"/reviews/"+items[0].ID+"/resolve", admin, rec.Resolution), 204, "")
	var left int
	_ = e.Pool.QueryRow(context.Background(), `SELECT count(*) FROM attention_recommendations`).Scan(&left)
	if left != 0 {
		t.Fatalf("suggestions left after applying: %d", left)
	}

	// Dismissing keeps the question open.
	if text, isErr = callTool(t, s, "recommend_attention", map[string]any{"itemId": items[1].ID,
		"resolution": map[string]any{"action": "ignore"}, "note": "x"}); isErr {
		t.Fatalf("recommend again: %s", text)
	}
	status(t, e.Do("DELETE", "/admin/attention/"+items[1].ID+"/recommendation", admin, nil), 204, "")
	for _, it := range list().Items {
		if it.ID == items[1].ID && it.Recommendation != nil {
			t.Fatalf("dismissed suggestion still shown")
		}
	}

	// A second connection with upkeep:resolve answers directly.
	tk2 := connect(t, e, c, web, "upkeep:read", "upkeep:resolve", "upkeep:scan")
	s2 := mcpSession(t, e, tk2.Access)
	if text, isErr = callTool(t, s2, "resolve_attention", map[string]any{"itemId": items[1].ID, "libraryId": lib,
		"resolution": map[string]any{"action": "ignore"}}); isErr {
		t.Fatalf("resolve: %s", text)
	}
	if text, isErr = callTool(t, s2, "start_library_scan", map[string]any{"libraryId": lib}); isErr || !strings.Contains(text, lib) {
		t.Fatalf("scan: %v %s", isErr, text)
	}

	var actions []string
	rows, _ := e.Pool.Query(context.Background(), `SELECT action || ':' || outcome FROM agent_audit WHERE outcome <> 'event' ORDER BY id`)
	for rows.Next() {
		var a string
		_ = rows.Scan(&a)
		actions = append(actions, a)
	}
	want := "recommend_attention:done recommend_attention:done resolve_attention:done start_library_scan:done"
	if strings.Join(actions, " ") != want {
		t.Fatalf("audit: %v", actions)
	}
}

// The person's own shelves and title notes, and nothing beyond them.
func TestAgentSavesShelvesAndPersonalNotes(t *testing.T) {
	r := newReadingEnvWith(t, apitest.Options{Cfg: httpapi.APIConfig{DevInsecureHTTP: true}})
	e := r.e
	status(t, e.Do("PUT", "/admin/agent-access", r.admin, wire.AgentAccessWrite{Enabled: true}), 200, "")
	title := r.ed.TitleID
	c := newAgentClient(t, e)
	web := webSession(t, e, seed.UserAName)
	tk := connect(t, e, c, web, "library:read", "reading:read", "reading:write")
	s := mcpSession(t, e, tk.Access)

	text, isErr := callTool(t, s, "save_shelf", map[string]any{"name": "Agent picks", "addTitleIds": []string{title}})
	if isErr {
		t.Fatalf("create shelf: %s", text)
	}
	var sh wire.Shelf
	_ = json.Unmarshal([]byte(text), &sh)
	if sh.Data.Value == nil || sh.Data.Value.Name != "Agent picks" || sh.Data.Value.Kind != "manual" || sh.VisibleTitleCount != 1 {
		t.Fatalf("shelf: %s", text)
	}
	if text, isErr = callTool(t, s, "save_shelf", map[string]any{"shelfId": sh.ID, "name": "Renamed", "shared": true,
		"removeTitleIds": []string{title}}); isErr || !strings.Contains(text, `"Renamed"`) || !strings.Contains(text, `"shared"`) {
		t.Fatalf("update shelf: %v %s", isErr, text)
	}

	if text, isErr = callTool(t, s, "set_title_personal", map[string]any{"titleId": title, "stars": 4.5, "review": "Loved it"}); isErr {
		t.Fatalf("personal: %s", text)
	}
	var p wire.TitlePersonal
	x := e.Do("GET", "/titles/"+title+"/personal", r.userA, nil)
	status(t, x, 200, "")
	x.JSON(t, &p)
	if p.Data.RatingHalves == nil || *p.Data.RatingHalves != 9 || p.Data.Review != "Loved it" {
		t.Fatalf("personal: %+v", p.Data)
	}
	// Only the rating changes when only the rating is given.
	if text, isErr = callTool(t, s, "set_title_personal", map[string]any{"titleId": title, "stars": 0}); isErr {
		t.Fatalf("clear rating: %s", text)
	}
	x = e.Do("GET", "/titles/"+title+"/personal", r.userA, nil)
	x.JSON(t, &p)
	if p.Data.RatingHalves != nil || p.Data.Review != "Loved it" {
		t.Fatalf("after clearing: %+v", p.Data)
	}
	// An administrator-only tool is not listed for this person's connection.
	if names := toolNames(t, s); slices.Contains(names, "start_metadata_scan") || !slices.Contains(names, "save_shelf") {
		t.Fatalf("tools: %v", names)
	}
}
