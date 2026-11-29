package library

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func names(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return strings.Join(out, ",")
}

func TestWriteTestLeavesTheFolderAsItWas(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "library")
	mkdirs(t, base, "library/books", "library-other")
	if err := os.WriteFile(filepath.Join(root, "books", "kept.epub"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{root, filepath.Join(root, "books")} {
		before := names(t, dir)
		got, err := TestWrite([]string{root}, dir)
		if err != nil || !got.Writable || got.Path != dir {
			t.Fatalf("%q: %+v %v", dir, got, err)
		}
		if after := names(t, dir); after != before {
			t.Fatalf("%q changed: %q to %q", dir, before, after)
		}
	}
	// Nothing outside the allowed folders is touched, and a file is not a folder.
	for _, dir := range []string{base, filepath.Join(base, "library-other"), root + string(filepath.Separator) + "..",
		filepath.Join(root, "missing"), filepath.Join(root, "books", "kept.epub"), "library", ""} {
		if _, err := TestWrite([]string{root}, dir); code(err) != "folder_not_found" {
			t.Errorf("%q: %s", dir, code(err))
		}
	}
	if got := names(t, filepath.Join(base, "library-other")); got != "" {
		t.Fatalf("an outside folder was written: %q", got)
	}
	if _, err := TestWrite(nil, root); code(err) != "write_test_unavailable" {
		t.Errorf("no media folder: %s", code(err))
	}
}

func TestWriteTestRefusesALinkThatLeadsOutside(t *testing.T) {
	base := t.TempDir()
	mkdirs(t, base, "library", "outside")
	link := filepath.Join(base, "library", "link")
	if err := os.Symlink(filepath.Join(base, "outside"), link); err != nil {
		t.Skip("this system does not allow creating links: ", err)
	}
	if _, err := TestWrite([]string{filepath.Join(base, "library")}, link); code(err) != "folder_not_found" {
		t.Fatalf("through a link: %s", code(err))
	}
}

func TestWriteTestReportsAFolderThatCannotBeWritten(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("folder permissions do not stop this account")
	}
	root := t.TempDir()
	if err := os.Chmod(root, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(root, 0o755) })
	got, err := TestWrite([]string{root}, root)
	if err != nil || got.Writable || !strings.Contains(got.Detail, "not allowed to write") {
		t.Fatalf("read-only folder: %+v %v", got, err)
	}
}
