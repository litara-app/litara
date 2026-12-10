package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/deranjer/ebooker/apps/server/internal/apitest"
	"github.com/deranjer/ebooker/apps/server/internal/seed"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// ADR-0158: guide links start on, every signed-in user can read the switch, and only an administrator sets it.
func TestGuideLinksSwitch(t *testing.T) {
	e := apitest.New(t)
	admin := e.Login(seed.AdminName, "cli").AccessToken
	user := e.Login("fixture-user-a", "phone").AccessToken

	var got wire.GuideLinks
	if r := e.Do("GET", "/guide-links", user, nil); r.StatusCode != http.StatusOK {
		t.Fatalf("read as a member: %d %s", r.StatusCode, r.Body)
	} else {
		r.JSON(t, &got)
	}
	if !got.Enabled {
		t.Fatal("guide links should start on")
	}
	if r := e.Do("GET", "/guide-links", "", nil); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("read signed out: %d, want 401", r.StatusCode)
	}
	if r := e.Do("PUT", "/admin/guide-links", user, map[string]any{"enabled": false}); r.StatusCode != http.StatusForbidden {
		t.Fatalf("member turning guide links off: %d, want 403", r.StatusCode)
	}

	r := e.Do("PUT", "/admin/guide-links", admin, map[string]any{"enabled": false})
	if r.StatusCode != http.StatusOK {
		t.Fatalf("admin turning guide links off: %d %s", r.StatusCode, r.Body)
	}
	r.JSON(t, &got)
	if got.Enabled {
		t.Fatal("the answer should say off")
	}
	e.Do("GET", "/guide-links", user, nil).JSON(t, &got)
	if got.Enabled {
		t.Fatal("members should see guide links off")
	}
	e.Do("PUT", "/admin/guide-links", admin, map[string]any{"enabled": true}).JSON(t, &got)
	if !got.Enabled {
		t.Fatal("turning guide links back on")
	}
}
