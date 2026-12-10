package httpapi_test

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/deranjer/ebooker/apps/server/internal/apitest"
	"github.com/deranjer/ebooker/apps/server/internal/seed"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// ADR-0165: administrators see whether the server can write to each folder it writes to.
func TestStorageReport(t *testing.T) {
	e := apitest.New(t)
	root, _ := filepath.Abs(t.TempDir())
	admin := e.Login(seed.AdminName, "cli").AccessToken
	user := e.Login("fixture-user-a", "phone").AccessToken
	lib := setupLibrary(t, e, admin, root).Library.ID

	if r := e.Do("GET", "/admin/storage", user, nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("a non-admin must not see storage checks: %d", r.StatusCode)
	}
	var rep wire.StorageReport
	r := e.Do("GET", "/admin/storage", admin, nil)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("storage: %d %s", r.StatusCode, r.Body)
	}
	r.JSON(t, &rep)
	kinds := map[string]wire.StorageCheck{}
	for _, c := range rep.Checks {
		kinds[c.Kind] = c
	}
	if rep.Problems != 0 || kinds["cache"].State != "ok" || kinds["temp"].State != "ok" || kinds["library"].State != "ok" {
		t.Fatalf("all writable: %+v", rep)
	}
	if l := kinds["library"]; l.LibraryID == nil || l.LibraryID.String() != lib || l.Path != root {
		t.Fatalf("library check: %+v", l)
	}
	entries, _ := os.ReadDir(root)
	if len(entries) != 0 {
		t.Fatalf("the check left %d files in the library", len(entries))
	}

	// A managed library whose folder went away, and a cache that cannot be written.
	if err := os.Remove(root); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(e.CacheDir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(e.CacheDir, []byte("not a folder"), 0o600); err != nil {
		t.Fatal(err)
	}
	e.Do("GET", "/admin/storage", admin, nil).JSON(t, &rep)
	kinds = map[string]wire.StorageCheck{}
	for _, c := range rep.Checks {
		kinds[c.Kind] = c
	}
	if rep.Problems != 2 || kinds["library"].State != "missing" || kinds["cache"].State != "not_writable" {
		t.Fatalf("two problems expected: %+v", rep)
	}
}
