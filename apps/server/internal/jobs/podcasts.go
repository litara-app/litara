package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
)

// Podcasts (ADR-0126). State lives in the podcast tables; jobs only wake the refresh and download workers.

const QueuePodcasts = "podcasts"

// PodcastRunner does the podcast work.
type PodcastRunner interface {
	RunRefresh(ctx context.Context, podcastID uuid.UUID) error
	RunDownload(ctx context.Context, episodeID uuid.UUID) error
	Tick(ctx context.Context) (int, error)
}

// activeOnly makes a second insert for the same podcast or episode a no-op while one is waiting or running, and allows
// a new one once it has finished.
var activeOnly = river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
	rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRetryable, rivertype.JobStateRunning, rivertype.JobStateScheduled}}

type PodcastRefreshArgs struct {
	PodcastID string `json:"podcast_id"`
}

func (PodcastRefreshArgs) Kind() string { return "podcast_refresh" }

type PodcastDownloadArgs struct {
	EpisodeID string `json:"episode_id"`
}

func (PodcastDownloadArgs) Kind() string { return "podcast_download" }

// PodcastEnqueuer wakes podcast workers inside the caller's transaction.
type PodcastEnqueuer struct {
	Client func() *river.Client[pgx.Tx]
}

func (e PodcastEnqueuer) EnqueuePodcastRefresh(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	_, err := e.Client().InsertTx(ctx, tx, PodcastRefreshArgs{PodcastID: id.String()},
		&river.InsertOpts{Queue: QueuePodcasts, MaxAttempts: 1, UniqueOpts: activeOnly})
	return err
}

func (e PodcastEnqueuer) EnqueuePodcastDownload(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	_, err := e.Client().InsertTx(ctx, tx, PodcastDownloadArgs{EpisodeID: id.String()},
		&river.InsertOpts{Queue: QueuePodcasts, MaxAttempts: 3, UniqueOpts: activeOnly})
	return err
}

type PodcastRefreshWorker struct {
	river.WorkerDefaults[PodcastRefreshArgs]
	Runner PodcastRunner
	Logger *slog.Logger
}

func (w *PodcastRefreshWorker) Timeout(*river.Job[PodcastRefreshArgs]) time.Duration {
	return 10 * time.Minute
}

func (w *PodcastRefreshWorker) Work(ctx context.Context, job *river.Job[PodcastRefreshArgs]) error {
	id, err := uuid.Parse(job.Args.PodcastID)
	if err != nil {
		return river.JobCancel(err)
	}
	if err := w.Runner.RunRefresh(ctx, id); err != nil {
		w.Logger.Warn("podcast refresh failed", "podcast_id", job.Args.PodcastID, "error", err)
		return err
	}
	return nil
}

type PodcastDownloadWorker struct {
	river.WorkerDefaults[PodcastDownloadArgs]
	Runner PodcastRunner
	Logger *slog.Logger
}

// Timeout allows a long episode on a slow connection.
func (w *PodcastDownloadWorker) Timeout(*river.Job[PodcastDownloadArgs]) time.Duration {
	return 3 * time.Hour
}

func (w *PodcastDownloadWorker) Work(ctx context.Context, job *river.Job[PodcastDownloadArgs]) error {
	id, err := uuid.Parse(job.Args.EpisodeID)
	if err != nil {
		return river.JobCancel(err)
	}
	if err := w.Runner.RunDownload(ctx, id); err != nil {
		w.Logger.Warn("podcast download failed", "episode_id", job.Args.EpisodeID, "error", err)
		return err
	}
	return nil
}

// PodcastTickArgs queues the refreshes that are due.
type PodcastTickArgs struct{}

func (PodcastTickArgs) Kind() string { return "podcast_tick" }

type PodcastTickWorker struct {
	river.WorkerDefaults[PodcastTickArgs]
	Runner PodcastRunner
}

func (w *PodcastTickWorker) Work(ctx context.Context, _ *river.Job[PodcastTickArgs]) error {
	_, err := w.Runner.Tick(ctx)
	return err
}

// PodcastTickPeriodic runs the tick every minute.
func PodcastTickPeriodic() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(time.Minute),
		PodcastTickJob,
		&river.PeriodicJobOpts{RunOnStart: true})
}

// PodcastTickJob is the job PodcastTickPeriodic inserts; Run now (ADR-0165) inserts the same.
func PodcastTickJob() (river.JobArgs, *river.InsertOpts) {
	return PodcastTickArgs{}, &river.InsertOpts{Queue: QueuePodcasts, MaxAttempts: 1}
}
