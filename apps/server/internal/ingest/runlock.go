package ingest

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Whoever executes a scan run holds a database lock named after it (ADR-0121). PostgreSQL drops the lock when the
// holder's connection ends, so a run that is marked running while nobody holds its lock was interrupted: the server
// crashed or was stopped. That is known at once, however long a healthy scan is allowed to take.

const runLockKey = `hashtextextended('litara.scan_run:' || $1::text, 0)`

// holdRun takes the run's lock on a connection of its own, so that a long scan does not tie up one of the pool's.
// held is false when another executor has the run.
func (s *Scanner) holdRun(ctx context.Context, runID uuid.UUID) (release func(), held bool, err error) {
	conn, err := pgx.ConnectConfig(ctx, s.Pool.Config().ConnConfig)
	if err != nil {
		return nil, false, err
	}
	release = func() { _ = conn.Close(context.WithoutCancel(ctx)) }
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(`+runLockKey+`)`, runID).Scan(&held); err != nil || !held {
		release()
		return nil, false, err
	}
	return release, true, nil
}

// maxInterruptions is how many scans in a row may be interrupted before the next one waits for the schedule, so that a
// file that brings the server down does not do so over and over.
const maxInterruptions = 3

// Interrupted is a run that FailInterrupted closed.
type Interrupted struct {
	RunID     uuid.UUID
	LibraryID uuid.UUID
	Trigger   string
	// Restart is false once the library's scans keep being interrupted.
	Restart bool
}

const interruptedFailure = "interrupted: the server stopped while this scan was running"

// FailInterrupted closes the runs that are marked running but that nothing is executing, which frees their libraries to
// be scanned again. What those runs had already added stays.
func FailInterrupted(ctx context.Context, pool *pgxpool.Pool) ([]Interrupted, error) {
	rows, err := pool.Query(ctx, `SELECT id, library_id, trigger FROM scan_runs WHERE state = 'running'`)
	if err != nil {
		return nil, err
	}
	running, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (r Interrupted, err error) {
		return r, row.Scan(&r.RunID, &r.LibraryID, &r.Trigger)
	})
	if err != nil {
		return nil, err
	}
	var out []Interrupted
	for _, r := range running {
		closed := false
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			var free bool
			if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(`+runLockKey+`)`, r.RunID).Scan(&free); err != nil || !free {
				return err
			}
			// A run that finished since it was listed is no longer running, and is left alone.
			tag, err := tx.Exec(ctx, `UPDATE scan_runs SET state = 'failed', failure = $2, completed_at = now()
				WHERE id = $1 AND state = 'running'`, r.RunID, interruptedFailure)
			if err != nil || tag.RowsAffected() == 0 {
				return err
			}
			closed = true
			var recent int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM (SELECT failure FROM scan_runs WHERE library_id = $1
				ORDER BY created_at DESC LIMIT $3) last WHERE failure = $2`, r.LibraryID, interruptedFailure, maxInterruptions).Scan(&recent); err != nil {
				return err
			}
			r.Restart = recent < maxInterruptions
			return nil
		})
		if err != nil {
			return out, err
		}
		if closed {
			out = append(out, r)
		}
	}
	return out, nil
}
