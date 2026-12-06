package jobs

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
)

// QueueMetadata holds full metadata scans (ADR-0133). One worker: the sources limit how fast they may be asked.
const QueueMetadata = "metadata"

// MetadataScanRunner does the next part of a scan; more is false once it is over.
type MetadataScanRunner interface {
	Step(ctx context.Context, scanID uuid.UUID) (more bool, err error)
}

// MetadataScanArgs wakes the worker for one scan. Its progress lives in the scan's items, never in the queue.
type MetadataScanArgs struct {
	ScanID string `json:"scanId"`
}

func (MetadataScanArgs) Kind() string { return "metadata_scan" }

// MetadataScanWorker runs a scan a few books at a time, so a stopped server loses at most one job.
type MetadataScanWorker struct {
	river.WorkerDefaults[MetadataScanArgs]
	Runner MetadataScanRunner
}

// Timeout leaves room for a batch of slow sources.
func (w *MetadataScanWorker) Timeout(*river.Job[MetadataScanArgs]) time.Duration {
	return 10 * time.Minute
}

func (w *MetadataScanWorker) Work(ctx context.Context, job *river.Job[MetadataScanArgs]) error {
	id, err := uuid.Parse(job.Args.ScanID)
	if err != nil {
		return river.JobCancel(err)
	}
	more, err := w.Runner.Step(ctx, id)
	if err != nil {
		return err
	}
	if more {
		return river.JobSnooze(time.Second)
	}
	return nil
}

// RiverMetadataScheduler inserts scan jobs. Client is set after the worker client exists.
type RiverMetadataScheduler struct{ Client *river.Client[pgx.Tx] }

func (r *RiverMetadataScheduler) ScheduleMetadataScan(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	_, err := r.Client.InsertTx(ctx, tx, MetadataScanArgs{ScanID: id.String()}, &river.InsertOpts{Queue: QueueMetadata, MaxAttempts: 100})
	return err
}
