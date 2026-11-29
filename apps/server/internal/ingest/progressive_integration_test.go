package ingest_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
	"github.com/deranjer/ebooker/apps/server/internal/ingest"
	"github.com/deranjer/ebooker/apps/server/internal/inspect"
)

// watching counts the books that can already be seen each time the scan reads another file, and those with only some of
// their two files.
type watching struct {
	ingest.Inspector
	seen *[]int
	half *int
	e    *env
}

func (w watching) Inspect(ctx context.Context, path string) (*inspect.Result, error) {
	var recordings int
	if err := w.e.pool.QueryRow(ctx, `SELECT count(*) FROM recordings WHERE library_id=$1`, w.e.lib).Scan(&recordings); err != nil {
		return nil, err
	}
	*w.seen = append(*w.seen, recordings)
	var partial int
	if err := w.e.pool.QueryRow(ctx, `SELECT count(*) FROM recordings r WHERE r.library_id=$1
		AND (SELECT count(*) FROM recording_files f WHERE f.recording_id = r.id) <> 2`, w.e.lib).Scan(&partial); err != nil {
		return nil, err
	}
	*w.half += partial
	return w.Inspector.Inspect(ctx, path)
}

// A large library fills while it is being scanned, and a folder is only ever shown whole.
func TestBooksAppearWhileAScanIsRunning(t *testing.T) {
	e := newEnv(t)
	const books, parts = 30, 2
	for b := range books {
		for p := range parts {
			e.audio(fmt.Sprintf("Book %02d/%02d.mp3", b, p+1), 200+b*10+p)
		}
	}
	var seen []int
	var half int
	e.scanner.Inspector = watching{Inspector: e.scanner.Inspector, seen: &seen, half: &half, e: e}
	out := e.settle()
	if out.Added != books*parts || len(seen) != books*parts {
		t.Fatalf("added %d, read %d, want %d", out.Added, len(seen), books*parts)
	}
	if seen[0] != 0 || seen[len(seen)-1] == 0 {
		t.Fatalf("books seen while reading: %v", seen)
	}
	recs := e.recordings()
	if len(recs) != books {
		t.Fatalf("%d recordings, want %d", len(recs), books)
	}
	if half != 0 {
		t.Fatalf("a book was shown with only some of its files %d times", half)
	}
}

// A run that is marked running while nothing executes it is closed, so its library can be scanned again.
func TestInterruptedRunsAreClosed(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	interrupt := func() []ingest.Interrupted {
		t.Helper()
		run, err := e.q.CreateScanRun(ctx, sqlcgen.CreateScanRunParams{LibraryID: e.lib, Trigger: "manual"})
		if err != nil {
			t.Fatalf("the library cannot be scanned again: %v", err)
		}
		if _, err := e.q.MarkScanRunning(ctx, sqlcgen.MarkScanRunningParams{ID: run.ID, Now: time.Now()}); err != nil {
			t.Fatal(err)
		}
		got, err := ingest.FailInterrupted(ctx, e.pool)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	for i := range 3 {
		got := interrupt()
		if len(got) != 1 || got[0].LibraryID != e.lib || got[0].Trigger != "manual" {
			t.Fatalf("interruption %d: %+v", i+1, got)
		}
		// The third in a row waits for the schedule instead of starting again at once.
		if want := i < 2; got[0].Restart != want {
			t.Fatalf("interruption %d: restart %v, want %v", i+1, got[0].Restart, want)
		}
	}
	if again, err := ingest.FailInterrupted(ctx, e.pool); err != nil || len(again) != 0 {
		t.Fatalf("closed runs were closed again: %+v %v", again, err)
	}
}

// blocking holds a scan in the middle of reading a file.
type blocking struct {
	ingest.Inspector
	reading, resume chan struct{}
}

func (b blocking) Inspect(ctx context.Context, path string) (*inspect.Result, error) {
	b.reading <- struct{}{}
	<-b.resume
	return b.Inspector.Inspect(ctx, path)
}

// A scan that is still working is never taken for an interrupted one, however long it takes.
func TestAWorkingScanIsNotTakenForInterrupted(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.audio("a.mp3", 300)
	e.scan("manual", time.Minute)
	b := blocking{Inspector: e.scanner.Inspector, reading: make(chan struct{}), resume: make(chan struct{})}
	e.scanner.Inspector = b
	e.now = e.now.Add(time.Minute)
	run, err := e.q.CreateScanRun(ctx, sqlcgen.CreateScanRunParams{LibraryID: e.lib, Trigger: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		out, err := e.scanner.Run(ctx, run.ID)
		if err == nil && out.Added != 1 {
			err = errors.New("the scan did not add the file")
		}
		done <- err
	}()
	<-b.reading
	got, err := ingest.FailInterrupted(ctx, e.pool)
	if err != nil || len(got) != 0 {
		t.Errorf("a working scan was closed: %+v %v", got, err)
	}
	// Nor does a second executor of the same run do its work again.
	if out, err := e.scanner.Run(ctx, run.ID); err != nil || out.FilesSeen != 0 {
		t.Errorf("a second executor ran: %+v %v", out, err)
	}
	close(b.resume)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
