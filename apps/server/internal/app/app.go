// Package app composes configuration, database, workers and HTTP.
package app

import (
	"context"
	"fmt"
	"github.com/deranjer/ebooker/apps/server/internal/importer"
	"github.com/deranjer/ebooker/apps/server/internal/ingest"
	"github.com/google/uuid"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertype"

	"github.com/deranjer/ebooker/apps/server/internal/config"
	"github.com/deranjer/ebooker/apps/server/internal/hardcover"
	"github.com/deranjer/ebooker/apps/server/internal/inspect"
	"github.com/deranjer/ebooker/apps/server/internal/jobs"
	"github.com/deranjer/ebooker/apps/server/internal/schedule"
)

// NewInspector builds the ffprobe wrapper from configuration.
func NewInspector(cfg *config.Config) *inspect.Inspector {
	return inspect.New(inspect.Config{
		ProbePath: cfg.FFprobePath, Timeout: cfg.InspectTimeout,
		MaxOutputBytes: cfg.MaxProbeOutput, MediaRoots: cfg.MediaRoots(),
	})
}

// WorkerOptions are the knobs the server and tests share.
type WorkerOptions struct {
	Workers          int
	MaxAttempts      int
	JobTimeout       time.Duration
	RescueStuckAfter time.Duration
	RetryBase        time.Duration
	// FetchPollInterval overrides River's job poll interval (tests use a short one).
	FetchPollInterval time.Duration
	// Scanner enables T004 library scanning (scan queue, scheduler tick). Nil leaves it off.
	Scanner     *ingest.Scanner
	Importer    *importer.Service
	ScanWorkers int
	// Extractor enables durable comic page extraction. Nil leaves it off.
	Extractor jobs.Extractor
	// SeriesChecks enables scheduled checks of matched series (ADR-0150). Nil leaves them off.
	SeriesChecks jobs.SeriesChecker
	// HardcoverPush enables the scheduled push to people's own Hardcover accounts (ADR-0170). Nil leaves it off.
	HardcoverPush jobs.HardcoverPusher
	// KOReaderDigests enables the bounded KOReader digest indexing sweep. Nil leaves it off.
	KOReaderDigests jobs.DigestIndexer
	// Delivery enables the email submission queue. Nil leaves it off.
	Delivery jobs.DeliveryProcessor
	// PaperImports enables applying CSV imports of paper books and expiring unapplied ones. Nil leaves it off.
	PaperImports jobs.PaperImporter
	// MetadataScans enables full metadata scans (ADR-0133). Nil leaves them off.
	MetadataScans jobs.MetadataScanRunner
	// Podcasts enables podcast feed refreshes and episode downloads (ADR-0126). Nil leaves it off.
	Podcasts jobs.PodcastRunner
	// AfterScan runs after each completed library scan (book drop matches, ADR-0161). Nil does nothing.
	AfterScan func(ctx context.Context, library uuid.UUID)
	// Schedule records the scheduled jobs' runs for Upkeep > Schedule (ADR-0165). Nil records nothing.
	Schedule *schedule.Service
}

func WorkerOptionsFrom(cfg *config.Config) WorkerOptions {
	return WorkerOptions{
		Workers: cfg.InspectWorkers, MaxAttempts: cfg.InspectMaxAttempts,
		// Leave headroom over the per-process deadline so ffprobe's own
		// timeout classification wins over River's generic job timeout.
		JobTimeout:       cfg.InspectTimeout + 30*time.Second,
		RescueStuckAfter: cfg.RescueStuckAfter,
	}
}

// NewWorkerClient builds a River client that processes inspection jobs.
func NewWorkerClient(pool *pgxpool.Pool, insp jobs.Inspector, opts WorkerOptions, log *slog.Logger) (*river.Client[pgx.Tx], error) {
	workers := river.NewWorkers()
	river.AddWorker(workers, &jobs.InspectWorker{Pool: pool, Inspector: insp, Logger: log, RetryBase: opts.RetryBase})
	queues := map[string]river.QueueConfig{jobs.QueueInspect: {MaxWorkers: opts.Workers}}
	var periodic []*river.PeriodicJob
	var client *river.Client[pgx.Tx]
	if opts.Scanner != nil {
		n := opts.ScanWorkers
		if n < 1 {
			n = 2
		}
		queues[jobs.QueueScan] = river.QueueConfig{MaxWorkers: n}
		queues[jobs.QueueImport] = river.QueueConfig{MaxWorkers: 1}
		if opts.Extractor != nil {
			queues[jobs.QueueExtract] = river.QueueConfig{MaxWorkers: 2}
			river.AddWorker(workers, &jobs.ExtractWorker{Extractor: opts.Extractor, Logger: log})
		}
		pe := &lateEnqueuer{}
		river.AddWorker(workers, &jobs.ScanWorker{Scanner: opts.Scanner, Logger: log, AfterScan: opts.AfterScan})
		river.AddWorker(workers, &jobs.SchedulerWorker{Pool: pool, Enq: pe, Logger: log})
		river.AddWorker(workers, &jobs.RecheckWorker{Pool: pool, Enq: pe})
		if opts.Importer != nil {
			river.AddWorker(workers, &jobs.ImportWorker{Importer: opts.Importer, Logger: log})
		}
		periodic = append(periodic, jobs.ScanPeriodic())
		defer func() { pe.client = client }()
	}
	if opts.PaperImports != nil {
		queues[jobs.QueueImport] = river.QueueConfig{MaxWorkers: 1}
		river.AddWorker(workers, &jobs.PaperImportWorker{Importer: opts.PaperImports, Logger: log})
		river.AddWorker(workers, &jobs.PaperExpiryWorker{Importer: opts.PaperImports})
		periodic = append(periodic, jobs.PaperExpiryPeriodic())
	}
	if opts.MetadataScans != nil {
		queues[jobs.QueueMetadata] = river.QueueConfig{MaxWorkers: 1}
		river.AddWorker(workers, &jobs.MetadataScanWorker{Runner: opts.MetadataScans})
	}
	if opts.Podcasts != nil {
		queues[jobs.QueuePodcasts] = river.QueueConfig{MaxWorkers: 3}
		river.AddWorker(workers, &jobs.PodcastRefreshWorker{Runner: opts.Podcasts, Logger: log})
		river.AddWorker(workers, &jobs.PodcastDownloadWorker{Runner: opts.Podcasts, Logger: log})
		river.AddWorker(workers, &jobs.PodcastTickWorker{Runner: opts.Podcasts})
		periodic = append(periodic, jobs.PodcastTickPeriodic())
	}
	if opts.SeriesChecks != nil {
		queues[jobs.QueueSeries] = river.QueueConfig{MaxWorkers: 1}
		river.AddWorker(workers, &jobs.SeriesCheckWorker{Checker: opts.SeriesChecks, Logger: log})
		periodic = append(periodic, jobs.SeriesCheckPeriodic())
	}
	if opts.HardcoverPush != nil {
		queues[jobs.QueueHardcover] = river.QueueConfig{MaxWorkers: 1}
		river.AddWorker(workers, &jobs.HardcoverPushWorker{Pusher: opts.HardcoverPush, Logger: log})
		periodic = append(periodic, jobs.HardcoverPushPeriodic(hardcover.PushEvery))
	}
	if opts.KOReaderDigests != nil {
		queues[jobs.QueueKOReader] = river.QueueConfig{MaxWorkers: 1}
		river.AddWorker(workers, &jobs.KODigestWorker{Indexer: opts.KOReaderDigests, Logger: log})
		periodic = append(periodic, jobs.KODigestPeriodic())
	}
	if opts.Delivery != nil {
		queues[jobs.QueueDelivery] = river.QueueConfig{MaxWorkers: 2}
		river.AddWorker(workers, &jobs.DeliveryWorker{Processor: opts.Delivery, Logger: log})
		if rec, ok := opts.Delivery.(jobs.DeliveryRecoverer); ok {
			river.AddWorker(workers, &jobs.DeliveryRecoverWorker{Recoverer: rec, Logger: log})
			periodic = append(periodic, jobs.DeliveryRecoverPeriodic())
		}
	}
	var middleware []rivertype.Middleware
	if opts.Schedule != nil {
		middleware = append(middleware, opts.Schedule.Middleware())
	}
	cfg := &river.Config{
		Middleware:                  middleware,
		Logger:                      log,
		Workers:                     workers,
		Queues:                      queues,
		PeriodicJobs:                periodic,
		MaxAttempts:                 opts.MaxAttempts,
		JobTimeout:                  opts.JobTimeout,
		RescueStuckJobsAfter:        opts.RescueStuckAfter,
		FetchPollInterval:           opts.FetchPollInterval,
		JobCleanerTimeout:           30 * time.Second,
		CompletedJobRetentionPeriod: 24 * time.Hour,
	}
	var err error
	client, err = river.NewClient(riverpgxv5.New(pool), cfg)
	if err == nil && opts.Schedule != nil {
		registerSchedule(opts.Schedule, opts, func() *river.Client[pgx.Tx] { return client })
	}
	return client, err
}

// registerSchedule lists the queue's periodic jobs on Upkeep > Schedule (ADR-0165), with the same conditions that
// turn them on above. Run now inserts the job the schedule would.
func registerSchedule(s *schedule.Service, opts WorkerOptions, client func() *river.Client[pgx.Tx]) {
	runNow := func(mk func() (river.JobArgs, *river.InsertOpts)) func(context.Context) error {
		args, o := mk()
		return schedule.RiverRunNow(client, args, *o)
	}
	if opts.Scanner != nil {
		s.Add(schedule.Job{Key: schedule.KeyScan, Name: "Library scans", Group: schedule.GroupLibrary, Kind: "scan_due",
			Description: "Reads new and changed files in each library on its own schedule."})
		s.Add(schedule.Job{Key: schedule.KeyVerify, Name: "Full checks", Group: schedule.GroupLibrary,
			Description: "Re-reads every file in a library to catch changes a quick scan cannot see."})
	}
	if opts.KOReaderDigests != nil {
		s.Add(schedule.Job{Key: "koreader_matching", Name: "KOReader matching", Group: schedule.GroupLibrary, Every: time.Minute,
			Kind: "koreader_digest_sweep", RunNow: runNow(jobs.KODigestJob),
			Description: "Fingerprints new book files so KOReader progress finds its book."})
	}
	if opts.SeriesChecks != nil {
		s.Add(schedule.Job{Key: "series_checks", Name: "Series checks", Group: schedule.GroupOnline, Every: time.Hour,
			Kind: "series_check", RunNow: runNow(jobs.SeriesCheckJob),
			Description: "Looks up new and upcoming books in matched series, a few each hour."})
	}
	if opts.HardcoverPush != nil {
		s.Add(schedule.Job{Key: "hardcover_push", Name: "Hardcover sync", Group: schedule.GroupOnline, Every: hardcover.PushEvery,
			Kind: "hardcover_push", RunNow: runNow(jobs.HardcoverPushJob),
			Description: "Sends each connected person's reading changes to their own Hardcover account."})
	}
	if opts.Podcasts != nil {
		s.Add(schedule.Job{Key: schedule.KeyPodcasts, Name: "Podcast feeds", Group: schedule.GroupOnline, Kind: "podcast_refresh",
			Description: "Checks each subscribed feed for new episodes."})
	}
	if _, ok := opts.Delivery.(jobs.DeliveryRecoverer); ok {
		s.Add(schedule.Job{Key: "email_recovery", Name: "Email recovery", Group: schedule.GroupMail, Every: time.Minute,
			Kind: "email_delivery_recover", RunNow: runNow(jobs.DeliveryRecoverJob),
			Description: "Resumes or settles send-to-device emails that a restart interrupted."})
	}
	if opts.PaperImports != nil {
		s.Add(schedule.Job{Key: "paper_import_expiry", Name: "Paper import expiry", Group: schedule.GroupHousekeeping, Every: time.Hour,
			Kind: "paper_import_expiry", RunNow: runNow(jobs.PaperExpiryJob),
			Description: "Deletes CSV imports of paper books left unapplied past their time."})
	}
}

// lateEnqueuer resolves the River client after construction (the scheduler worker
// is registered before the client exists).
type lateEnqueuer struct{ client *river.Client[pgx.Tx] }

func (l *lateEnqueuer) EnqueueScan(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	return jobs.RiverEnqueuer{Client: l.client}.EnqueueScan(ctx, tx, id)
}

func (l *lateEnqueuer) EnqueueExtract(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	return jobs.RiverEnqueuer{Client: l.client}.EnqueueExtract(ctx, tx, id)
}

func (l *lateEnqueuer) EnqueueImport(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	return jobs.RiverEnqueuer{Client: l.client}.EnqueueImport(ctx, tx, id)
}

func (l *lateEnqueuer) EnqueuePaperImport(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	return jobs.RiverEnqueuer{Client: l.client}.EnqueuePaperImport(ctx, tx, id)
}

// NewInsertClient builds an insert-only client (no workers) for submitters
// such as the diagnostic command.
func NewInsertClient(pool *pgxpool.Pool) (*river.Client[pgx.Tx], error) {
	c, err := river.NewClient(riverpgxv5.New(pool), &river.Config{})
	if err != nil {
		return nil, fmt.Errorf("create insert client: %w", err)
	}
	return c, nil
}
