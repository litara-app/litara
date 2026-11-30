package jobs_test

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/ingest"
	"github.com/deranjer/ebooker/apps/server/internal/inspect"
	"github.com/deranjer/ebooker/apps/server/internal/jobs"
	"github.com/deranjer/ebooker/apps/server/internal/library"
	"github.com/deranjer/ebooker/apps/server/internal/testutil"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// slowInspector makes a handful of files take as long as a large library would.
type slowInspector struct{ each time.Duration }

func (s slowInspector) Inspect(ctx context.Context, _ string) (*inspect.Result, error) {
	select {
	case <-time.After(s.each):
		return &inspect.Result{Completeness: inspect.Complete}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// A scan takes as long as the library is large, so the short limit that suits one inspection must not apply to it.
func TestAScanMayOutlastTheDefaultJobLimit(t *testing.T) {
	pool := testutil.MigratedDatabase(t)
	ctx := context.Background()
	root := t.TempDir()
	for i := range 4 {
		testutil.FFmpeg(t, append(testutil.Sine(1), "-c:a", "libmp3lame", filepath.Join(root, fmt.Sprintf("%d.mp3", i)))...)
	}
	d, err := library.New(pool).Create(ctx, wire.CreateLibrary{Name: "Large", Config: wire.LibraryConfig{
		Mode: "index", RootPath: root, ScanIntervalSecs: 900, VerifyIntervalSecs: 86400, StabilitySecs: 30, ProviderOrder: []string{}}})
	if err != nil {
		t.Fatal(err)
	}
	lib := uuid.MustParse(d.Library.ID)
	o := fastOpts(1, 3)
	o.JobTimeout, o.RescueStuckAfter = time.Second, 2*time.Second
	o.Scanner = &ingest.Scanner{Pool: pool, Inspector: slowInspector{each: 600 * time.Millisecond}}
	client := startWorkers(t, pool, realInspector(t), o)
	enq := jobs.RiverEnqueuer{Client: client, MaxAttempts: 1}
	if _, _, err := jobs.RequestScan(ctx, pool, enq, lib, "manual"); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the first scan", func() bool { return triggers(t, pool, lib) != "" && !active(t, pool, lib) })
	if _, err := pool.Exec(ctx, `UPDATE file_candidates SET first_seen_at = first_seen_at - interval '31 seconds' WHERE library_id=$1`, lib); err != nil {
		t.Fatal(err)
	}
	if _, _, err := jobs.RequestScan(ctx, pool, enq, lib, "manual"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(20 * time.Second)
	for active(t, pool, lib) && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	var files int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM file_observations WHERE library_id=$1`, lib).Scan(&files); err != nil {
		t.Fatal(err)
	}
	if files != 4 || active(t, pool, lib) {
		t.Fatalf("files %d (want 4), a scan still active: %v, runs %q", files, active(t, pool, lib), triggers(t, pool, lib))
	}
}
