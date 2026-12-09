-- +goose Up
-- Automatic series matching (ADR-0150). Each unmatched series is looked up in the background. A confident result is
-- stored as an ordinary match; otherwise the attempt waits here, with what was found, for an administrator to confirm.
CREATE TABLE series_match_attempts (
    name_key        text PRIMARY KEY,
    name            text NOT NULL,
    -- matched: stored as a match; confirm: needs a person; no_match: nothing found; unavailable: the provider failed;
    -- dismissed: an administrator said not to match it automatically.
    outcome         text NOT NULL CHECK (outcome IN ('matched', 'confirm', 'no_match', 'unavailable', 'dismissed')),
    reason          text NOT NULL DEFAULT '',
    -- What the provider offered: [{"provider","id","name","books"}], for the confirm list.
    candidates      jsonb NOT NULL DEFAULT '[]',
    attempted_at    timestamptz NOT NULL DEFAULT now(),
    next_attempt_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX series_match_attempts_confirm ON series_match_attempts (outcome) WHERE outcome = 'confirm';

-- +goose Down
DROP TABLE series_match_attempts;
