-- name: StartScheduledJob :exec
INSERT INTO scheduled_jobs (job_key, running_since) VALUES ($1, $2)
ON CONFLICT (job_key) DO UPDATE SET running_since = EXCLUDED.running_since;

-- name: FinishScheduledJob :exec
-- A failure keeps failing_since from the first failure in a row; a success clears it.
INSERT INTO scheduled_jobs (job_key, running_since, last_started_at, last_scheduled_at, last_duration_ms, last_ok, last_error,
                            last_success_at, failing_since, consecutive_failures)
VALUES (sqlc.arg(job_key), NULL, sqlc.arg(started_at)::timestamptz, CASE WHEN NOT sqlc.arg(manual)::boolean THEN sqlc.arg(started_at)::timestamptz END,
        sqlc.arg(duration_ms)::bigint, sqlc.arg(ok)::boolean, sqlc.narg(error),
        CASE WHEN sqlc.arg(ok)::boolean THEN sqlc.arg(started_at)::timestamptz END,
        CASE WHEN NOT sqlc.arg(ok)::boolean THEN sqlc.arg(started_at)::timestamptz END,
        CASE WHEN sqlc.arg(ok)::boolean THEN 0 ELSE 1 END)
ON CONFLICT (job_key) DO UPDATE SET
    running_since = NULL,
    last_started_at = EXCLUDED.last_started_at,
    last_scheduled_at = COALESCE(EXCLUDED.last_scheduled_at, scheduled_jobs.last_scheduled_at),
    last_duration_ms = EXCLUDED.last_duration_ms,
    last_ok = EXCLUDED.last_ok,
    last_error = EXCLUDED.last_error,
    last_success_at = COALESCE(EXCLUDED.last_success_at, scheduled_jobs.last_success_at),
    failing_since = CASE WHEN EXCLUDED.last_ok THEN NULL ELSE COALESCE(scheduled_jobs.failing_since, EXCLUDED.failing_since) END,
    consecutive_failures = CASE WHEN EXCLUDED.last_ok THEN 0 ELSE scheduled_jobs.consecutive_failures + 1 END;

-- name: AddScheduledJobRun :exec
INSERT INTO scheduled_job_runs (job_key, started_at, duration_ms, ok, error) VALUES ($1, $2, $3, $4, $5);

-- name: TrimScheduledJobRuns :exec
DELETE FROM scheduled_job_runs r WHERE r.job_key = sqlc.arg(job_key) AND r.id NOT IN (
    SELECT k.id FROM scheduled_job_runs k WHERE k.job_key = sqlc.arg(job_key) ORDER BY k.started_at DESC LIMIT sqlc.arg(keep)::int);

-- name: ClearScheduledJobsRunning :exec
-- At start nothing is running yet; a run cut off by a restart is no longer running.
UPDATE scheduled_jobs SET running_since = NULL WHERE running_since IS NOT NULL;

-- name: ListScheduledJobs :many
SELECT * FROM scheduled_jobs;

-- name: ListScheduledJobRuns :many
-- The newest runs of every job, newest first.
SELECT job_key, started_at, duration_ms, ok, error FROM (
    SELECT r.*, row_number() OVER (PARTITION BY r.job_key ORDER BY r.started_at DESC) AS n FROM scheduled_job_runs r
) x WHERE x.n <= sqlc.arg(per_job)::int ORDER BY job_key, started_at DESC;

-- name: ListRecentScanRuns :many
-- The newest scans across book libraries, for the scan rows' run marks.
SELECT r.trigger, r.state, r.health, r.failure, r.created_at, r.started_at, r.completed_at
FROM scan_runs r JOIN libraries l ON l.id = r.library_id AND l.content = 'books'
WHERE (r.trigger = 'verify') = sqlc.arg(verify)::boolean AND r.state IN ('completed', 'failed')
ORDER BY r.created_at DESC LIMIT sqlc.arg(max_rows)::int;

-- name: ListScheduleFeeds :many
-- Subscribed podcast feeds with their refresh interval, last refresh and error.
SELECT p.id, p.title, p.refresh_interval_minutes, p.last_refreshed_at, p.next_refresh_at, p.last_error
FROM podcasts p WHERE p.subscribed AND p.feed_url IS NOT NULL ORDER BY lower(p.title);
