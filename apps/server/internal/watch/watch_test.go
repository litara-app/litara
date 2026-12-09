package watch

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

type fires struct {
	mu  sync.Mutex
	got []uuid.UUID
	ch  chan uuid.UUID
}

func newFires() *fires { return &fires{ch: make(chan uuid.UUID, 64)} }

func (f *fires) fire(_ context.Context, id uuid.UUID) error {
	f.mu.Lock()
	f.got = append(f.got, id)
	f.mu.Unlock()
	f.ch <- id
	return nil
}

func (f *fires) wait(t *testing.T, want uuid.UUID, within time.Duration) {
	t.Helper()
	select {
	case id := <-f.ch:
		if id != want {
			t.Fatalf("scan asked for %s, want %s", id, want)
		}
	case <-time.After(within):
		t.Fatalf("no scan asked for within %s", within)
	}
}

func (f *fires) none(t *testing.T, within time.Duration) {
	t.Helper()
	select {
	case id := <-f.ch:
		t.Fatalf("unexpected scan for %s", id)
	case <-time.After(within):
	}
}

func start(t *testing.T, w *Watcher) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); w.Run(ctx) }()
	t.Cleanup(func() { cancel(); <-done })
	time.Sleep(300 * time.Millisecond) // let the first listing add its watches
}

func TestChangesAskForOneScanAfterQuiet(t *testing.T) {
	root := t.TempDir()
	lib := uuid.New()
	f := newFires()
	start(t, &Watcher{Quiet: 200 * time.Millisecond, Refresh: time.Hour, Fire: f.fire,
		List: func(context.Context) ([]Target, error) { return []Target{{Library: lib, Root: root}}, nil }})

	f.none(t, 400*time.Millisecond) // starting to watch is not a change
	for i := range 5 {
		if err := os.WriteFile(filepath.Join(root, "book.epub"), []byte{byte(i)}, 0o644); err != nil {
			t.Fatal(err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	f.wait(t, lib, 2*time.Second)
	f.none(t, 500*time.Millisecond) // a burst is one scan
}

func TestNewFolderIsFollowed(t *testing.T) {
	root := t.TempDir()
	lib := uuid.New()
	f := newFires()
	start(t, &Watcher{Quiet: 150 * time.Millisecond, Refresh: time.Hour, Fire: f.fire,
		List: func(context.Context) ([]Target, error) { return []Target{{Library: lib, Root: root}}, nil }})

	dir := filepath.Join(root, "Author", "Book")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f.wait(t, lib, 2*time.Second)
	if err := os.WriteFile(filepath.Join(dir, "01.mp3"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.wait(t, lib, 2*time.Second) // the file inside the new folder is seen
}

func TestLongCopyStillAsksForScans(t *testing.T) {
	root := t.TempDir()
	lib := uuid.New()
	f := newFires()
	start(t, &Watcher{Quiet: 300 * time.Millisecond, MaxWait: 500 * time.Millisecond, Refresh: time.Hour, Fire: f.fire,
		List: func(context.Context) ([]Target, error) { return []Target{{Library: lib, Root: root}}, nil }})

	p := filepath.Join(root, "big.m4b")
	deadline := time.Now().Add(1500 * time.Millisecond)
	fh, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer fh.Close()
	for time.Now().Before(deadline) {
		if _, err := fh.Write([]byte("chunk")); err != nil {
			t.Fatal(err)
		}
		time.Sleep(100 * time.Millisecond) // never quiet for 300 ms
	}
	f.mu.Lock()
	n := len(f.got)
	f.mu.Unlock()
	if n < 2 {
		t.Fatalf("%d scans during a 1.5 s copy with a 0.5 s limit; want at least 2", n)
	}
}

func TestIgnoredNamesAndRemovedLibraries(t *testing.T) {
	root := t.TempDir()
	lib := uuid.New()
	f := newFires()
	var mu sync.Mutex
	targets := []Target{{Library: lib, Root: root}}
	start(t, &Watcher{Quiet: 100 * time.Millisecond, Refresh: 100 * time.Millisecond, Fire: f.fire,
		List: func(context.Context) ([]Target, error) {
			mu.Lock()
			defer mu.Unlock()
			return append([]Target(nil), targets...), nil
		}})

	if err := os.WriteFile(filepath.Join(root, ".DS_Store"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.none(t, 400*time.Millisecond)

	mu.Lock()
	targets = nil
	mu.Unlock()
	time.Sleep(400 * time.Millisecond)
	if err := os.WriteFile(filepath.Join(root, "book.pdf"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.none(t, 400*time.Millisecond) // a library that is no longer listed is no longer watched
}

func TestMissingRootIsLeftToScheduledScans(t *testing.T) {
	lib := uuid.New()
	f := newFires()
	calls := make(chan struct{}, 16)
	// Made once: the watcher keeps listing until the test's cleanup stops it, and a t.TempDir() made inside List
	// could be created while the earlier temp directories were being removed, failing that removal.
	gone := filepath.Join(t.TempDir(), "gone")
	start(t, &Watcher{Quiet: 100 * time.Millisecond, Refresh: 100 * time.Millisecond, Fire: f.fire,
		List: func(context.Context) ([]Target, error) {
			select {
			case calls <- struct{}{}:
			default:
			}
			return []Target{{Library: lib, Root: gone}}, nil
		}})
	time.Sleep(400 * time.Millisecond)
	if len(calls) < 2 {
		t.Fatalf("library list read %d times; the watcher stopped after a missing root", len(calls))
	}
	f.none(t, 200*time.Millisecond)
}
