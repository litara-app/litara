package updates

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCompare(t *testing.T) {
	// Each version is older than the next (the semver.org precedence example, then releases).
	order := []string{"1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-alpha.beta", "1.0.0-beta", "1.0.0-beta.2", "1.0.0-beta.11",
		"1.0.0-rc.1", "1.0.0", "1.41.1", "2.0.0", "2.6.0", "2.10.0", "10.0.0"}
	for i := 0; i+1 < len(order); i++ {
		a, ok1 := Parse(order[i])
		b, ok2 := Parse(order[i+1])
		if !ok1 || !ok2 {
			t.Fatalf("parse %q %q", order[i], order[i+1])
		}
		if a.Compare(b) != -1 || b.Compare(a) != 1 {
			t.Errorf("%s should be older than %s", order[i], order[i+1])
		}
	}
	a, _ := Parse("2.6.0+edge.abc")
	b, _ := Parse("v2.6.0")
	if a.Compare(b) != 0 {
		t.Error("build metadata must not affect precedence")
	}
}

func TestParseRejects(t *testing.T) {
	for _, s := range []string{"", "2", "2.6", "2.6.0.1", "02.6.0", "2.6.x", "2.6.0-", "2.6.0+", "2.6.0-a..b", "unknown"} {
		if _, ok := Parse(s); ok {
			t.Errorf("Parse(%q) should fail", s)
		}
	}
}

func TestChannelAndNewer(t *testing.T) {
	cases := map[string]string{"2.6.0": ChannelRelease, "2.6.0+edge.0123456789ab": ChannelEdge, "2.6.0+dev.0123": ChannelDev, "unknown": ChannelDev}
	for v, want := range cases {
		if got := Channel(v); got != want {
			t.Errorf("Channel(%q) = %s, want %s", v, got, want)
		}
	}
	if !Newer("2.7.0", "2.6.0+edge.abc") || Newer("2.6.0", "2.6.0+edge.abc") || Newer("2.7.0", "unknown") || Newer("2.5.9", "2.6.0") {
		t.Error("Newer")
	}
}

func TestNewest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/litara-app/litara/releases" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`[
			{"tag_name":"v2.10.0-rc.1","prerelease":true,"html_url":"https://github.com/litara-app/litara/releases/tag/v2.10.0-rc.1"},
			{"tag_name":"v3.0.0","draft":true},
			{"tag_name":"v1.41.1","html_url":"https://github.com/litara-app/litara/releases/tag/v1.41.1"},
			{"tag_name":"nightly"},
			{"tag_name":"v2.9.0","name":"v2.9.0","html_url":"https://evil.example/x","published_at":"2026-12-09T10:00:00Z"},
			{"tag_name":"v2.6.0","html_url":"https://github.com/litara-app/litara/releases/tag/v2.6.0"}
		]`))
	}))
	defer srv.Close()
	c := Checker{Client: srv.Client(), API: srv.URL}
	r, err := c.Newest(context.Background(), false)
	if err != nil || r == nil {
		t.Fatalf("Newest: %v %v", r, err)
	}
	if r.Version != "2.9.0" || r.URL != "https://github.com/litara-app/litara/releases/tag/v2.9.0" || r.PublishedAt == nil {
		t.Fatalf("got %+v", r)
	}
	if r, _ := c.Newest(context.Background(), true); r == nil || r.Version != "2.10.0-rc.1" {
		t.Fatalf("with pre-releases got %+v", r)
	}
	bad := Checker{Client: srv.Client(), API: srv.URL, Repo: "nope/nope"}
	if _, err := bad.Newest(context.Background(), false); err == nil || err.Error() != "GitHub answered 404" {
		t.Fatalf("want 404 error, got %v", err)
	}
}
