-- +goose Up
-- Pushing a person's reading to their own Hardcover account (ADR-0170). One row per person and title that the push
-- looked at: which Hardcover book it matched, how, and what was last sent for each kind, so only changes are sent.
CREATE TABLE hardcover_links (
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title_id     uuid NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    state        text NOT NULL CHECK (state IN ('matched', 'not_found')),
    matched_by   text CHECK (matched_by IN ('hardcover_id', 'isbn')),
    book_id      bigint CHECK (book_id > 0),
    edition_id   bigint CHECK (edition_id > 0),
    user_book_id bigint CHECK (user_book_id > 0),
    -- What Litara last sent, per kind ({"status": 2, "rating": 4.5, ...}); compared before each push.
    pushed       jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(pushed) = 'object'),
    pushed_at    timestamptz,
    -- The match is looked up again after this (titles gain ISBNs and Hardcover ids over time).
    checked_at   timestamptz NOT NULL DEFAULT now(),
    last_error   text CHECK (last_error IS NULL OR char_length(last_error) <= 300),
    PRIMARY KEY (user_id, title_id),
    CHECK ((state = 'matched') = (book_id IS NOT NULL AND matched_by IS NOT NULL))
);

-- The outcome of each person's last push, shown on Settings > Hardcover.
ALTER TABLE hardcover_accounts
    ADD COLUMN last_sync_at      timestamptz,
    ADD COLUMN last_sync_sent    integer NOT NULL DEFAULT 0 CHECK (last_sync_sent >= 0),
    ADD COLUMN last_sync_failed  integer NOT NULL DEFAULT 0 CHECK (last_sync_failed >= 0),
    ADD COLUMN last_sync_error   text CHECK (last_sync_error IS NULL OR char_length(last_sync_error) <= 300);

-- +goose Down
ALTER TABLE hardcover_accounts DROP COLUMN last_sync_error, DROP COLUMN last_sync_failed, DROP COLUMN last_sync_sent,
    DROP COLUMN last_sync_at;
DROP TABLE hardcover_links;
