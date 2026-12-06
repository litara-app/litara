package httpapi_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/deranjer/ebooker/apps/server/internal/apitest"
	"github.com/deranjer/ebooker/apps/server/internal/seed"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// ADR-0134: one list across the libraries an administrator manages, a page at a time, answered or ignored through the
// existing resolve endpoint. Readers see none of it.
func TestNeedsAttentionList(t *testing.T) {
	e := apitest.New(t)
	root, _ := filepath.Abs(filepath.Join(e.Cfg.MediaRoot, "ebooks"))
	_ = os.MkdirAll(root, 0o755)
	admin := e.Login(seed.AdminName, "cli").AccessToken
	lib := setupLibrary(t, e, admin, root).Library.ID
	// Same title and authors with nothing to prove they are one book is a question; so is each copy after the first.
	for i, dir := range []string{"A", "B", "C"} {
		_ = os.MkdirAll(filepath.Join(root, dir), 0o755)
		for j, isbn := range []string{"", "978000000000" + string(rune('1'+i)), "978000000001" + string(rune('1'+i))} {
			title := "Twin " + dir
			p := filepath.Join(root, dir, title+" "+string(rune('a'+j))+".epub")
			epubIn(t, p, title, "Author "+dir, isbn, "en")
		}
	}
	scanTwice(t, e, admin, lib)

	list := func(query string) wire.AttentionList {
		t.Helper()
		x := e.Do("GET", "/admin/attention"+query, admin, nil)
		if x.StatusCode != 200 {
			t.Fatalf("list: %d %s", x.StatusCode, x.Body)
		}
		var out wire.AttentionList
		x.JSON(t, &out)
		return out
	}
	first := list("?size=2")
	if first.Total != 6 || len(first.Items) != 2 || first.Items[0].Situation != "same_book" || first.Items[0].LibraryID != lib {
		t.Fatalf("first page: %+v", first)
	}
	if second := list("?size=2&page=1"); len(second.Items) != 2 {
		t.Fatalf("second page: %+v", second)
	}
	reader := e.Login(seed.UserAName, "cli").AccessToken
	if x := e.Do("GET", "/admin/attention", reader, nil); x.StatusCode != 403 {
		t.Fatalf("a reader: %d %s", x.StatusCode, x.Body)
	}
	resolve := "/admin/libraries/" + lib + "/reviews/" + first.Items[0].ID + "/resolve"
	if x := e.Do("POST", resolve, admin, map[string]any{"action": "ignore"}); x.StatusCode != 204 {
		t.Fatalf("ignore: %d %s", x.StatusCode, x.Body)
	}
	if x := e.Do("POST", resolve, admin, map[string]any{"action": "ignore"}); x.StatusCode != 409 {
		t.Fatalf("ignore twice: %d %s", x.StatusCode, x.Body)
	}
	scanTwice(t, e, admin, lib)
	if out := list("?libraryId=" + lib); out.Total != 5 {
		t.Fatalf("the ignored one stays away: %+v", out)
	}
}
