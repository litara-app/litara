package httpapi_test

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/deranjer/ebooker/apps/server/internal/apitest"
	"github.com/deranjer/ebooker/apps/server/internal/seed"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

func uploadToDrop(t *testing.T, e *apitest.Env, token string, files map[string][]byte, order ...string) apitest.Response {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for _, name := range order {
		w, err := mw.CreateFormFile("files", name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(files[name])
	}
	_ = mw.Close()
	return e.Do("POST", "/admin/book-drop/files", token, buf.Bytes(), "Content-Type", mw.FormDataContentType())
}

func aged(t *testing.T, p string) {
	t.Helper()
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
}

// ADR-0140: uploads land complete and never replace a file, nothing is imported before a reviewed plan, and a drop
// file is removed only after its copy is verified in the library.
func TestBookDropFlowOverHTTP(t *testing.T) {
	e := apitest.New(t)
	root, _ := filepath.Abs(t.TempDir())
	drop := e.BookDrop.Root
	admin := e.Login(seed.AdminName, "cli").AccessToken
	user := e.Login("fixture-user-a", "phone").AccessToken
	lib := setupLibrary(t, e, admin, root).Library.ID

	if r := e.Do("GET", "/admin/book-drop", user, nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("a non-admin must not see the book drop: %d", r.StatusCode)
	}
	// ADR-0157: the book drop starts off, even with a folder set, until an administrator turns it on.
	var bd wire.BookDrop
	e.Do("GET", "/admin/book-drop", admin, nil).JSON(t, &bd)
	if bd.Enabled {
		t.Fatal("the book drop must start off")
	}
	status(t, uploadToDrop(t, e, admin, map[string][]byte{"a.epub": []byte("x")}, "a.epub"), 404, "book_drop_off")
	status(t, e.Do("PUT", "/admin/book-drop-settings", user, wire.BookDropSettingsWrite{Enabled: true}), 403, "admin_required")
	var st wire.BookDropSettings
	r := e.Do("PUT", "/admin/book-drop-settings", admin, wire.BookDropSettingsWrite{Enabled: true})
	r.JSON(t, &st)
	if !st.Enabled || st.Folder != "ok" || st.Path != drop {
		t.Fatalf("turned on: %s", r.Body)
	}

	r = e.Do("GET", "/admin/book-drop", admin, nil)
	r.JSON(t, &bd)
	if !bd.Enabled || len(bd.Files) != 0 {
		t.Fatalf("empty drop: %s", r.Body)
	}

	// Uploads: the name is reduced to its last element, a second copy gets a suffix, and unsupported files are refused.
	src := filepath.Join(t.TempDir(), "a.mp3")
	audioAt(t, src, 440, "album", "Dropped", "artist", "Someone")
	mp3, _ := os.ReadFile(src)
	if r = uploadToDrop(t, e, admin, map[string][]byte{"tool.exe": []byte("x")}, "tool.exe"); r.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("unsupported upload: %d %s", r.StatusCode, r.Body)
	}
	if r = uploadToDrop(t, e, user, map[string][]byte{"a.mp3": mp3}, "a.mp3"); r.StatusCode != http.StatusForbidden {
		t.Fatalf("a non-admin must not upload: %d", r.StatusCode)
	}
	r = uploadToDrop(t, e, admin, map[string][]byte{"../../a.mp3": mp3, "a.mp3": mp3}, "../../a.mp3", "a.mp3")
	if r.StatusCode != http.StatusCreated {
		t.Fatalf("upload: %d %s", r.StatusCode, r.Body)
	}
	var up wire.BookDropUploaded
	r.JSON(t, &up)
	if len(up.Paths) != 2 || up.Paths[0] != "a.mp3" || up.Paths[1] != "a (2).mp3" {
		t.Fatalf("uploaded names: %v", up.Paths)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(drop), "a.mp3")); err == nil {
		t.Fatal("an upload escaped the drop folder")
	}

	// A file copied in by other means waits for the stability time.
	if err := os.MkdirAll(filepath.Join(drop, "Series", "Two"), 0o755); err != nil {
		t.Fatal(err)
	}
	audioAt(t, filepath.Join(drop, "Series", "Two", "b.mp3"), 660, "album", "Second", "artist", "Someone")
	r = e.Do("GET", "/admin/book-drop", admin, nil)
	r.JSON(t, &bd)
	ready := map[string]bool{}
	for _, f := range bd.Files {
		ready[f.Path] = f.Ready
	}
	if len(bd.Files) != 3 || !ready["a.mp3"] || !ready["a (2).mp3"] || ready["Series/Two/b.mp3"] {
		t.Fatalf("listing: %s", r.Body)
	}
	plan := func(files ...string) apitest.Response {
		return e.Do("POST", "/admin/libraries/"+lib+"/book-drop-imports", admin, map[string]any{"files": files})
	}
	if r = plan("a.mp3", "Series/Two/b.mp3"); r.StatusCode != http.StatusConflict || r.Code() != "book_drop_file_arriving" {
		t.Fatalf("an arriving file must not be planned: %d %s", r.StatusCode, r.Body)
	}
	if r = plan("../outside.mp3"); r.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("a path outside the drop: %d %s", r.StatusCode, r.Body)
	}
	aged(t, filepath.Join(drop, "Series", "Two", "b.mp3"))

	// The plan copies nothing and removes nothing until it is approved and run.
	r = plan("a.mp3", "Series/Two/b.mp3")
	if r.StatusCode != http.StatusCreated {
		t.Fatalf("plan: %d %s", r.StatusCode, r.Body)
	}
	var p wire.ImportPlan
	r.JSON(t, &p)
	if p.Origin != "drop" || len(p.Items) != 2 || p.State != "planned" {
		t.Fatalf("plan: %s", r.Body)
	}
	base := "/admin/libraries/" + lib + "/imports/" + p.ID
	if r = e.Do("POST", base+"/approve", admin, nil); r.StatusCode != http.StatusNoContent {
		t.Fatalf("approve: %d %s", r.StatusCode, r.Body)
	}
	if _, err := os.Stat(filepath.Join(drop, "a.mp3")); err != nil {
		t.Fatal("approval alone must not remove anything")
	}
	if r = e.Do("POST", base+"/execute", admin, nil); r.StatusCode != http.StatusAccepted {
		t.Fatalf("execute: %d %s", r.StatusCode, r.Body)
	}
	e.RunQueued()
	r = e.Do("GET", base, admin, nil)
	r.JSON(t, &p)
	if p.State != "completed" {
		t.Fatalf("after run: %s", r.Body)
	}
	for _, it := range p.Items {
		if it.State != "published" || it.Detail == nil || *it.Detail != "removed from the book drop" {
			t.Fatalf("item after run: %s", r.Body)
		}
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(it.TargetRel))); err != nil {
			t.Fatalf("library copy of %s missing: %v", it.SourceRel, err)
		}
		if _, err := os.Stat(filepath.Join(drop, filepath.FromSlash(it.SourceRel))); !os.IsNotExist(err) {
			t.Fatalf("%s is still in the drop folder", it.SourceRel)
		}
	}
	if _, err := os.Stat(filepath.Join(drop, "Series")); !os.IsNotExist(err) {
		t.Fatal("the emptied folders should be removed")
	}
	if _, err := os.Stat(drop); err != nil {
		t.Fatal("the drop folder itself must stay")
	}

	// An item the reviewer skips (as for a duplicate) is not copied and stays in the drop folder.
	r = plan("a (2).mp3")
	r.JSON(t, &p)
	if r.StatusCode != http.StatusCreated {
		t.Fatalf("second plan: %d %s", r.StatusCode, r.Body)
	}
	base = "/admin/libraries/" + lib + "/imports/" + p.ID
	if r = e.Do("PUT", base+"/items/"+p.Items[0].ID, admin, map[string]any{"decision": "skip"}); r.StatusCode != http.StatusNoContent {
		t.Fatalf("skip: %d %s", r.StatusCode, r.Body)
	}
	_ = e.Do("POST", base+"/approve", admin, nil)
	_ = e.Do("POST", base+"/execute", admin, nil)
	e.RunQueued()
	if _, err := os.Stat(filepath.Join(drop, "a (2).mp3")); err != nil {
		t.Fatal("a skipped file must stay in the drop folder")
	}

	// A file changed after review is not copied and stays.
	audioAt(t, filepath.Join(drop, "c.mp3"), 880, "album", "Third", "artist", "Someone")
	aged(t, filepath.Join(drop, "c.mp3"))
	r = plan("c.mp3")
	r.JSON(t, &p)
	base = "/admin/libraries/" + lib + "/imports/" + p.ID
	_ = e.Do("POST", base+"/approve", admin, nil)
	if err := os.WriteFile(filepath.Join(drop, "c.mp3"), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = e.Do("POST", base+"/execute", admin, nil)
	e.RunQueued()
	if b, _ := os.ReadFile(filepath.Join(drop, "c.mp3")); string(b) != "changed" {
		t.Fatal("a file changed after review must stay as it is")
	}

	// Deleting from the drop folder: admin only, drop folder only.
	if r = e.Do("DELETE", "/admin/book-drop/files?path=a%20(2).mp3", user, nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("a non-admin delete: %d", r.StatusCode)
	}
	if r = e.Do("DELETE", "/admin/book-drop/files?path=..%2Fa.mp3", admin, nil); r.StatusCode != http.StatusNotFound {
		t.Fatalf("a delete outside the drop: %d %s", r.StatusCode, r.Body)
	}
	if r = e.Do("DELETE", "/admin/book-drop/files?path=a%20(2).mp3", admin, nil); r.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: %d %s", r.StatusCode, r.Body)
	}
	if _, err := os.Stat(filepath.Join(drop, "a (2).mp3")); !os.IsNotExist(err) {
		t.Fatal("the deleted file is still there")
	}
}
