package bookdrop

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// ADR-0157: Setup > Book drop says what is wrong with the folder.
func TestCheckFolderStates(t *testing.T) {
	if got := (&Service{}).Check(nil).State; got != FolderUnset {
		t.Fatalf("unset: %s", got)
	}
	if got := (*Service)(nil).Check(nil).State; got != FolderUnset {
		t.Fatalf("nil: %s", got)
	}
	dir := t.TempDir()
	if got := (&Service{Root: filepath.Join(dir, "nope")}).Check(nil).State; got != FolderMissing {
		t.Fatalf("missing: %s", got)
	}
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := (&Service{Root: file}).Check(nil).State; got != FolderNotFolder {
		t.Fatalf("file: %s", got)
	}
	drop := filepath.Join(dir, "drop")
	if err := os.Mkdir(drop, 0o755); err != nil {
		t.Fatal(err)
	}
	h := (&Service{Root: drop}).Check([]string{filepath.Join(dir, "library")})
	if h.State != FolderOK || h.Path != drop {
		t.Fatalf("ok: %+v", h)
	}
	if entries, _ := os.ReadDir(drop); len(entries) != 0 {
		t.Fatalf("the write check left %d files behind", len(entries))
	}
	if got := (&Service{Root: drop}).Check([]string{dir}).State; got != FolderInsideLibrary {
		t.Fatalf("inside a library: %s", got)
	}
	if got := (&Service{Root: dir}).Check([]string{drop}).State; got != FolderInsideLibrary {
		t.Fatalf("contains a library: %s", got)
	}
	if got := (&Service{Root: drop}).Check([]string{drop}).State; got != FolderInsideLibrary {
		t.Fatalf("is a library: %s", got)
	}
	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		if err := os.Chmod(drop, 0o555); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = os.Chmod(drop, 0o755) }()
		if got := (&Service{Root: drop}).Check(nil).State; got != FolderNotWritable {
			t.Fatalf("read-only: %s", got)
		}
	}
}
