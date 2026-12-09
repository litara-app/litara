-- +goose Up
-- Follows and the Coming soon page (ADR-0150 points 7 and 8).

-- A reader's own choice for an author or series. Authors and series they have started or finished are followed
-- without a row; a row with following = false unfollows one of those, and following = true follows any other.
CREATE TABLE follows (
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind       text NOT NULL CHECK (kind IN ('author', 'series')),
    name_key   text NOT NULL CHECK (char_length(name_key) BETWEEN 1 AND 512),
    name       text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 512),
    following  boolean NOT NULL,
    changed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, kind, name_key)
);

-- When each author's recent and coming books were last asked for, and when they are due again.
CREATE TABLE author_release_checks (
    author_key    text PRIMARY KEY,
    name          text NOT NULL,
    checked_at    timestamptz,
    next_check_at timestamptz NOT NULL DEFAULT now(),
    failures      integer NOT NULL DEFAULT 0 CHECK (failures >= 0)
);
CREATE INDEX author_release_checks_due ON author_release_checks (next_check_at);

-- A provider's recent and coming books of an author. Display information only: they are not catalog titles. Covers are
-- re-encoded copies, as for series members (ADR-0106).
CREATE TABLE author_releases (
    author_key      text NOT NULL REFERENCES author_release_checks (author_key) ON DELETE CASCADE,
    provider        text NOT NULL,
    book_id         text NOT NULL,
    title           text NOT NULL,
    authors         text[] NOT NULL DEFAULT '{}',
    released        text NOT NULL,
    url             text NOT NULL DEFAULT '',
    series_name     text NOT NULL DEFAULT '',
    series_position integer NOT NULL DEFAULT 0 CHECK (series_position >= 0),
    cover_url       text NOT NULL DEFAULT '',
    cover           bytea,
    cover_version   uuid,
    PRIMARY KEY (author_key, provider, book_id),
    CHECK ((cover IS NULL) = (cover_version IS NULL))
);

-- The release-day notices sent, one per reader and book (ADR-0150 point 8).
CREATE TABLE release_notices (
    user_id  uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    book_key text NOT NULL,
    sent_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, book_key)
);

-- +goose Down
DROP TABLE release_notices;
DROP TABLE author_releases;
DROP TABLE author_release_checks;
DROP TABLE follows;
