-- +goose Up
-- Metadata matching in the book drop (ADR-0161).

-- One row per file in the drop folder that has been read: what an online lookup will search for, and the match found
-- or chosen. A row whose file changed size or time is read again; a row whose file left the folder is removed.
CREATE TABLE book_drop_files (
    rel_path      text PRIMARY KEY,
    size_bytes    bigint NOT NULL,
    mtime         timestamptz NOT NULL,
    query_title   text NOT NULL DEFAULT '',
    query_authors text[] NOT NULL DEFAULT '{}',
    query_isbn    text NOT NULL DEFAULT '',
    query_asin    text NOT NULL DEFAULT '',
    query_from    text NOT NULL CHECK (query_from IN ('file', 'name', 'edited')),
    match_state   text NOT NULL DEFAULT 'none' CHECK (match_state IN ('none', 'matched', 'choose', 'no_match', 'failed')),
    match_rule    text CHECK (match_rule IN ('identifier', 'title_author', 'chosen')),
    matches       jsonb NOT NULL DEFAULT '{}',
    updated_at    timestamptz NOT NULL DEFAULT now()
);

-- A match carried into a library by an import, applied once a scan has added the file to the catalog.
CREATE TABLE book_drop_pending (
    library_id uuid NOT NULL REFERENCES libraries (id) ON DELETE CASCADE,
    target_rel text NOT NULL,
    matches    jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (library_id, target_rel)
);

-- +goose Down
DROP TABLE IF EXISTS book_drop_pending;
DROP TABLE IF EXISTS book_drop_files;
