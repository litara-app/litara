-- +goose Up
-- A book's further series (ADR-0164). A title keeps one main series on its row, the one its file names; these are the
-- other series an administrator filed it under. They live only in Litara: nothing writes them to the files.
CREATE TABLE title_also_in (
    title_id     uuid NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    series_name  text NOT NULL CHECK (btrim(series_name) <> '' AND char_length(series_name) <= 512),
    series_key   text GENERATED ALWAYS AS (lower(series_name)) STORED,
    series_index double precision CHECK (series_index IS NULL OR series_index >= 0),
    added_by     uuid REFERENCES users (id) ON DELETE SET NULL,
    added_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (title_id, series_key)
);
CREATE INDEX title_also_in_series ON title_also_in (series_key);

-- +goose Down
DROP TABLE title_also_in;
