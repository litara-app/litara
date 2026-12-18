-- +goose Up
-- Author merges rewrite the books (ADR-0186, amending ADR-0144): a merge gives each book the new author name as an
-- edit, and the remembered old name maps books added later. target_name is the spelling written; it is NULL for a
-- merge made before this change until the server's one-time fix has rewritten its books.
ALTER TABLE author_aliases ADD COLUMN target_name text CHECK (target_name IS NULL OR (btrim(target_name) <> '' AND char_length(target_name) <= 1024));

-- A list of author names with every name of one author (its key, or a name merged into it) replaced by p_into, in the
-- same place. A name that then appears twice keeps its first place.
-- +goose StatementBegin
CREATE FUNCTION author_names_replace(p_names text[], p_key text, p_into text) RETURNS text[] LANGUAGE sql STABLE AS $$
    SELECT COALESCE(array_agg(d.v ORDER BY d.ord), '{}')
    FROM (
        SELECT DISTINCT ON (author_match_key(r.v)) r.v, r.ord
        FROM (
            SELECT CASE WHEN author_match_key(u.n) = p_key OR author_key(u.n) = p_key THEN p_into ELSE u.n END AS v, u.ord
            FROM unnest(p_names) WITH ORDINALITY AS u(n, ord)
        ) r
        ORDER BY author_match_key(r.v), r.ord
    ) d
$$;
-- +goose StatementEnd

-- Every way a title gets its authors (scans of new books, edits, imports) goes through this, so a merged name is
-- stored as the author it was merged into. A title whose authors are locked keeps what it is given.
-- +goose StatementBegin
CREATE FUNCTION titles_author_alias() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    al record;
BEGIN
    IF NEW.authors IS NULL OR cardinality(NEW.authors) = 0 THEN
        RETURN NEW;
    END IF;
    IF TG_OP = 'UPDATE' AND NEW.authors IS NOT DISTINCT FROM OLD.authors THEN
        RETURN NEW;
    END IF;
    IF EXISTS (SELECT 1 FROM metadata_values v WHERE v.subject_kind = 'title' AND v.subject_id = NEW.id AND v.field = 'authors' AND v.locked)
       OR EXISTS (SELECT 1 FROM edition_metadata_values v JOIN editions e ON e.id = v.edition_id
                  WHERE e.title_id = NEW.id AND v.field = 'authors' AND v.locked) THEN
        RETURN NEW;
    END IF;
    FOR al IN SELECT DISTINCT a.alias_key, a.target_name FROM unnest(NEW.authors) AS u(n)
              JOIN author_aliases a ON a.alias_key = author_match_key(u.n) AND a.target_name IS NOT NULL LOOP
        NEW.authors := author_names_replace(NEW.authors, al.alias_key, al.target_name);
    END LOOP;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER titles_author_alias BEFORE INSERT OR UPDATE OF authors ON titles
    FOR EACH ROW EXECUTE FUNCTION titles_author_alias();

-- +goose Down
DROP TRIGGER titles_author_alias ON titles;
DROP FUNCTION titles_author_alias();
DROP FUNCTION author_names_replace(text[], text, text);
ALTER TABLE author_aliases DROP COLUMN target_name;
