package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/riverqueue/river"
)

// Scheduled series checks (ADR-0150). The due list and the daily budget live in the series tables; the job only wakes
// the checker.

const QueueSeries = "series"

// SeriesChecker checks the matched series whose turn has come and looks up unmatched ones.
type SeriesChecker interface {
	RunSeriesTick(ctx context.Context) (int, error)
}

type SeriesCheckArgs struct{}

func (SeriesCheckArgs) Kind() string { return "series_check" }

type SeriesCheckWorker struct {
	river.WorkerDefaults[SeriesCheckArgs]
	Checker SeriesChecker
	Logger  *slog.Logger
}

// Timeout allows a batch of checks spaced apart, each with its covers.
func (w *SeriesCheckWorker) Timeout(*river.Job[SeriesCheckArgs]) time.Duration {
	return 20 * time.Minute
}

func (w *SeriesCheckWorker) Work(ctx context.Context, _ *river.Job[SeriesCheckArgs]) error {
	n, err := w.Checker.RunSeriesTick(ctx)
	if err != nil {
		w.Logger.Warn("series check failed", "checked", n, "error", err)
		return err
	}
	if n > 0 {
		w.Logger.Info("series checked", "count", n)
	}
	return nil
}

// SeriesCheckPeriodic runs a batch every hour, so a day's checks are spread out.
func SeriesCheckPeriodic() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(time.Hour),
		SeriesCheckJob,
		&river.PeriodicJobOpts{RunOnStart: true})
}

// SeriesCheckJob is the job SeriesCheckPeriodic inserts; Run now (ADR-0165) inserts the same.
func SeriesCheckJob() (river.JobArgs, *river.InsertOpts) {
	return SeriesCheckArgs{}, &river.InsertOpts{Queue: QueueSeries, MaxAttempts: 1}
}
