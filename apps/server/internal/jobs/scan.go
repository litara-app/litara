package jobs

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
	"github.com/deranjer/ebooker/apps/server/internal/importer"
	"github.com/deranjer/ebooker/apps/server/internal/ingest"
)

// Queue names for T004 work.
const QueueScan = "scan"

// ScanArgs wakes the scanner for one persisted scan run. Business state lives
// in scan_runs, never in the queue (user decision 2026-11-13, ADR-0024).
type ScanArgs struct {
	RunID string `json:"run_id"`
}

func (ScanArgs) Kind() string { return "scan_library" }

// DueArgs asks the scheduler to start scans that are due.
type DueArgs struct{}

func (DueArgs) Kind() string { return "scan_due" }

// RecheckTrigger marks the one follow-up scan a run asks for when it found files that were still settling.
const RecheckTrigger = "event"

// recheckMargin is added to the stability time, so that the follow-up does not arrive a moment early.
const recheckMargin = 2 * time.Second

// RecheckArgs asks, once the stability time has passed, for the scan that can add the files an earlier one only noted.
type RecheckArgs struct {
	LibraryID string `json:"library_id"`
	// Watch marks the follow-up the folder watcher asks for. When it finds a scan already running it waits and tries
	// again a few times, because the running scan may have passed the changed folder before the change happened.
	Watch bool `json:"watch,omitempty"`
}

func (RecheckArgs) Kind() string { return "scan_recheck" }

// RecheckWorker starts a follow-up scan. If a scan of the library is already active it does nothing.
type RecheckWorker struct {
	river.WorkerDefaults[RecheckArgs]
	Pool *pgxpool.Pool
	Enq  Enqueuer
}

func (w *RecheckWorker) Work(ctx context.Context, job *river.Job[RecheckArgs]) error {
	id, err := uuid.Parse(job.Args.LibraryID)
	if err != nil {
		return river.JobCancel(err)
	}
	_, created, err := RequestScan(ctx, w.Pool, w.Enq, id, RecheckTrigger)
	if err == nil && !created && job.Args.Watch && job.Attempt < watchRecheckTries {
		return river.JobSnooze(watchRecheckWait)
	}
	return err
}

// A watcher follow-up that meets a running scan waits this long, at most this many times.
const (
	watchRecheckWait  = 30 * time.Second
	watchRecheckTries = 6
)

// WatchScan is what the folder watcher does after a change (ADR-0050 event hints): it asks for a scan now, which
// notes new files, and for the follow-up after the library's stability time, which adds the files that have stopped
// changing. Many changes in a short time share one follow-up.
func WatchScan(ctx context.Context, pool *pgxpool.Pool, enq Enqueuer, client *river.Client[pgx.Tx], library uuid.UUID) error {
	cfg, err := sqlcgen.New(pool).GetLibraryConfig(ctx, library)
	if err != nil {
		return err
	}
	if _, _, err := RequestScan(ctx, pool, enq, library, RecheckTrigger); err != nil {
		return err
	}
	stability := time.Duration(cfg.StabilitySecs) * time.Second
	_, err = client.Insert(ctx, RecheckArgs{LibraryID: library.String(), Watch: true}, &river.InsertOpts{
		Queue: QueueScan, ScheduledAt: time.Now().Add(stability + recheckMargin), MaxAttempts: 3,
		UniqueOpts: river.UniqueOpts{ByArgs: true, ByPeriod: stability},
	})
	return err
}

// Enqueuer is the narrow surface T004 code uses to reach the job system. The
// only implementation today is River; swapping it must not touch callers.
type Enqueuer interface {
	// EnqueueScan inserts the wake-up for runID inside tx, so the run row and
	// its job commit or roll back together.
	EnqueueScan(ctx context.Context, tx pgx.Tx, runID uuid.UUID) error
	// EnqueueImport does the same for an approved import plan.
	EnqueueImport(ctx context.Context, tx pgx.Tx, planID uuid.UUID) error
	// EnqueuePaperImport does the same for an applied CSV import of paper books.
	EnqueuePaperImport(ctx context.Context, tx pgx.Tx, importID uuid.UUID) error
}

// RiverEnqueuer is the River-backed Enqueuer.
type RiverEnqueuer struct {
	Client      *river.Client[pgx.Tx]
	MaxAttempts int
}

func (r RiverEnqueuer) EnqueueScan(ctx context.Context, tx pgx.Tx, runID uuid.UUID) error {
	_, err := r.Client.InsertTx(ctx, tx, ScanArgs{RunID: runID.String()}, &river.InsertOpts{Queue: QueueScan, MaxAttempts: r.MaxAttempts})
	return err
}

// RequestScan creates a scan run (if none is active for the library) and
// enqueues it atomically. created is false when a run is already active.
func RequestScan(ctx context.Context, pool *pgxpool.Pool, enq Enqueuer, library uuid.UUID, trigger string) (run sqlcgen.ScanRun, created bool, err error) {
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		r, cerr := q.CreateScanRun(ctx, sqlcgen.CreateScanRunParams{LibraryID: library, Trigger: trigger})
		if errors.Is(cerr, pgx.ErrNoRows) {
			return nil // one active scan per library already exists
		}
		if cerr != nil {
			return cerr
		}
		run, created = r, true
		return enq.EnqueueScan(ctx, tx, r.ID)
	})
	return run, created, err
}

// ScanWorker executes one scan run.
type ScanWorker struct {
	river.WorkerDefaults[ScanArgs]
	Scanner *ingest.Scanner
	Logger  *slog.Logger
	// AfterScan runs after a scan that finished, with its library. Nil does nothing.
	AfterScan func(ctx context.Context, library uuid.UUID)
}

// scanTimeout is far longer than the limit for other jobs, because a scan takes as long as the library is large and
// hashes every new file. It is not unlimited so that River can still clear away the job of a server that crashed; the
// scan run itself is recovered much sooner by FailInterrupted.
const scanTimeout = 24 * time.Hour

// Timeout replaces the short default job limit.
func (w *ScanWorker) Timeout(*river.Job[ScanArgs]) time.Duration { return scanTimeout }

// recheck schedules the follow-up for a run that left files settling. Without it they would wait for the next scheduled
// scan. A follow-up never asks for another, so a file that keeps changing cannot cause a scan every half minute.
func (w *ScanWorker) recheck(ctx context.Context, runID uuid.UUID, out ingest.Outcome) {
	if out.Settling == 0 || out.Trigger == RecheckTrigger {
		return
	}
	run, err := sqlcgen.New(w.Scanner.Pool).GetScanRun(ctx, runID)
	if err == nil {
		_, err = river.ClientFromContext[pgx.Tx](ctx).Insert(ctx, RecheckArgs{LibraryID: run.LibraryID.String()},
			&river.InsertOpts{Queue: QueueScan, ScheduledAt: time.Now().Add(out.Stability + recheckMargin), MaxAttempts: 3})
	}
	if err != nil {
		w.Logger.Warn("follow-up scan not scheduled; the next scheduled scan will pick the files up", "run_id", runID, "error", err)
	}
}

func (w *ScanWorker) Work(ctx context.Context, job *river.Job[ScanArgs]) error {
	id, err := uuid.Parse(job.Args.RunID)
	if err != nil {
		return river.JobCancel(err)
	}
	out, err := w.Scanner.Run(ctx, id)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err() // resumed by the next process; the run stays active
		}
		// Scanner.Run recorded the failure on the run row; the next schedule starts a fresh run.
		w.Logger.Warn("scan failed", "run_id", job.Args.RunID, "error", err)
		return nil
	}
	w.recheck(ctx, id, out)
	if w.AfterScan != nil {
		if run, err := sqlcgen.New(w.Scanner.Pool).GetScanRun(ctx, id); err == nil {
			w.AfterScan(ctx, run.LibraryID)
		}
	}
	w.Logger.Info("scan finished", "run_id", job.Args.RunID, "health", out.Health, "seen", out.FilesSeen,
		"added", out.Added, "moved", out.Moved, "replaced", out.Replaced, "pending", out.Pending, "absent", out.Absent)
	return nil
}

// SchedulerWorker starts scans and verification passes that are due.
type SchedulerWorker struct {
	river.WorkerDefaults[DueArgs]
	Pool   *pgxpool.Pool
	Enq    Enqueuer
	Logger *slog.Logger
	Now    func() time.Time
}

func (w *SchedulerWorker) Work(ctx context.Context, _ *river.Job[DueArgs]) error {
	now := time.Now().UTC()
	if w.Now != nil {
		now = w.Now().UTC()
	}
	interrupted, err := ingest.FailInterrupted(ctx, w.Pool)
	if err != nil {
		return err
	}
	for _, r := range interrupted {
		w.Logger.Warn("scan was interrupted", "run_id", r.RunID, "library_id", r.LibraryID, "starting_again", r.Restart)
		if r.Restart {
			if _, _, err := RequestScan(ctx, w.Pool, w.Enq, r.LibraryID, r.Trigger); err != nil {
				return err
			}
		}
	}
	q := sqlcgen.New(w.Pool)
	due, err := q.ListDueLibraries(ctx, now)
	if err != nil {
		return err
	}
	for _, lib := range due {
		if _, _, err := RequestScan(ctx, w.Pool, w.Enq, lib, "schedule"); err != nil {
			return err
		}
	}
	verify, err := q.ListDueVerification(ctx, now)
	if err != nil {
		return err
	}
	for _, lib := range verify {
		if _, _, err := RequestScan(ctx, w.Pool, w.Enq, lib, "verify"); err != nil {
			return err
		}
	}
	return nil
}

// ScanPeriodic is the once-a-minute scheduler tick.
func ScanPeriodic() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(time.Minute),
		ScanDueJob,
		&river.PeriodicJobOpts{RunOnStart: true})
}

// QueueImport is the queue for approved import copies.
const QueueImport = "import"

// ImportArgs wakes the importer for one approved plan.
type ImportArgs struct {
	PlanID string `json:"plan_id"`
}

func (ImportArgs) Kind() string { return "import_execute" }

func (r RiverEnqueuer) EnqueueImport(ctx context.Context, tx pgx.Tx, planID uuid.UUID) error {
	_, err := r.Client.InsertTx(ctx, tx, ImportArgs{PlanID: planID.String()}, &river.InsertOpts{Queue: QueueImport, MaxAttempts: r.MaxAttempts})
	return err
}

// ImportWorker copies an approved plan; Execute is resumable, so a retry after a
// crash finishes the remaining items.
type ImportWorker struct {
	river.WorkerDefaults[ImportArgs]
	Importer *importer.Service
	Logger   *slog.Logger
}

func (w *ImportWorker) Work(ctx context.Context, job *river.Job[ImportArgs]) error {
	id, err := uuid.Parse(job.Args.PlanID)
	if err != nil {
		return river.JobCancel(err)
	}
	if err := w.Importer.Execute(ctx, id); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		w.Logger.Warn("import failed", "plan_id", job.Args.PlanID, "error", err)
		return err
	}
	return nil
}

// ScanDueJob is the job ScanPeriodic inserts; Run now (ADR-0165) inserts the same.
func ScanDueJob() (river.JobArgs, *river.InsertOpts) {
	return DueArgs{}, &river.InsertOpts{Queue: QueueScan, MaxAttempts: 1}
}
