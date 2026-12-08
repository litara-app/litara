package podcasts

import (
	"os"
	"path/filepath"
	"testing"
)

// A file name that is not UTF-8 (common on older shares) cannot be stored in PostgreSQL, so it is left out.
func TestAudioFilesSkipsNamesThatAreNotUTF8(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"Show 1.mp3", "Caf\xe9 2.mp3", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o644); err != nil {
			t.Skipf("this file system refuses the name %q: %v", n, err)
		}
	}
	got, err := audioFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].name != "Show 1.mp3" {
		t.Fatalf("got %+v", got)
	}
}
