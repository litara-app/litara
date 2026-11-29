package library

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
)

func code(err error) string {
	if e, ok := apperr.As(err); ok {
		return e.Code
	}
	return fmt.Sprint(err)
}

func mkdirs(t *testing.T, base string, names ...string) {
	t.Helper()
	for _, n := range names {
		if err := os.MkdirAll(filepath.Join(base, filepath.FromSlash(n)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBrowseListsFoldersOnlyInsideTheAllowedOnes(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "media")
	mkdirs(t, base, "media/books/Author", "media/Audio", "media/.hidden", "media-secret/private")
	if err := os.WriteFile(filepath.Join(root, "a-file.epub"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := Browse([]string{root}, "")
	if err != nil {
		t.Fatal(err)
	}
	// Files and hidden folders are left out, and names sort without regard to case.
	if got.Path != root || got.Parent != nil || len(got.Folders) != 2 || got.Folders[0].Name != "Audio" || got.Folders[1].Name != "books" || got.Truncated {
		t.Fatalf("start: %+v", got)
	}
	got, err = Browse([]string{root}, got.Folders[1].Path)
	if err != nil || got.Parent == nil || *got.Parent != root || len(got.Folders) != 1 || got.Folders[0].Name != "Author" {
		t.Fatalf("books: %+v %v", got, err)
	}

	for _, dir := range []string{base, filepath.Join(base, "media-secret"), root + string(filepath.Separator) + ".." + string(filepath.Separator) + "media-secret",
		filepath.Join(root, "missing"), filepath.Join(root, "a-file.epub"), "books", root + "\x00"} {
		if _, err := Browse([]string{root}, dir); code(err) != "folder_not_found" {
			t.Errorf("%q: %s", dir, code(err))
		}
	}
	for _, none := range [][]string{nil, {""}} {
		if _, err := Browse(none, ""); code(err) != "browse_unavailable" {
			t.Errorf("no media folder: %s", code(err))
		}
	}
}

func TestBrowseRefusesALinkThatLeadsOutside(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "media")
	mkdirs(t, base, "media", "outside/private")
	link := filepath.Join(root, "link")
	if err := os.Symlink(filepath.Join(base, "outside"), link); err != nil {
		t.Skip("this system does not allow creating links: ", err)
	}
	got, err := Browse([]string{root}, "")
	if err != nil || len(got.Folders) != 0 {
		t.Fatalf("a link was listed: %+v %v", got, err)
	}
	for _, dir := range []string{link, filepath.Join(link, "private")} {
		if _, err := Browse([]string{root}, dir); code(err) != "folder_not_found" {
			t.Errorf("%q: %s", dir, code(err))
		}
	}
}

func TestBrowseSeveralAllowedFoldersAndTheLimit(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	for i := 0; i <= MaxFolders; i++ {
		mkdirs(t, a, fmt.Sprintf("f%04d", i))
	}
	top, err := Browse([]string{a, b}, "")
	if err != nil || top.Path != "" || top.Parent != nil || len(top.Folders) != 2 {
		t.Fatalf("top: %+v %v", top, err)
	}
	got, err := Browse([]string{a, b}, a)
	if err != nil || !got.Truncated || len(got.Folders) != MaxFolders || got.Parent == nil || *got.Parent != "" {
		t.Fatalf("a: %d truncated=%v parent=%v %v", len(got.Folders), got.Truncated, got.Parent, err)
	}
}
