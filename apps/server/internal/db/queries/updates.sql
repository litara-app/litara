-- The update check (ADR-0171).

-- name: GetUpdateCheck :one
SELECT enabled, checked_at, latest_version, latest_name, latest_url, latest_published_at, last_error
FROM update_check WHERE singleton;

-- name: SetUpdateCheckEnabled :exec
UPDATE update_check SET enabled = sqlc.arg(enabled), updated_at = now(), updated_by = sqlc.arg(updated_by) WHERE singleton;

-- name: RecordUpdateCheck :exec
-- A failed check keeps the last release it found and records the error.
UPDATE update_check SET checked_at = sqlc.arg(checked_at)::timestamptz,
    latest_version = CASE WHEN sqlc.narg(error)::text IS NULL THEN sqlc.narg(latest_version) ELSE latest_version END,
    latest_name = CASE WHEN sqlc.narg(error)::text IS NULL THEN sqlc.narg(latest_name) ELSE latest_name END,
    latest_url = CASE WHEN sqlc.narg(error)::text IS NULL THEN sqlc.narg(latest_url) ELSE latest_url END,
    latest_published_at = CASE WHEN sqlc.narg(error)::text IS NULL THEN sqlc.narg(latest_published_at)::timestamptz ELSE latest_published_at END,
    last_error = sqlc.narg(error)
WHERE singleton;
