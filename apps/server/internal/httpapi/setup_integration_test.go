package httpapi_test

import (
	"net/url"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/deranjer/ebooker/apps/server/internal/apitest"
	"github.com/deranjer/ebooker/apps/server/internal/httpapi"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

const setupSecret = "synthetic-setup-password"

func setupBody(password, username string) wire.SetupAdmin {
	return wire.SetupAdmin{SetupPassword: password, Username: username, Password: "synthetic-fixture-password"}
}

func setupState(t *testing.T, e *apitest.Env) wire.SetupStatus {
	t.Helper()
	r := e.Do("GET", "/setup", "", nil)
	status(t, r, 200, "")
	var s wire.SetupStatus
	r.JSON(t, &s)
	return s
}

func TestSetupIsOffWithoutASetupPassword(t *testing.T) {
	e := apitest.New(t, apitest.Options{NoSeed: true})
	if s := setupState(t, e); !s.Needed || s.Enabled {
		t.Fatalf("status: %+v", s)
	}
	status(t, e.Do("POST", "/setup/admin", "", setupBody("anything-at-all", "root"), "Origin", e.Server.URL), 403, "setup_disabled")
	if !setupState(t, e).Needed {
		t.Fatal("an account was created")
	}
}

func TestSetupCreatesOnlyTheFirstAdministrator(t *testing.T) {
	e := apitest.New(t, apitest.Options{NoSeed: true, Cfg: httpapi.APIConfig{SetupPassword: setupSecret}})
	if s := setupState(t, e); !s.Needed || !s.Enabled {
		t.Fatalf("status: %+v", s)
	}
	// A page on another site, or a request with no origin, cannot use it.
	status(t, e.Do("POST", "/setup/admin", "", setupBody(setupSecret, "root")), 403, "csrf_failed")
	status(t, e.Do("POST", "/setup/admin", "", setupBody(setupSecret, "root"), "Origin", "https://evil.example"), 403, "csrf_failed")
	status(t, e.Do("POST", "/setup/admin", "", setupBody("wrong-setup-password", "root"), "Origin", e.Server.URL), 403, "setup_password_incorrect")
	short := setupBody(setupSecret, "root")
	short.Password = "short"
	status(t, e.Do("POST", "/setup/admin", "", short, "Origin", e.Server.URL), 422, "")

	var wg sync.WaitGroup
	var mu sync.Mutex
	codes := map[int]int{}
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := e.Do("POST", "/setup/admin", "", setupBody(setupSecret, "root"), "Origin", e.Server.URL)
			mu.Lock()
			defer mu.Unlock()
			codes[r.StatusCode]++
		}()
	}
	wg.Wait()
	if codes[201] != 1 || codes[409] != 5 {
		t.Fatalf("concurrent setup: %v", codes)
	}
	if s := setupState(t, e); s.Needed || s.Enabled {
		t.Fatalf("status after setup: %+v", s)
	}
	// Afterwards the answer is the same for a right and a wrong setup password.
	status(t, e.Do("POST", "/setup/admin", "", setupBody(setupSecret, "second"), "Origin", e.Server.URL), 409, "setup_complete")
	status(t, e.Do("POST", "/setup/admin", "", setupBody("wrong-setup-password", "second"), "Origin", e.Server.URL), 409, "setup_complete")

	tp := e.Login("root", "cli")
	var me wire.User
	e.Do("GET", "/me", tp.AccessToken, nil).JSON(t, &me)
	if !me.IsAdmin || !me.Active || me.Username != "root" {
		t.Fatalf("first account: %+v", me)
	}
}

func TestSetupPasswordGuessesAreLimited(t *testing.T) {
	e := apitest.New(t, apitest.Options{NoSeed: true, Cfg: httpapi.APIConfig{SetupPassword: setupSecret}})
	for i := 0; i < 10; i++ {
		status(t, e.Do("POST", "/setup/admin", "", setupBody("wrong-setup-password", "root"), "Origin", e.Server.URL), 403, "setup_password_incorrect")
	}
	// Even the right one waits until the window has passed.
	status(t, e.Do("POST", "/setup/admin", "", setupBody(setupSecret, "root"), "Origin", e.Server.URL), 429, "rate_limited")
	e.Clock.Advance(6 * time.Minute)
	status(t, e.Do("POST", "/setup/admin", "", setupBody(setupSecret, "root"), "Origin", e.Server.URL), 201, "")
}

func TestBrowseFoldersNeedsAnAdministrator(t *testing.T) {
	e := apitest.New(t)
	status(t, e.Do("GET", "/admin/folders", "", nil), 401, "")
	user := e.Login("fixture-user-a", "phone")
	status(t, e.Do("GET", "/admin/folders", user.AccessToken, nil), 403, "admin_required")
	admin := e.Login("fixture-admin", "desk")
	r := e.Do("GET", "/admin/folders", admin.AccessToken, nil)
	status(t, r, 200, "")
	var got wire.FolderList
	r.JSON(t, &got)
	if got.Path == "" || got.Parent != nil || got.Folders == nil {
		t.Fatalf("listing: %+v", got)
	}
	status(t, e.Do("GET", "/admin/folders?path="+url.QueryEscape(filepath.Dir(got.Path)), admin.AccessToken, nil), 404, "folder_not_found")
}

// With extra allowed folders (ADR-0120), browsing starts at the list of them and setup names them all.
func TestBrowseAndSetupCoverEveryAllowedFolder(t *testing.T) {
	extra := t.TempDir()
	e := apitest.New(t, apitest.Options{NoSeed: true, Cfg: httpapi.APIConfig{SetupPassword: setupSecret, ExtraMediaRoots: []string{extra}}})
	r := e.Do("POST", "/setup/admin", "", setupBody(setupSecret, "root"), "Origin", e.Server.URL)
	status(t, r, 201, "")
	var made wire.SetupResult
	r.JSON(t, &made)
	if len(made.MediaRoots) != 2 || made.MediaRoots[1] != extra {
		t.Fatalf("setup folders: %+v", made.MediaRoots)
	}
	token := e.Login("root", "cli").AccessToken
	var top, inside wire.FolderList
	e.Do("GET", "/admin/folders", token, nil).JSON(t, &top)
	if top.Path != "" || top.Parent != nil || len(top.Folders) != 2 {
		t.Fatalf("top: %+v", top)
	}
	r = e.Do("GET", "/admin/folders?path="+url.QueryEscape(extra), token, nil)
	status(t, r, 200, "")
	r.JSON(t, &inside)
	if inside.Parent == nil || *inside.Parent != "" {
		t.Fatalf("the way back to the list: %+v", inside)
	}
}

func TestFolderWriteTestNeedsAnAdministrator(t *testing.T) {
	e := apitest.New(t)
	user := e.Login("fixture-user-a", "phone")
	admin := e.Login("fixture-admin", "desk")
	var top wire.FolderList
	e.Do("GET", "/admin/folders", admin.AccessToken, nil).JSON(t, &top)
	body := wire.WriteTestRequest{Path: top.Path}
	status(t, e.Do("POST", "/admin/folders/write-test", "", body), 401, "")
	status(t, e.Do("POST", "/admin/folders/write-test", user.AccessToken, body), 403, "admin_required")
	r := e.Do("POST", "/admin/folders/write-test", admin.AccessToken, body)
	status(t, r, 200, "")
	var got wire.WriteTest
	r.JSON(t, &got)
	if !got.Writable || got.Path != top.Path {
		t.Fatalf("write test: %+v", got)
	}
	status(t, e.Do("POST", "/admin/folders/write-test", admin.AccessToken, wire.WriteTestRequest{Path: filepath.Dir(top.Path)}), 404, "folder_not_found")
}
