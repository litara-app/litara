package agents

import (
	"context"
	"encoding/json"
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/deranjer/ebooker/apps/server/internal/testutil"
)

var update = flag.Bool("update", false, "rewrite testdata/tools.json from the current tools")

// Tool names, descriptions and input schemas are what agents rely on. A change must be deliberate: run
// `go test ./internal/agents -run TestToolSurface -update` and review the diff.
func TestToolSurface(t *testing.T) {
	ctx := context.Background()
	srv := (&Service{}).newServer("test", Names())
	ct, st := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	res, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := json.MarshalIndent(res.Tools, "", "  ")
	got = append(got, '\n')
	path := filepath.Join("testdata", "tools.json")
	if *update {
		_ = os.MkdirAll("testdata", 0o755)
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update to create it)", err)
	}
	if string(got) != string(want) {
		t.Fatalf("the MCP tool surface changed; review it and run with -update.\ngot:\n%s", got)
	}
	for name, capability := range ToolNames() {
		if _, ok := Lookup(capability); capability != "" && !ok {
			t.Fatalf("tool %s needs unknown capability %q", name, capability)
		}
	}
}

func TestEffectiveIsTheOverlapOfGrantPolicyAndRole(t *testing.T) {
	p := Policy{"library:read": GrantEveryone, "upkeep:scan": GrantAdmins, "files:write": GrantNobody}
	granted := []string{"files:write", "upkeep:scan", "library:read"}
	if got := Effective(granted, p, true); !slices.Equal(got, []string{"library:read", "upkeep:scan"}) {
		t.Fatalf("admin: %v", got)
	}
	if got := Effective(granted, p, false); !slices.Equal(got, []string{"library:read"}) {
		t.Fatalf("person: %v", got)
	}
	if caps, all := ParseScope("offline_access"); !all || len(caps) != 0 {
		t.Fatalf("offline only: %v %v", caps, all)
	}
	if caps, all := ParseScope("upkeep:scan bogus offline_access"); all || !slices.Equal(caps, []string{"upkeep:scan"}) {
		t.Fatalf("parse: %v %v", caps, all)
	}
}

func TestRedirectURIs(t *testing.T) {
	for _, ok := range []string{"https://claude.ai/api/mcp/auth_callback", "http://localhost:3000/cb", "http://127.0.0.1/cb", "cursor://anysphere.cursor-retrieval/oauth/callback"} {
		if err := validateRedirectURI(ok); err != nil {
			t.Fatalf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{"http://example.com/cb", "javascript:alert(1)", "https://u:p@example.com/", "https://example.com/#x", "/relative"} {
		if validateRedirectURI(bad) == nil {
			t.Fatalf("%s accepted", bad)
		}
	}
	if !redirectAllowed([]string{"http://127.0.0.1:1234/cb"}, "http://127.0.0.1:5555/cb") || redirectAllowed([]string{"https://a.example/cb"}, "https://a.example/cb2") {
		t.Fatal("redirect matching")
	}
}

func TestClientIDMetadataDocument(t *testing.T) {
	pool := testutil.MigratedDatabase(t)
	var doc map[string]any
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(doc)
	}))
	defer ts.Close()
	s := New(Options{Pool: pool, PublicOrigin: "https://books.example", MetadataClient: ts.Client()})
	ctx := context.Background()
	id := ts.URL + "/client.json"

	doc = map[string]any{"client_id": "https://other.example/client.json", "client_name": "Spoof", "redirect_uris": []string{"https://x.example/cb"}}
	if _, err := s.resolveClient(ctx, id); err == nil {
		t.Fatal("a document naming another client_id was accepted")
	}
	doc = map[string]any{"client_id": id, "client_name": "Claude", "client_uri": "https://claude.ai", "redirect_uris": []string{"https://claude.ai/api/mcp/auth_callback"}}
	c, err := s.resolveClient(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "Claude" || c.MetadataUrl == nil || *c.MetadataUrl != id || !slices.Equal(c.RedirectUris, []string{"https://claude.ai/api/mcp/auth_callback"}) {
		t.Fatalf("client: %+v", c)
	}
	// Cached: a changed document is not fetched again within the hour.
	doc["client_name"] = "Changed"
	if c2, err := s.resolveClient(ctx, id); err != nil || c2.ID != c.ID || c2.Name != "Claude" {
		t.Fatalf("cache: %+v %v", c2, err)
	}
	if _, err := s.resolveClient(ctx, "http://plain.example/client.json"); err == nil {
		t.Fatal("a non-https client id was accepted")
	}
}
