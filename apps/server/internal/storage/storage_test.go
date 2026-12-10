package storage

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// unwritable returns a path whose creation fails for any user: it lies under a regular file.
func unwritable(t *testing.T) string {
	t.Helper()
	f := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(f, "cache")
}

func TestProbe(t *testing.T) {
	dir := t.TempDir()
	if st, _ := Probe(dir, false); st != StateOK {
		t.Fatalf("writable dir: %s", st)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatalf("probe left %d files", len(entries))
	}
	if st, _ := Probe(filepath.Join(dir, "absent"), false); st != StateMissing {
		t.Fatalf("absent dir without create: %s", st)
	}
	if st, _ := Probe(filepath.Join(dir, "a", "b"), true); st != StateOK {
		t.Fatalf("absent dir with create: %s", st)
	}
	if st, _ := Probe(unwritable(t), true); st != StateNotWritable {
		t.Fatalf("uncreatable dir: %s", st)
	}
}

func TestWhy(t *testing.T) {
	if m := Why(&os.PathError{Op: "mkdir", Path: "/.cache", Err: syscall.EROFS}); !strings.Contains(m, "read-only") || strings.Contains(m, "/.cache") {
		t.Fatalf("EROFS message: %q", m)
	}
	if m := Why(os.ErrPermission); !strings.Contains(m, "PUID") {
		t.Fatalf("permission message: %q", m)
	}
}

func TestResolveCache(t *testing.T) {
	tmp := t.TempDir()
	noUser := func() (string, error) { return "", errors.New("no home") }

	want := filepath.Join(t.TempDir(), "cache")
	if c := ResolveCache(want, noUser, tmp); c.Dir != want || c.State != StateOK {
		t.Fatalf("configured writable: %+v", c)
	}

	// A read-only root: the configured (or home) folder fails, so the cache moves into the temporary folder.
	bad := unwritable(t)
	c := ResolveCache(bad, noUser, tmp)
	if c.Dir != filepath.Join(tmp, "litara-cache") || c.State != StateFallback || !strings.Contains(c.Message, bad) {
		t.Fatalf("configured unwritable: %+v", c)
	}
	home := filepath.Dir(bad)
	c = ResolveCache("", func() (string, error) { return home, nil }, tmp)
	if c.State != StateFallback || !strings.Contains(c.Message, "LITARA_CACHE_DIR") {
		t.Fatalf("home cache unwritable: %+v", c)
	}

	user := t.TempDir()
	if c := ResolveCache("", func() (string, error) { return user, nil }, tmp); c.Dir != filepath.Join(user, "litara") || c.State != StateOK {
		t.Fatalf("home cache: %+v", c)
	}

	if c := ResolveCache(bad, noUser, unwritable(t)); c.Dir != "" || c.State != StateUnavailable {
		t.Fatalf("nothing writable: %+v", c)
	}
}
