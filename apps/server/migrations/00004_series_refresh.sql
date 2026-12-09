-- +goose Up
-- Series refresh (ADR-0150): when a matched series was last checked with its provider and when it is due again, and
-- the address each member's cover came from, so a refresh downloads only new or changed covers.
ALTER TABLE series_matches
    ADD COLUMN checked_at    timestamptz NOT NULL DEFAULT now(),
    ADD COLUMN next_check_at timestamptz NOT NULL DEFAULT now(),
    ADD COLUMN check_failures integer NOT NULL DEFAULT 0 CHECK (check_failures >= 0),
    ADD COLUMN completed     boolean NOT NULL DEFAULT false;
UPDATE series_matches SET checked_at = matched_at;
CREATE INDEX series_matches_next_check ON series_matches (next_check_at);
ALTER TABLE series_members ADD COLUMN cover_url text NOT NULL DEFAULT '';

-- Background provider calls made on a day, so scheduled refreshes stay inside the daily budget.
CREATE TABLE series_refresh_budget (
    day   date PRIMARY KEY,
    calls integer NOT NULL DEFAULT 0 CHECK (calls >= 0)
);

-- +goose Down
DROP TABLE series_refresh_budget;
ALTER TABLE series_members DROP COLUMN cover_url;
DROP INDEX series_matches_next_check;
ALTER TABLE series_matches DROP COLUMN completed, DROP COLUMN check_failures, DROP COLUMN next_check_at, DROP COLUMN checked_at;
