package jobs_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/deranjer/ebooker/apps/server/internal/ingest"
	"github.com/deranjer/ebooker/apps/server/internal/jobs"
	"github.com/deranjer/ebooker/apps/server/internal/library"
	"github.com/deranjer/ebooker/apps/server/internal/testutil"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// triggers lists a library's scan runs, oldest first, as trigger:state.
func triggers(t *testing.T, pool *pgxpool.Pool, lib uuid.UUID) string {
	t.Helper()
	var out string
	if err := pool.QueryRow(context.Background(),
		`SELECT coalesce(string_agg(trigger || ':' || state, ' ' ORDER BY created_at), '') FROM scan_runs WHERE library_id=$1`, lib).Scan(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) {
		if ok() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("timed out waiting for " + what)
}

// A scan only notes a new file. The server asks for the scan that adds it, so nobody has to scan twice by hand or wait
// for the next scheduled scan; and that follow-up never asks for another.
func TestAScanWithSettlingFilesAsksForOneFollowUp(t *testing.T) {
	for _, keepsChanging := range []bool{false, true} {
		name := map[bool]string{false: "the file settles", true: "the file is still changing"}[keepsChanging]
		t.Run(name, func(t *testing.T) {
			pool := testutil.MigratedDatabase(t)
			ctx := context.Background()
			root := t.TempDir()
			book := filepath.Join(root, "a.mp3")
			testutil.FFmpeg(t, append(testutil.Sine(1), "-c:a", "libmp3lame", book)...)
			d, err := library.New(pool).Create(ctx, wire.CreateLibrary{Name: "Follow-up", Config: wire.LibraryConfig{
				Mode: "index", RootPath: root, ScanIntervalSecs: 900, VerifyIntervalSecs: 86400, StabilitySecs: 30, ProviderOrder: []string{}}})
			if err != nil {
				t.Fatal(err)
			}
			lib := uuid.MustParse(d.Library.ID)
			o := fastOpts(1, 3)
			o.Scanner = &ingest.Scanner{Pool: pool, Inspector: realInspector(t)}
			client := startWorkers(t, pool, realInspector(t), o)
			// A library never scanned is also due, so the scheduler may have asked first; either way one scan runs.
			if _, _, err := jobs.RequestScan(ctx, pool, jobs.RiverEnqueuer{Client: client, MaxAttempts: 3}, lib, "manual"); err != nil {
				t.Fatal(err)
			}

			var wait float64
			var lastErr error
			t.Cleanup(func() {
				if t.Failed() {
					var jobsSeen string
					_ = pool.QueryRow(context.Background(), `SELECT coalesce(string_agg(kind || ':' || state, ' '), '') FROM river_job`).Scan(&jobsSeen)
					t.Log("query:", lastErr, "jobs:", jobsSeen, "runs:", triggers(t, pool, lib))
				}
			})
			eventually(t, "the follow-up to be scheduled", func() bool {
				err := pool.QueryRow(ctx, `SELECT extract(epoch FROM scheduled_at - created_at)::float8 FROM river_job
					WHERE kind='scan_recheck' AND args->>'library_id'=$1`, lib.String()).Scan(&wait)
				if err != nil {
					lastErr = err
				}
				return err == nil
			})
			if wait < 30 || wait > 40 {
				t.Fatalf("follow-up %.1fs after the scan, want just over the 30s stability time", wait)
			}
			eventually(t, "the first scan to finish", func() bool { return strings.HasSuffix(triggers(t, pool, lib), ":completed") })

			// Let the stability time pass and bring the follow-up forward, instead of waiting for it.
			if _, err := pool.Exec(ctx, `UPDATE file_candidates SET first_seen_at = first_seen_at - interval '31 seconds' WHERE library_id=$1`, lib); err != nil {
				t.Fatal(err)
			}
			if keepsChanging {
				later := time.Now().Add(time.Minute)
				if err := os.Chtimes(book, later, later); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := pool.Exec(ctx, `UPDATE river_job SET scheduled_at = now() WHERE kind='scan_recheck'`); err != nil {
				t.Fatal(err)
			}
			// Not by position: the order comes from the database clock, which can step back between two runs.
			eventually(t, "the follow-up scan", func() bool { return strings.Contains(triggers(t, pool, lib), "event:completed") })

			var files, rechecks int
			if err := pool.QueryRow(ctx, `SELECT count(*) FROM file_observations WHERE library_id=$1`, lib).Scan(&files); err != nil {
				t.Fatal(err)
			}
			if err := pool.QueryRow(ctx, `SELECT count(*) FROM river_job WHERE kind='scan_recheck'`).Scan(&rechecks); err != nil {
				t.Fatal(err)
			}
			want := map[bool]int{false: 1, true: 0}[keepsChanging]
			if files != want || rechecks != 1 || strings.Count(triggers(t, pool, lib), ":") != 2 {
				t.Fatalf("files %d (want %d), follow-ups asked for %d (want 1), runs %q", files, want, rechecks, triggers(t, pool, lib))
			}
		})
	}
}

// active says whether the library has a scan queued or running.
func active(t *testing.T, pool *pgxpool.Pool, lib uuid.UUID) bool {
	t.Helper()
	var yes bool
	if err := pool.QueryRow(context.Background(),
		`SELECT EXISTS (SELECT 1 FROM scan_runs WHERE library_id=$1 AND state IN ('queued','running'))`, lib).Scan(&yes); err != nil {
		t.Fatal(err)
	}
	return yes
}
