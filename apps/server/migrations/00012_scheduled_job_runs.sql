-- +goose Up
-- Run history of the jobs the server runs on its own (ADR-0165), for Upkeep > Schedule. One state row per job and its
-- latest runs; the recorder keeps the newest 48 runs of each job.
CREATE TABLE scheduled_jobs (
    job_key              text PRIMARY KEY,
    running_since        timestamptz,
    last_started_at      timestamptz,
    -- The start of the last run the schedule made (not Run now); the next run is one interval after it.
    last_scheduled_at    timestamptz,
    last_duration_ms     bigint,
    last_ok              boolean,
    last_error           text,
    last_success_at      timestamptz,
    failing_since        timestamptz,
    consecutive_failures integer NOT NULL DEFAULT 0
);

CREATE TABLE scheduled_job_runs (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    job_key     text NOT NULL,
    started_at  timestamptz NOT NULL,
    duration_ms bigint NOT NULL,
    ok          boolean NOT NULL,
    error       text
);
CREATE INDEX scheduled_job_runs_by_job ON scheduled_job_runs (job_key, started_at DESC);

-- +goose Down
DROP TABLE IF EXISTS scheduled_job_runs;
DROP TABLE IF EXISTS scheduled_jobs;
