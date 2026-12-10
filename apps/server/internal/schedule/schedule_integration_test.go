package schedule_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/riverqueue/river/rivertype"

	"github.com/deranjer/ebooker/apps/server/internal/schedule"
	"github.com/deranjer/ebooker/apps/server/internal/testutil"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

func find(t *testing.T, items []wire.ScheduledJob, key string) wire.ScheduledJob {
	t.Helper()
	for _, j := range items {
		if j.Key == key {
			return j
		}
	}
	t.Fatalf("job %q not listed", key)
	return wire.ScheduledJob{}
}

// The middleware records each run of a registered queue job: failures in a row, the error, the last success and the
// next run one interval after the last scheduled (not Run now) start. Other kinds pass straight through.
func TestMiddlewareRecordsRuns(t *testing.T) {
	pool := testutil.MigratedDatabase(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	s := schedule.New(pool, nil)
	s.Now = func() time.Time { return now }
	s.Add(schedule.Job{Key: "series_checks", Name: "Series checks", Group: schedule.GroupOnline, Every: time.Hour, Kind: "series_check",
		RunNow: func(context.Context) error { return nil }})
	mw := s.Middleware()
	work := func(kind string, err error, tags ...string) error {
		return mw.Work(ctx, &rivertype.JobRow{Kind: kind, Tags: tags}, func(context.Context) error {
			now = now.Add(1500 * time.Millisecond)
			return err
		})
	}
	if err := work("series_check", nil); err != nil {
		t.Fatal(err)
	}
	okAt := now.Add(-1500 * time.Millisecond)
	now = now.Add(time.Hour)
	boom := errors.New("hardcover: 429 Too Many Requests")
	if err := work("series_check", boom); !errors.Is(err, boom) {
		t.Fatalf("the job's error is not passed on: %v", err)
	}
	failAt := now.Add(-1500 * time.Millisecond)
	now = now.Add(10 * time.Minute)
	_ = work("series_check", boom, schedule.RunNowTag) // Run now: a failure, but the schedule does not move
	if err := work("inspect_file", boom); !errors.Is(err, boom) {
		t.Fatal(err)
	}

	items, err := s.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("listed %d jobs, want only the registered one", len(items))
	}
	j := items[0]
	if j.ConsecutiveFailures != 2 || j.LastRun == nil || j.LastRun.OK || j.LastRun.Error == nil || *j.LastRun.Error != boom.Error() {
		t.Fatalf("last run/failures wrong: %+v %+v", j, j.LastRun)
	}
	if j.LastRun.DurationMs != 1500 || j.Running || !j.CanRunNow || j.EverySeconds == nil || *j.EverySeconds != 3600 {
		t.Fatalf("row wrong: %+v", j)
	}
	if j.LastSuccessAt == nil || *j.LastSuccessAt != okAt.Format(time.RFC3339) {
		t.Fatalf("last success %v, want %v", j.LastSuccessAt, okAt)
	}
	if j.FailingSince == nil || *j.FailingSince != failAt.Format(time.RFC3339) {
		t.Fatalf("failing since %v, want %v", j.FailingSince, failAt)
	}
	if want := failAt.Add(time.Hour).Format(time.RFC3339); j.NextRunAt == nil || *j.NextRunAt != want {
		t.Fatalf("next run %v, want %v (an hour after the last scheduled start)", j.NextRunAt, want)
	}
	if len(j.History) != 3 || j.History[0].OK || !j.History[2].OK {
		t.Fatalf("history newest first: %+v", j.History)
	}

	// A success clears the run of failures.
	_ = work("series_check", nil)
	items, _ = s.List(ctx)
	if j := items[0]; j.ConsecutiveFailures != 0 || j.FailingSince != nil || !j.LastRun.OK {
		t.Fatalf("success did not clear failures: %+v", j)
	}
}

// History keeps only the newest runs of each job.
func TestHistoryIsTrimmed(t *testing.T) {
	pool := testutil.MigratedDatabase(t)
	ctx := context.Background()
	s := schedule.New(pool, nil)
	s.Add(schedule.Job{Key: "k", Name: "K", Group: schedule.GroupHousekeeping, Every: time.Minute, Kind: "k"})
	for i := 0; i < schedule.KeepRuns+5; i++ {
		_ = s.Middleware().Work(ctx, &rivertype.JobRow{Kind: "k"}, func(context.Context) error { return nil })
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM scheduled_job_runs WHERE job_key = 'k'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != schedule.KeepRuns {
		t.Fatalf("kept %d runs, want %d", n, schedule.KeepRuns)
	}
}

// Library scans and full checks are reported per library from scan_runs, with each library's next turn; a scan that
// found the folder unreadable counts as a failure. Podcast feeds list each subscribed feed.
func TestScansAndFeedsPerTarget(t *testing.T) {
	pool := testutil.MigratedDatabase(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	var fiction, comics, pods string
	if err := pool.QueryRow(ctx, `INSERT INTO libraries (name) VALUES ('Fiction') RETURNING id`).Scan(&fiction); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO libraries (name) VALUES ('Comics') RETURNING id`).Scan(&comics); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO libraries (name, content) VALUES ('Podcasts', 'podcasts') RETURNING id`).Scan(&pods); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO library_config (library_id, mode, root_path, scan_interval_secs, verify_interval_secs) VALUES
	      ($1, 'index', '/books/fiction', 3600, 86400), ($2, 'index', '/books/comics', 900, 86400), ($3, 'index', '/podcasts', 900, 86400)`,
		fiction, comics, pods)
	t0 := now.Add(-20 * time.Minute)
	exec(`INSERT INTO scan_runs (library_id, trigger, state, health, created_at, started_at, completed_at) VALUES
	      ($1, 'schedule', 'completed', 'healthy', $3, $3, $3::timestamptz + interval '41 seconds'),
	      ($2, 'schedule', 'completed', 'unavailable', $4, $4, $4)`, fiction, comics, t0, now.Add(-5*time.Minute))
	exec(`INSERT INTO podcasts (library_id, dir_name, feed_url, title, refresh_interval_minutes, last_refreshed_at, next_refresh_at, last_error)
	      VALUES ($1, 'a-feed', 'https://example.test/a.xml', 'A feed', 60, $2, $3, 'feed answered 404 Not Found')`, pods, now.Add(-time.Hour), now.Add(time.Hour))

	s := schedule.New(pool, nil)
	s.Add(schedule.Job{Key: schedule.KeyScan, Name: "Library scans", Group: schedule.GroupLibrary, Kind: "scan_due"})
	s.Add(schedule.Job{Key: schedule.KeyVerify, Name: "Full checks", Group: schedule.GroupLibrary})
	s.Add(schedule.Job{Key: schedule.KeyPodcasts, Name: "Podcast feeds", Group: schedule.GroupOnline, Kind: "podcast_refresh"})
	items, err := s.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	scan := find(t, items, schedule.KeyScan)
	if len(scan.Targets) != 2 || scan.Targets[0].Name != "Comics" || scan.Targets[1].Name != "Fiction" {
		t.Fatalf("scan targets (book libraries by name): %+v", scan.Targets)
	}
	c, f := scan.Targets[0], scan.Targets[1]
	if c.OK == nil || *c.OK || c.Error == nil || f.OK == nil || !*f.OK {
		t.Fatalf("an unreadable folder must fail and a healthy scan pass: %+v %+v", c, f)
	}
	if want := t0.Add(time.Hour).Format(time.RFC3339); f.NextRunAt == nil || *f.NextRunAt != want {
		t.Fatalf("fiction next scan %v, want %v", f.NextRunAt, want)
	}
	if scan.ConsecutiveFailures != 1 || scan.LastRun == nil || scan.LastRun.OK || len(scan.History) != 2 || scan.History[1].DurationMs != 41000 {
		t.Fatalf("scan row: %+v history %+v", scan, scan.History)
	}
	if want := now.Add(10 * time.Minute).Format(time.RFC3339); scan.NextRunAt == nil || *scan.NextRunAt != want {
		t.Fatalf("scan row next %v, want the soonest library (%v)", scan.NextRunAt, want)
	}
	verify := find(t, items, schedule.KeyVerify)
	if len(verify.Targets) != 2 || verify.LastRun != nil || verify.Targets[1].NextRunAt == nil ||
		*verify.Targets[1].NextRunAt != t0.Add(24*time.Hour).Format(time.RFC3339) {
		t.Fatalf("full check row: %+v", verify)
	}
	feeds := find(t, items, schedule.KeyPodcasts)
	if len(feeds.Targets) != 1 || feeds.Targets[0].OK == nil || *feeds.Targets[0].OK || feeds.NextRunAt == nil {
		t.Fatalf("feeds row: %+v", feeds)
	}
}

// Loop records its runs and Run now starts one at once.
func TestLoopRunNow(t *testing.T) {
	pool := testutil.MigratedDatabase(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := schedule.New(pool, nil)
	ran := make(chan struct{}, 4)
	go s.Loop(ctx, schedule.Job{Key: "agent_cleanup", Name: "Agent activity cleanup", Group: schedule.GroupHousekeeping, Every: 24 * time.Hour}, true,
		func(context.Context) error { ran <- struct{}{}; return nil })
	<-ran // run on start
	deadline := time.Now().Add(5 * time.Second)
	for {
		if err := s.Run(ctx, "agent_cleanup"); err == nil {
			break
		} else if time.Now().After(deadline) {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	select {
	case <-ran:
	case <-time.After(5 * time.Second):
		t.Fatal("Run now did not run the job")
	}
	if err := s.Run(ctx, "nope"); err == nil {
		t.Fatal("an unknown job must not run")
	}
	time.Sleep(200 * time.Millisecond)
	items, err := s.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if j := find(t, items, "agent_cleanup"); len(j.History) != 2 || j.NextRunAt == nil || !j.CanRunNow {
		t.Fatalf("loop row: %+v", j)
	}
}
