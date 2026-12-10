// Package schedule records the jobs the server runs on its own and reports them for Upkeep > Schedule (ADR-0165):
// when each last ran, how long it took, whether it worked, its last success and when it runs next.
//
// Queue jobs (River periodic jobs) are recorded by a worker middleware; jobs that run in a plain loop use Loop. Both
// write one state row per job and its newest runs (scheduled_jobs, scheduled_job_runs).
package schedule

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
)

// Groups, in the order the page shows them.
const (
	GroupLibrary      = "library"
	GroupOnline       = "online"
	GroupMail         = "mail"
	GroupHousekeeping = "housekeeping"
)

// KeepRuns is how many runs of each job are kept.
const KeepRuns = 48

// RunNowTag marks a queue job an administrator asked for, so it does not move the job's schedule.
const RunNowTag = "run_now"

// Job describes one scheduled job.
type Job struct {
	Key         string
	Name        string
	Description string
	Group       string
	// Every is the job's interval; zero means each library or feed has its own (see Targets).
	Every time.Duration
	// Kind is the River job kind whose runs are this job's; empty for a job run by Loop.
	Kind string
	// RunNow starts a run out of turn; nil means the page offers no Run now.
	RunNow func(ctx context.Context) error
	// NoRunNow keeps Loop from offering Run now.
	NoRunNow bool
}

// Service keeps the job list and records runs.
type Service struct {
	Pool *pgxpool.Pool
	Log  *slog.Logger
	// Now is the clock (tests set it).
	Now func() time.Time

	mu     sync.RWMutex
	jobs   []Job
	byKind map[string]string
}

func New(pool *pgxpool.Pool, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{Pool: pool, Log: log, byKind: map[string]string{}}
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// Add registers a job. A job added twice replaces the first.
func (s *Service) Add(j Job) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.jobs {
		if s.jobs[i].Key == j.Key {
			s.jobs[i] = j
			goto kind
		}
	}
	s.jobs = append(s.jobs, j)
kind:
	if j.Kind != "" {
		s.byKind[j.Kind] = j.Key
	}
}

// Jobs returns the registered jobs in the order they were added.
func (s *Service) Jobs() []Job {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]Job(nil), s.jobs...)
}

func (s *Service) job(key string) (Job, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, j := range s.jobs {
		if j.Key == key {
			return j, true
		}
	}
	return Job{}, false
}

// Reset clears running marks left by a run a restart cut off. Call once at start, before workers run.
func (s *Service) Reset(ctx context.Context) error {
	return sqlcgen.New(s.Pool).ClearScheduledJobsRunning(ctx)
}

// Middleware records the runs of registered queue jobs; other jobs pass straight through.
func (s *Service) Middleware() rivertype.WorkerMiddleware {
	return river.WorkerMiddlewareFunc(func(ctx context.Context, job *rivertype.JobRow, doInner func(context.Context) error) error {
		s.mu.RLock()
		key, ok := s.byKind[job.Kind]
		s.mu.RUnlock()
		if !ok {
			return doInner(ctx)
		}
		manual := false
		for _, t := range job.Tags {
			manual = manual || t == RunNowTag
		}
		return s.track(ctx, key, manual, doInner)
	})
}

// track runs fn and records the run. A run cut off by shutdown is not recorded as a failure.
func (s *Service) track(ctx context.Context, key string, manual bool, fn func(context.Context) error) error {
	started := s.now()
	q := sqlcgen.New(s.Pool)
	rec := context.WithoutCancel(ctx)
	if err := q.StartScheduledJob(rec, sqlcgen.StartScheduledJobParams{JobKey: key, RunningSince: &started}); err != nil {
		s.Log.Warn("schedule: run not recorded", "job", key, "error", err)
	}
	err := fn(ctx)
	if err != nil && errors.Is(err, context.Canceled) && ctx.Err() != nil {
		_ = q.StartScheduledJob(rec, sqlcgen.StartScheduledJobParams{JobKey: key}) // no longer running
		return err
	}
	s.finish(rec, key, started, manual, err)
	return err
}

func (s *Service) finish(ctx context.Context, key string, started time.Time, manual bool, runErr error) {
	ms := s.now().Sub(started).Milliseconds()
	ok := runErr == nil
	var msg *string
	if runErr != nil {
		m := runErr.Error()
		if errors.Is(runErr, context.DeadlineExceeded) {
			m = "timed out: " + m
		}
		if len(m) > 2000 {
			m = m[:2000] + "…"
		}
		msg = &m
	}
	q := sqlcgen.New(s.Pool)
	err := q.FinishScheduledJob(ctx, sqlcgen.FinishScheduledJobParams{JobKey: key, StartedAt: started, DurationMs: ms, Ok: ok, Error: msg, Manual: manual})
	if err == nil {
		err = q.AddScheduledJobRun(ctx, sqlcgen.AddScheduledJobRunParams{JobKey: key, StartedAt: started, DurationMs: ms, Ok: ok, Error: msg})
	}
	if err == nil {
		err = q.TrimScheduledJobRuns(ctx, sqlcgen.TrimScheduledJobRunsParams{JobKey: key, Keep: KeepRuns})
	}
	if err != nil {
		s.Log.Warn("schedule: run not recorded", "job", key, "error", err)
	}
}

// Loop runs fn every interval until ctx ends (first at once when runOnStart), recording each run, and offers Run now.
// It replaces a bare ticker goroutine; call it with go.
func (s *Service) Loop(ctx context.Context, j Job, runOnStart bool, fn func(context.Context) error) {
	kick := make(chan struct{}, 1)
	if !j.NoRunNow {
		j.RunNow = func(context.Context) error {
			select {
			case kick <- struct{}{}:
			default: // a run is already asked for
			}
			return nil
		}
	}
	s.Add(j)
	run := func(manual bool) {
		if err := s.track(ctx, j.Key, manual, fn); err != nil && ctx.Err() == nil {
			s.Log.Warn("scheduled job failed", "job", j.Key, "error", err)
		}
	}
	if runOnStart {
		run(false)
	}
	t := time.NewTicker(j.Every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			run(false)
		case <-kick:
			run(true)
		}
	}
}

var errNoRunNow = apperr.New(http.StatusConflict, "run_now_not_offered", "This job cannot be started by hand.")

// Run starts a job out of turn.
func (s *Service) Run(ctx context.Context, key string) error {
	j, ok := s.job(key)
	if !ok {
		return apperr.ErrNotFound
	}
	if j.RunNow == nil {
		return errNoRunNow
	}
	return j.RunNow(ctx)
}

// RiverRunNow returns a RunNow that inserts the job's queue job, tagged so it does not move the schedule.
func RiverRunNow(client func() *river.Client[pgx.Tx], args river.JobArgs, opts river.InsertOpts) func(context.Context) error {
	return func(ctx context.Context) error {
		o := opts
		o.Tags = append(append([]string(nil), o.Tags...), RunNowTag)
		_, err := client().Insert(ctx, args, &o)
		return err
	}
}
