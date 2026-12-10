package schedule

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// Jobs whose rows are filled from their own tables as well: book library scans and full checks (scan_runs, one
// schedule per library) and podcast feeds (podcasts, one interval per feed).
const (
	KeyScan     = "library_scans"
	KeyVerify   = "full_checks"
	KeyPodcasts = "podcast_feeds"
)

// HistoryLen is how many runs each row shows.
const HistoryLen = 24

func ts(t time.Time) *string {
	s := t.UTC().Format(time.RFC3339)
	return &s
}

func tsp(t *time.Time) *string {
	if t == nil {
		return nil
	}
	return ts(*t)
}

// List reports every registered job.
func (s *Service) List(ctx context.Context) ([]wire.ScheduledJob, error) {
	q := sqlcgen.New(s.Pool)
	states, err := q.ListScheduledJobs(ctx)
	if err != nil {
		return nil, err
	}
	byKey := map[string]sqlcgen.ScheduledJob{}
	for _, st := range states {
		byKey[st.JobKey] = st
	}
	runs, err := q.ListScheduledJobRuns(ctx, HistoryLen)
	if err != nil {
		return nil, err
	}
	hist := map[string][]wire.ScheduledJobRun{}
	for _, r := range runs {
		hist[r.JobKey] = append(hist[r.JobKey], wire.ScheduledJobRun{StartedAt: *ts(r.StartedAt), DurationMs: r.DurationMs, OK: r.Ok, Error: r.Error})
	}
	now := s.now()
	out := []wire.ScheduledJob{}
	for _, j := range s.Jobs() {
		w := wire.ScheduledJob{Key: j.Key, Name: j.Name, Description: j.Description, Group: j.Group, CanRunNow: j.RunNow != nil,
			History: hist[j.Key]}
		if j.Every > 0 {
			sec := int64(j.Every / time.Second)
			w.EverySeconds = &sec
		}
		if st, ok := byKey[j.Key]; ok {
			w.Running = st.RunningSince != nil
			if st.LastStartedAt != nil && st.LastOk != nil {
				w.LastRun = &wire.ScheduledJobRun{StartedAt: *ts(*st.LastStartedAt), OK: *st.LastOk, Error: st.LastError}
				if st.LastDurationMs != nil {
					w.LastRun.DurationMs = *st.LastDurationMs
				}
			}
			w.LastSuccessAt = tsp(st.LastSuccessAt)
			w.FailingSince = tsp(st.FailingSince)
			w.ConsecutiveFailures = int(st.ConsecutiveFailures)
			if j.Every > 0 && st.LastScheduledAt != nil {
				next := st.LastScheduledAt.Add(j.Every)
				if next.Before(now) {
					next = now
				}
				w.NextRunAt = ts(next)
			}
		}
		if w.History == nil {
			w.History = []wire.ScheduledJobRun{}
		}
		switch j.Key {
		case KeyScan, KeyVerify:
			if err := s.fillScans(ctx, &w, j.Key == KeyVerify, now); err != nil {
				return nil, err
			}
		case KeyPodcasts:
			if err := s.fillFeeds(ctx, &w, now); err != nil {
				return nil, err
			}
		}
		out = append(out, w)
	}
	return out, nil
}

type libraryRow struct {
	id                         uuid.UUID
	name                       string
	scanEvery, verifyEvery     int64
	lastAny, lastVerify, first *time.Time
	last                       *scanRun // newest scan (or full check) of the kind asked for
}

type scanRun struct {
	created            time.Time
	started, completed *time.Time
	state              string
	health, failure    *string
}

func (r *scanRun) running() bool { return r.state == "queued" || r.state == "running" }

// result says whether a finished scan worked, and why not.
func (r *scanRun) result() (bool, *string) {
	if r.state == "failed" {
		msg := "The scan failed."
		if r.failure != nil && *r.failure != "" {
			msg = *r.failure
		}
		return false, &msg
	}
	if r.health != nil && *r.health != "healthy" {
		msg := "The library folder could not be read, so nothing was changed."
		if *r.health == "identity_mismatch" {
			msg = "The library folder failed its identity check, so nothing was changed."
		}
		return false, &msg
	}
	return true, nil
}

func (r *scanRun) took() int64 {
	if r.started == nil || r.completed == nil {
		return 0
	}
	return r.completed.Sub(*r.started).Milliseconds()
}

// libraries reads each book library's intervals and its newest scan of one kind (scans, or full checks).
func (s *Service) libraries(ctx context.Context, verify bool) ([]libraryRow, error) {
	rows, err := s.Pool.Query(ctx, `
SELECT l.id, l.name, c.scan_interval_secs, c.verify_interval_secs,
       (SELECT max(r.created_at) FROM scan_runs r WHERE r.library_id = l.id),
       (SELECT max(r.created_at) FROM scan_runs r WHERE r.library_id = l.id AND r.trigger = 'verify'),
       (SELECT min(r.created_at) FROM scan_runs r WHERE r.library_id = l.id),
       s.created_at, s.started_at, s.completed_at, s.state, s.health, s.failure
FROM libraries l
JOIN library_config c ON c.library_id = l.id
LEFT JOIN LATERAL (SELECT * FROM scan_runs r WHERE r.library_id = l.id AND (r.trigger = 'verify') = $1
                   ORDER BY r.created_at DESC LIMIT 1) s ON true
WHERE l.content = 'books'
ORDER BY lower(l.name)`, verify)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []libraryRow
	for rows.Next() {
		var l libraryRow
		var scanEvery, verifyEvery int32
		var created *time.Time
		var state *string
		var r scanRun
		if err := rows.Scan(&l.id, &l.name, &scanEvery, &verifyEvery, &l.lastAny, &l.lastVerify, &l.first,
			&created, &r.started, &r.completed, &state, &r.health, &r.failure); err != nil {
			return nil, err
		}
		l.scanEvery, l.verifyEvery = int64(scanEvery), int64(verifyEvery)
		if created != nil && state != nil {
			r.created, r.state = *created, *state
			l.last = &r
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// fillScans fills the library scan or full check row from scan_runs: each library's last run and next turn, and the
// newest finished runs across libraries.
func (s *Service) fillScans(ctx context.Context, w *wire.ScheduledJob, verify bool, now time.Time) error {
	libs, err := s.libraries(ctx, verify)
	if err != nil {
		return err
	}
	kind := "library"
	w.TargetKind = &kind
	w.Targets = []wire.ScheduledJobTarget{}
	var next *time.Time
	for _, l := range libs {
		t := wire.ScheduledJobTarget{ID: l.id.String(), Name: l.name, EverySeconds: l.scanEvery}
		var due *time.Time
		if verify {
			t.EverySeconds = l.verifyEvery
			// A full check is due one interval after the last one, or after the first scan (ListDueVerification).
			from := l.lastVerify
			if from == nil {
				from = l.first
			}
			if from != nil {
				d := from.Add(time.Duration(l.verifyEvery) * time.Second)
				due = &d
			}
		} else {
			// A scan is due one interval after the last scan of any kind (ListDueLibraries); never scanned is due now.
			d := now
			if l.lastAny != nil {
				d = l.lastAny.Add(time.Duration(l.scanEvery) * time.Second)
			}
			due = &d
		}
		if r := l.last; r != nil {
			t.Running = r.running()
			w.Running = w.Running || t.Running
			if !t.Running {
				ok, msg := r.result()
				t.OK, t.Error = &ok, msg
				t.LastRunAt = tsp(r.started)
				if t.LastRunAt == nil {
					t.LastRunAt = ts(r.created)
				}
			}
		}
		if due != nil {
			if due.Before(now) {
				d := now
				due = &d
			}
			t.NextRunAt = ts(*due)
			if next == nil || due.Before(*next) {
				next = due
			}
		}
		w.Targets = append(w.Targets, t)
	}
	if next != nil {
		w.NextRunAt = ts(*next)
	}

	runs, err := sqlcgen.New(s.Pool).ListRecentScanRuns(ctx, sqlcgen.ListRecentScanRunsParams{Verify: verify, MaxRows: HistoryLen})
	if err != nil {
		return err
	}
	// The scan tick's own failures (the job that starts due scans) stay on the row; otherwise the row is the scans.
	tickFailing := w.ConsecutiveFailures > 0
	w.History = []wire.ScheduledJobRun{}
	var lastOK, firstFail *time.Time
	fails := 0
	for i, r := range runs {
		sr := scanRun{created: r.CreatedAt, started: r.StartedAt, completed: r.CompletedAt, state: r.State, health: r.Health, failure: r.Failure}
		ok, msg := sr.result()
		at := r.CreatedAt
		if r.StartedAt != nil {
			at = *r.StartedAt
		}
		run := wire.ScheduledJobRun{StartedAt: *ts(at), DurationMs: sr.took(), OK: ok, Error: msg}
		w.History = append(w.History, run)
		if i == 0 && !tickFailing {
			w.LastRun = &run
		}
		if ok && lastOK == nil {
			a := at
			lastOK = &a
		}
		if !ok && lastOK == nil {
			fails++
			a := at
			firstFail = &a
		}
	}
	if !tickFailing {
		w.ConsecutiveFailures, w.FailingSince = fails, tsp(firstFail)
	}
	if lastOK != nil {
		w.LastSuccessAt = ts(*lastOK)
	}
	return nil
}

// fillFeeds lists each subscribed podcast feed with its interval, last refresh and next turn.
func (s *Service) fillFeeds(ctx context.Context, w *wire.ScheduledJob, now time.Time) error {
	feeds, err := sqlcgen.New(s.Pool).ListScheduleFeeds(ctx)
	if err != nil {
		return err
	}
	kind := "feed"
	w.TargetKind = &kind
	w.Targets = []wire.ScheduledJobTarget{}
	var next *time.Time
	for _, f := range feeds {
		t := wire.ScheduledJobTarget{ID: f.ID.String(), Name: f.Title, EverySeconds: int64(f.RefreshIntervalMinutes) * 60,
			LastRunAt: tsp(f.LastRefreshedAt), Error: f.LastError}
		if f.LastRefreshedAt != nil || f.LastError != nil {
			ok := f.LastError == nil
			t.OK = &ok
		}
		if f.NextRefreshAt != nil {
			n := *f.NextRefreshAt
			if n.Before(now) {
				n = now
			}
			t.NextRunAt = ts(n)
			if next == nil || n.Before(*next) {
				next = &n
			}
		}
		w.Targets = append(w.Targets, t)
	}
	if next != nil {
		w.NextRunAt = ts(*next)
	}
	return nil
}
