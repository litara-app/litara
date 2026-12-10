package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/deranjer/ebooker/apps/server/internal/apitest"
	"github.com/deranjer/ebooker/apps/server/internal/seed"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// ADR-0171: everyone signed in reads the running version; administrators read the update check, run it now and turn
// it off, after which GitHub is not asked.
func TestVersionAndUpdateCheck(t *testing.T) {
	var asked atomic.Int32
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		w.Write([]byte(`[{"tag_name":"v2.7.0","name":"2.7.0","html_url":"https://github.com/litara-app/litara/releases/tag/v2.7.0","published_at":"2026-12-10T07:00:00Z"},{"tag_name":"v1.41.1"}]`))
	}))
	defer gh.Close()
	e := apitest.New(t, apitest.Options{Version: "2.6.0+edge.0123456789ab", ReleasesAPI: gh.URL})
	admin := e.Login(seed.AdminName, "cli").AccessToken
	user := e.Login("fixture-user-a", "phone").AccessToken

	var v wire.ServerVersion
	e.Do("GET", "/server-version", user, nil).JSON(t, &v)
	if v.Version != "2.6.0+edge.0123456789ab" || v.Channel != "edge" {
		t.Fatalf("server version: %+v", v)
	}
	if r := e.Do("GET", "/server-version", "", nil); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("signed out: %d, want 401", r.StatusCode)
	}
	if r := e.Do("GET", "/admin/updates", user, nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("member reading updates: %d, want 403", r.StatusCode)
	}

	var st wire.UpdateStatus
	e.Do("GET", "/admin/updates", admin, nil).JSON(t, &st)
	if !st.CheckEnabled || st.Latest != nil || st.CheckedAt != nil || st.UpdateAvailable {
		t.Fatalf("before a check: %+v", st)
	}
	r := e.Do("POST", "/admin/updates/check", admin, nil)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("check now: %d %s", r.StatusCode, r.Body)
	}
	r.JSON(t, &st)
	if st.Latest == nil || st.Latest.Version != "2.7.0" || !st.UpdateAvailable || st.CheckedAt == nil || st.Error != nil {
		t.Fatalf("after a check: %+v", st)
	}

	e.Do("PUT", "/admin/updates", admin, map[string]any{"enabled": false}).JSON(t, &st)
	if st.CheckEnabled {
		t.Fatal("the check should be off")
	}
	before := asked.Load()
	e.Do("POST", "/admin/updates/check", admin, nil).JSON(t, &st)
	if asked.Load() != before {
		t.Fatal("a check that is off must not contact GitHub")
	}

	// A failed check keeps the last release found and says why.
	gh.Close()
	e.Do("PUT", "/admin/updates", admin, map[string]any{"enabled": true}).JSON(t, &st)
	if st.Error == nil || st.Latest == nil || st.Latest.Version != "2.7.0" {
		t.Fatalf("after a failed check: %+v", st)
	}
}
