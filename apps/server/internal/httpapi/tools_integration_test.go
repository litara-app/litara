package httpapi_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/deranjer/ebooker/apps/server/internal/apitest"
	"github.com/deranjer/ebooker/apps/server/internal/seed"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// ADR-0137: three read-only administrator lists. Every query must run against the real schema, so each is called once
// on a scanned library; a reader is refused.
func TestToolsLists(t *testing.T) {
	e := apitest.New(t)
	root, _ := filepath.Abs(filepath.Join(e.Cfg.MediaRoot, "ebooks"))
	_ = os.MkdirAll(root, 0o755)
	admin := e.Login(seed.AdminName, "cli").AccessToken
	lib := setupLibrary(t, e, admin, root).Library.ID
	_ = os.MkdirAll(filepath.Join(root, "Stray Notes"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "Stray Notes", "metadata.opf"), []byte(`<package/>`), 0o644)
	scanTwice(t, e, admin, lib)

	for _, path := range []string{"/admin/tools/missing-files", "/admin/tools/duplicates?kind=identical_files", "/admin/tools/duplicates?kind=same_title",
		"/admin/tools/details-files", "/admin/tools/details-files?status=matches_none", "/admin/tools/chapter-health?kind=none", "/admin/tools/chapter-health?kind=edited"} {
		if x := e.Do("GET", path, admin, nil); x.StatusCode != 200 {
			t.Fatalf("%s: %d %s", path, x.StatusCode, x.Body)
		}
		sep := "?"
		if strings.Contains(path, "?") {
			sep = "&"
		}
		if x := e.Do("GET", path+sep+"libraryId="+lib, admin, nil); x.StatusCode != 200 {
			t.Fatalf("%s with a library: %d %s", path, x.StatusCode, x.Body)
		}
		reader := e.Login(seed.UserAName, "cli").AccessToken
		if x := e.Do("GET", path, reader, nil); x.StatusCode != 403 {
			t.Fatalf("%s as a reader: %d %s", path, x.StatusCode, x.Body)
		}
	}
	var counts wire.ChapterHealthList
	e.Do("GET", "/admin/tools/chapter-health", admin, nil).JSON(t, &counts)
	if counts.Items == nil {
		t.Fatalf("items must be a list: %+v", counts)
	}
}

// ADR-0138: a details file that matches no book is listed under Tools, not asked about under Needs attention.
func TestUnmatchedDetailsFileIsListedNotAsked(t *testing.T) {
	e := apitest.New(t)
	root, _ := filepath.Abs(filepath.Join(e.Cfg.MediaRoot, "ebooks"))
	_ = os.MkdirAll(filepath.Join(root, "Stray Notes"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "Stray Notes", "metadata.opf"), []byte(`<package/>`), 0o644)
	admin := e.Login(seed.AdminName, "cli").AccessToken
	lib := setupLibrary(t, e, admin, root).Library.ID
	scanTwice(t, e, admin, lib)
	var att wire.AttentionList
	e.Do("GET", "/admin/attention", admin, nil).JSON(t, &att)
	if att.Total != 0 {
		t.Fatalf("an unmatched details file is not a question: %+v", att)
	}
	var files wire.DetailsFileList
	e.Do("GET", "/admin/tools/details-files", admin, nil).JSON(t, &files)
	if files.Total != 1 || files.Items[0].Path != "Stray Notes/metadata.opf" || files.Items[0].Status != "matches_none" {
		t.Fatalf("listed as matching no book: %+v", files)
	}
}
