-- +goose Up
-- Series names merged into another series (ADR-0185). A merge rewrites the moved books' series as an edit; this
-- remembers the old name so a book added later under it joins the series it was merged into.
CREATE TABLE series_aliases (
    alias_key   text PRIMARY KEY CHECK (alias_key = lower(btrim(alias_key)) AND alias_key <> ''),
    alias_name  text NOT NULL CHECK (btrim(alias_name) <> '' AND char_length(alias_name) <= 512),
    target_name text NOT NULL CHECK (btrim(target_name) <> '' AND char_length(target_name) <= 512),
    merged_by   uuid REFERENCES users (id) ON DELETE SET NULL,
    merged_at   timestamptz NOT NULL DEFAULT now(),
    CHECK (alias_key <> lower(btrim(target_name)))
);
CREATE INDEX series_aliases_target ON series_aliases (lower(btrim(target_name)));

-- Every way a title gets its series (scans of new books, edits, imports) goes through this, so a merged name never
-- comes back as a series of its own.
-- +goose StatementBegin
CREATE FUNCTION titles_series_alias() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.series_name IS NOT NULL THEN
        NEW.series_name := COALESCE((SELECT a.target_name FROM series_aliases a WHERE a.alias_key = lower(btrim(NEW.series_name))), NEW.series_name);
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER titles_series_alias BEFORE INSERT OR UPDATE OF series_name ON titles
    FOR EACH ROW EXECUTE FUNCTION titles_series_alias();

-- +goose Down
DROP TRIGGER titles_series_alias ON titles;
DROP FUNCTION titles_series_alias();
DROP TABLE series_aliases;
