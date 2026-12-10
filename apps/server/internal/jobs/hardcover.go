package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/riverqueue/river"
)

// Scheduled push of each person's reading to their own Hardcover account (ADR-0170).

const QueueHardcover = "hardcover"

// HardcoverPusher sends every connected person's changes.
type HardcoverPusher interface {
	RunHardcoverPush(ctx context.Context) (int, error)
}

type HardcoverPushArgs struct{}

func (HardcoverPushArgs) Kind() string { return "hardcover_push" }

type HardcoverPushWorker struct {
	river.WorkerDefaults[HardcoverPushArgs]
	Pusher HardcoverPusher
	Logger *slog.Logger
}

// Timeout allows a paced batch for several people.
func (w *HardcoverPushWorker) Timeout(*river.Job[HardcoverPushArgs]) time.Duration {
	return 30 * time.Minute
}

func (w *HardcoverPushWorker) Work(ctx context.Context, _ *river.Job[HardcoverPushArgs]) error {
	n, err := w.Pusher.RunHardcoverPush(ctx)
	if err != nil {
		w.Logger.Warn("hardcover push failed", "sent", n, "error", err)
		return err
	}
	if n > 0 {
		w.Logger.Info("hardcover push", "sent", n)
	}
	return nil
}

// HardcoverPushPeriodic pushes every 15 minutes.
func HardcoverPushPeriodic(every time.Duration) *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(every), HardcoverPushJob, &river.PeriodicJobOpts{RunOnStart: true})
}

// HardcoverPushJob is the job HardcoverPushPeriodic inserts; Run now (ADR-0165) inserts the same.
func HardcoverPushJob() (river.JobArgs, *river.InsertOpts) {
	return HardcoverPushArgs{}, &river.InsertOpts{Queue: QueueHardcover, MaxAttempts: 1}
}
