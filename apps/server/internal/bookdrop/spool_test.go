package bookdrop

import (
	"path/filepath"
	"testing"
)

// Uploads failed with 422 "cannot read multipart form" on a read-only container root: the spool moves into the drop.
func TestSpoolDir(t *testing.T) {
	drop := t.TempDir()
	if d, err := SpoolDir(drop); err != nil || d != "" {
		t.Fatalf("a working temporary folder is kept: %q %v", d, err)
	}
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
	d, err := SpoolDir(drop)
	if err != nil || d != filepath.Join(drop, SpoolDirName) {
		t.Fatalf("spool: %q %v", d, err)
	}
	if !writable(d) {
		t.Fatal("the spool folder is not writable")
	}
	if d, _ := SpoolDir(""); d != "" {
		t.Fatalf("no book drop, no spool: %q", d)
	}
}
