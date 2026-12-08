package jobs_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
	"github.com/deranjer/ebooker/apps/server/internal/ingest"
	"github.com/deranjer/ebooker/apps/server/internal/jobs"
	"github.com/deranjer/ebooker/apps/server/internal/library"
	"github.com/deranjer/ebooker/apps/server/internal/testutil"
	"github.com/deranjer/ebooker/apps/server/internal/watch"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// A file copied into a watched library is cataloged without a scheduled or manual scan: the watcher's scan notes it
// and the follow-up after the stability time adds it (ADR-0050).
func TestWatchedLibraryCatalogsANewFileWithoutAScheduledScan(t *testing.T) {
	pool := testutil.MigratedDatabase(t)
	ctx := context.Background()
	root := t.TempDir()
	d, err := library.New(pool).Create(ctx, wire.CreateLibrary{Name: "Watched", Config: wire.LibraryConfig{
		Mode: "index", RootPath: root, ScanIntervalSecs: 3600, VerifyIntervalSecs: 86400, StabilitySecs: 30, ProviderOrder: []string{}}})
	if err != nil {
		t.Fatal(err)
	}
	lib := uuid.MustParse(d.Library.ID)

	o := fastOpts(1, 3)
	o.Scanner = &ingest.Scanner{Pool: pool, Inspector: realInspector(t)}
	client := startWorkers(t, pool, realInspector(t), o)
	enq := jobs.RiverEnqueuer{Client: client, MaxAttempts: 3}

	// The library's first scan has run, so nothing scheduled is due for an hour.
	first, _, err := jobs.RequestScan(ctx, pool, enq, lib, "manual")
	if err != nil {
		t.Fatal(err)
	}
	q := sqlcgen.New(pool)
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		r, _ := q.GetScanRun(ctx, first.ID)
		if r.State == "completed" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("first scan did not finish")
		}
	}

	wctx, cancel := context.WithCancel(ctx)
	defer cancel()
	w := &watch.Watcher{Quiet: 500 * time.Millisecond, Refresh: time.Hour,
		List: func(context.Context) ([]watch.Target, error) { return []watch.Target{{Library: lib, Root: root}}, nil },
		Fire: func(ctx context.Context, id uuid.UUID) error { return jobs.WatchScan(ctx, pool, enq, client, id) }}
	go w.Run(wctx)
	time.Sleep(500 * time.Millisecond)

	testutil.FFmpeg(t, append(testutil.Sine(1), "-c:a", "libmp3lame", filepath.Join(root, "new.mp3"))...)

	for deadline := time.Now().Add(75 * time.Second); ; time.Sleep(250 * time.Millisecond) {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM file_observations WHERE library_id=$1`, lib).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the new file was not cataloged after the stability time")
		}
	}
	var triggers []string
	rows, _ := pool.Query(ctx, `SELECT trigger FROM scan_runs WHERE library_id=$1 ORDER BY created_at`, lib)
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		triggers = append(triggers, s)
	}
	for _, tr := range triggers[1:] {
		if tr != "event" {
			t.Fatalf("scans after the first: %v; want only watcher scans", triggers)
		}
	}
}
