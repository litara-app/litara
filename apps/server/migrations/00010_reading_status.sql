-- +goose Up
-- A reading status of the person's own choosing (ADR-0162).

-- The status the person picked, and when. Null is "use the automatic status".
ALTER TABLE title_personal
    ADD COLUMN reading_status text CHECK (reading_status IN ('unread', 'want_to_read', 'reading', 'on_hold', 'rereading', 'finished', 'abandoned')),
    ADD COLUMN reading_status_at timestamptz,
    ADD CHECK ((reading_status IS NULL) = (reading_status_at IS NULL));

-- A title's reading status for one person (ADR-0162). Without a pick it is worked out from reading, as before: finished
-- when any edition, recording or paper copy is finished, reading when any has a place, otherwise unread. A pick wins,
-- except that reading after picking Unread or Want to read makes it Reading (or Read, if that reading finished it), and
-- finishing after picking Reading or Re-reading makes it Read. On hold, Read and Abandoned stay until changed.
-- +goose StatementBegin
CREATE FUNCTION title_reading_status(p_user uuid, p_title uuid) RETURNS text LANGUAGE sql STABLE AS $$
  WITH pick AS (
    SELECT p.reading_status AS status, p.reading_status_at AS at FROM title_personal p
    WHERE p.user_id = p_user AND p.title_id = p_title AND p.reading_status IS NOT NULL
  ), later AS (
    SELECT
      EXISTS (SELECT 1 FROM edition_completion_state c JOIN editions e ON e.id = c.edition_id WHERE c.user_id = p_user AND e.title_id = p_title AND c.finished AND c.changed_at > k.at)
        OR EXISTS (SELECT 1 FROM completion_state c JOIN recordings r ON r.id = c.recording_id WHERE c.user_id = p_user AND r.title_id = p_title AND c.finished AND c.changed_at > k.at)
        OR EXISTS (SELECT 1 FROM paper_reading_state s JOIN physical_copies p ON p.id = s.copy_id WHERE s.user_id = p_user AND p.title_id = p_title AND s.status = 'finished' AND s.changed_at > k.at) AS finished,
      EXISTS (SELECT 1 FROM edition_position_state s JOIN editions e ON e.id = s.edition_id WHERE s.user_id = p_user AND e.title_id = p_title AND s.received_at > k.at)
        OR EXISTS (SELECT 1 FROM position_state s JOIN recordings r ON r.id = s.recording_id WHERE s.user_id = p_user AND r.title_id = p_title AND s.received_at > k.at)
        OR EXISTS (SELECT 1 FROM paper_reading_state s JOIN physical_copies p ON p.id = s.copy_id WHERE s.user_id = p_user AND p.title_id = p_title AND s.status = 'reading' AND s.changed_at > k.at) AS read
    FROM pick k
  )
  SELECT COALESCE(
    (SELECT CASE
       WHEN k.status IN ('unread', 'want_to_read') AND l.finished THEN 'finished'
       WHEN k.status IN ('unread', 'want_to_read') AND l.read THEN 'reading'
       WHEN k.status IN ('reading', 'rereading') AND l.finished THEN 'finished'
       ELSE k.status END
     FROM pick k, later l),
    CASE
      WHEN EXISTS (SELECT 1 FROM edition_completion_state c JOIN editions e ON e.id = c.edition_id WHERE c.user_id = p_user AND e.title_id = p_title AND c.finished)
        OR EXISTS (SELECT 1 FROM completion_state c JOIN recordings r ON r.id = c.recording_id WHERE c.user_id = p_user AND r.title_id = p_title AND c.finished)
        -- A finished paper copy counts even after the copy is removed; "reading" only while the copy is there to change.
        OR EXISTS (SELECT 1 FROM paper_reading_state s JOIN physical_copies p ON p.id = s.copy_id WHERE s.user_id = p_user AND p.title_id = p_title AND s.status = 'finished') THEN 'finished'
      WHEN EXISTS (SELECT 1 FROM edition_position_state s JOIN editions e ON e.id = s.edition_id WHERE s.user_id = p_user AND e.title_id = p_title AND s.captured_at IS NOT NULL)
        OR EXISTS (SELECT 1 FROM position_state s JOIN recordings r ON r.id = s.recording_id WHERE s.user_id = p_user AND r.title_id = p_title AND s.captured_at IS NOT NULL)
        OR EXISTS (SELECT 1 FROM paper_reading_state s JOIN physical_copies p ON p.id = s.copy_id WHERE s.user_id = p_user AND p.title_id = p_title AND p.removed_at IS NULL AND s.status = 'reading') THEN 'reading'
      ELSE 'unread' END
  )::text
$$;
-- +goose StatementEnd

-- title_rows (ADR-0085) now reads the status above.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION title_rows(p_user uuid) RETURNS TABLE (
    id uuid, title text, authors text[], series_name text, series_index double precision,
    edition_count bigint, recording_count bigint, languages text[], formats text[], library_ids uuid[],
    added_at timestamptz, publisher text, published text, page_count int, rating_halves smallint, status text,
    has_description boolean, tags text[], audio_formats text[], copy_count bigint
) LANGUAGE sql STABLE AS $$
  SELECT t.id, t.title, t.authors, t.series_name, t.series_index,
    (SELECT count(*) FROM editions e JOIN user_library_grants g ON g.library_id = e.library_id AND g.user_id = p_user WHERE e.title_id = t.id)::bigint AS edition_count,
    (SELECT count(*) FROM active_recordings r JOIN user_library_grants g ON g.library_id = r.library_id AND g.user_id = p_user WHERE r.title_id = t.id)::bigint AS recording_count,
    COALESCE((SELECT array_agg(DISTINCT x.v) FROM (
        SELECT e.language AS v FROM editions e JOIN user_library_grants g ON g.library_id = e.library_id AND g.user_id = p_user WHERE e.title_id = t.id
        UNION ALL SELECT p.language FROM physical_copies p JOIN user_library_grants g ON g.library_id = p.library_id AND g.user_id = p_user
          WHERE p.title_id = t.id AND p.removed_at IS NULL) x WHERE x.v IS NOT NULL), '{}')::text[] AS languages,
    (COALESCE((SELECT array_agg(DISTINCT e.format ORDER BY e.format) FROM editions e JOIN user_library_grants g ON g.library_id = e.library_id AND g.user_id = p_user WHERE e.title_id = t.id), '{}')::text[]
      || CASE WHEN EXISTS (SELECT 1 FROM active_recordings r JOIN user_library_grants g ON g.library_id = r.library_id AND g.user_id = p_user WHERE r.title_id = t.id) THEN ARRAY['audio']::text[] ELSE '{}'::text[] END
      || CASE WHEN EXISTS (SELECT 1 FROM physical_copies p JOIN user_library_grants g ON g.library_id = p.library_id AND g.user_id = p_user WHERE p.title_id = t.id AND p.removed_at IS NULL) THEN ARRAY['paper']::text[] ELSE '{}'::text[] END)::text[] AS formats,
    COALESCE((SELECT array_agg(DISTINCT h.library_id ORDER BY h.library_id) FROM title_holdings h
        JOIN user_library_grants g ON g.library_id = h.library_id AND g.user_id = p_user WHERE h.title_id = t.id), '{}')::uuid[] AS library_ids,
    (SELECT min(h.created_at) FROM title_holdings h JOIN user_library_grants g ON g.library_id = h.library_id AND g.user_id = p_user
        WHERE h.title_id = t.id)::timestamptz AS added_at,
    COALESCE((SELECT s.v FROM (SELECT NULLIF(effective_edition_field(e.id, 'publisher') #>> '{}', '') AS v, e.created_at FROM editions e JOIN user_library_grants g ON g.library_id = e.library_id AND g.user_id = p_user WHERE e.title_id = t.id) s WHERE s.v IS NOT NULL ORDER BY s.created_at LIMIT 1),
             NULLIF(effective_title_field(t.id, 'publisher') #>> '{}', ''))::text AS publisher,
    COALESCE((SELECT s.v FROM (SELECT NULLIF(effective_edition_field(e.id, 'published') #>> '{}', '') AS v, e.created_at FROM editions e JOIN user_library_grants g ON g.library_id = e.library_id AND g.user_id = p_user WHERE e.title_id = t.id) s WHERE s.v IS NOT NULL ORDER BY s.created_at LIMIT 1),
             NULLIF(effective_title_field(t.id, 'published') #>> '{}', ''))::text AS published,
    -- An ebook edition's page count first, else a paper copy's.
    COALESCE((SELECT s.v FROM (SELECT (effective_edition_field(e.id, 'page_count') #>> '{}')::int AS v, e.created_at FROM editions e JOIN user_library_grants g ON g.library_id = e.library_id AND g.user_id = p_user WHERE e.title_id = t.id) s WHERE s.v IS NOT NULL ORDER BY s.created_at LIMIT 1),
             (SELECT p.page_count FROM physical_copies p JOIN user_library_grants g ON g.library_id = p.library_id AND g.user_id = p_user WHERE p.title_id = t.id AND p.removed_at IS NULL AND p.page_count IS NOT NULL ORDER BY p.created_at, p.id LIMIT 1))::int AS page_count,
    (SELECT p.rating_halves FROM title_personal p WHERE p.user_id = p_user AND p.title_id = t.id)::smallint AS rating_halves,
    title_reading_status(p_user, t.id) AS status
    ,
    COALESCE(NULLIF(effective_title_field(t.id, 'description') #>> '{}', '') IS NOT NULL
      OR EXISTS (SELECT 1 FROM editions e JOIN user_library_grants g ON g.library_id = e.library_id AND g.user_id = p_user WHERE e.title_id = t.id AND NULLIF(effective_edition_field(e.id, 'description') #>> '{}', '') IS NOT NULL), false) AS has_description,
    -- Read only by filters (ADR-0107): the title's tags and those of granted editions.
    COALESCE((SELECT array_agg(DISTINCT x.v) FROM (
        SELECT tg.v FROM metadata_values mv, jsonb_array_elements_text(CASE WHEN jsonb_typeof(mv.value) = 'array' THEN mv.value ELSE '[]'::jsonb END) AS tg(v)
          WHERE mv.subject_kind = 'title' AND mv.subject_id = t.id AND mv.field = 'tags' AND NOT mv.protected_clear
        UNION ALL
        SELECT et.v FROM editions e JOIN user_library_grants g ON g.library_id = e.library_id AND g.user_id = p_user
          JOIN edition_metadata_values ev ON ev.edition_id = e.id AND ev.field = 'tags' AND NOT ev.protected_clear,
          jsonb_array_elements_text(CASE WHEN jsonb_typeof(ev.value) = 'array' THEN ev.value ELSE '[]'::jsonb END) AS et(v)
          WHERE e.title_id = t.id) x), '{}')::text[] AS tags,
    -- Read only by filters (ADR-0107): the file extensions of granted recordings. "formats" keeps the single value "audio".
    COALESCE((SELECT array_agg(DISTINCT lower(substring(fv.filename from '\.([^.]+)$'))) FILTER (WHERE fv.filename ~ '\.[^.]+$')
        FROM active_recordings r
        JOIN user_library_grants g ON g.library_id = r.library_id AND g.user_id = p_user
        JOIN recording_files rf ON rf.recording_id = r.id
        JOIN file_versions fv ON fv.file_id = rf.file_id AND fv.current
        WHERE r.title_id = t.id), '{}')::text[] AS audio_formats,
    (SELECT count(*) FROM physical_copies p JOIN user_library_grants g ON g.library_id = p.library_id AND g.user_id = p_user WHERE p.title_id = t.id AND p.removed_at IS NULL)::bigint AS copy_count
  FROM titles t
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION title_rows(p_user uuid) RETURNS TABLE (
    id uuid, title text, authors text[], series_name text, series_index double precision,
    edition_count bigint, recording_count bigint, languages text[], formats text[], library_ids uuid[],
    added_at timestamptz, publisher text, published text, page_count int, rating_halves smallint, status text,
    has_description boolean, tags text[], audio_formats text[], copy_count bigint
) LANGUAGE sql STABLE AS $$
  SELECT t.id, t.title, t.authors, t.series_name, t.series_index,
    (SELECT count(*) FROM editions e JOIN user_library_grants g ON g.library_id = e.library_id AND g.user_id = p_user WHERE e.title_id = t.id)::bigint AS edition_count,
    (SELECT count(*) FROM active_recordings r JOIN user_library_grants g ON g.library_id = r.library_id AND g.user_id = p_user WHERE r.title_id = t.id)::bigint AS recording_count,
    COALESCE((SELECT array_agg(DISTINCT x.v) FROM (
        SELECT e.language AS v FROM editions e JOIN user_library_grants g ON g.library_id = e.library_id AND g.user_id = p_user WHERE e.title_id = t.id
        UNION ALL SELECT p.language FROM physical_copies p JOIN user_library_grants g ON g.library_id = p.library_id AND g.user_id = p_user
          WHERE p.title_id = t.id AND p.removed_at IS NULL) x WHERE x.v IS NOT NULL), '{}')::text[] AS languages,
    (COALESCE((SELECT array_agg(DISTINCT e.format ORDER BY e.format) FROM editions e JOIN user_library_grants g ON g.library_id = e.library_id AND g.user_id = p_user WHERE e.title_id = t.id), '{}')::text[]
      || CASE WHEN EXISTS (SELECT 1 FROM active_recordings r JOIN user_library_grants g ON g.library_id = r.library_id AND g.user_id = p_user WHERE r.title_id = t.id) THEN ARRAY['audio']::text[] ELSE '{}'::text[] END
      || CASE WHEN EXISTS (SELECT 1 FROM physical_copies p JOIN user_library_grants g ON g.library_id = p.library_id AND g.user_id = p_user WHERE p.title_id = t.id AND p.removed_at IS NULL) THEN ARRAY['paper']::text[] ELSE '{}'::text[] END)::text[] AS formats,
    COALESCE((SELECT array_agg(DISTINCT h.library_id ORDER BY h.library_id) FROM title_holdings h
        JOIN user_library_grants g ON g.library_id = h.library_id AND g.user_id = p_user WHERE h.title_id = t.id), '{}')::uuid[] AS library_ids,
    (SELECT min(h.created_at) FROM title_holdings h JOIN user_library_grants g ON g.library_id = h.library_id AND g.user_id = p_user
        WHERE h.title_id = t.id)::timestamptz AS added_at,
    COALESCE((SELECT s.v FROM (SELECT NULLIF(effective_edition_field(e.id, 'publisher') #>> '{}', '') AS v, e.created_at FROM editions e JOIN user_library_grants g ON g.library_id = e.library_id AND g.user_id = p_user WHERE e.title_id = t.id) s WHERE s.v IS NOT NULL ORDER BY s.created_at LIMIT 1),
             NULLIF(effective_title_field(t.id, 'publisher') #>> '{}', ''))::text AS publisher,
    COALESCE((SELECT s.v FROM (SELECT NULLIF(effective_edition_field(e.id, 'published') #>> '{}', '') AS v, e.created_at FROM editions e JOIN user_library_grants g ON g.library_id = e.library_id AND g.user_id = p_user WHERE e.title_id = t.id) s WHERE s.v IS NOT NULL ORDER BY s.created_at LIMIT 1),
             NULLIF(effective_title_field(t.id, 'published') #>> '{}', ''))::text AS published,
    -- An ebook edition's page count first, else a paper copy's.
    COALESCE((SELECT s.v FROM (SELECT (effective_edition_field(e.id, 'page_count') #>> '{}')::int AS v, e.created_at FROM editions e JOIN user_library_grants g ON g.library_id = e.library_id AND g.user_id = p_user WHERE e.title_id = t.id) s WHERE s.v IS NOT NULL ORDER BY s.created_at LIMIT 1),
             (SELECT p.page_count FROM physical_copies p JOIN user_library_grants g ON g.library_id = p.library_id AND g.user_id = p_user WHERE p.title_id = t.id AND p.removed_at IS NULL AND p.page_count IS NOT NULL ORDER BY p.created_at, p.id LIMIT 1))::int AS page_count,
    (SELECT p.rating_halves FROM title_personal p WHERE p.user_id = p_user AND p.title_id = t.id)::smallint AS rating_halves,
    CASE
      WHEN EXISTS (SELECT 1 FROM edition_completion_state c JOIN editions e ON e.id = c.edition_id WHERE c.user_id = p_user AND e.title_id = t.id AND c.finished)
        OR EXISTS (SELECT 1 FROM completion_state c JOIN recordings r ON r.id = c.recording_id WHERE c.user_id = p_user AND r.title_id = t.id AND c.finished)
        -- A finished paper copy counts even after the copy is removed; "reading" only while the copy is there to change.
        OR EXISTS (SELECT 1 FROM paper_reading_state s JOIN physical_copies p ON p.id = s.copy_id WHERE s.user_id = p_user AND p.title_id = t.id AND s.status = 'finished') THEN 'finished'
      WHEN EXISTS (SELECT 1 FROM edition_position_state s JOIN editions e ON e.id = s.edition_id WHERE s.user_id = p_user AND e.title_id = t.id AND s.captured_at IS NOT NULL)
        OR EXISTS (SELECT 1 FROM position_state s JOIN recordings r ON r.id = s.recording_id WHERE s.user_id = p_user AND r.title_id = t.id AND s.captured_at IS NOT NULL)
        OR EXISTS (SELECT 1 FROM paper_reading_state s JOIN physical_copies p ON p.id = s.copy_id WHERE s.user_id = p_user AND p.title_id = t.id AND p.removed_at IS NULL AND s.status = 'reading') THEN 'reading'
      ELSE 'unread' END::text AS status
    ,
    COALESCE(NULLIF(effective_title_field(t.id, 'description') #>> '{}', '') IS NOT NULL
      OR EXISTS (SELECT 1 FROM editions e JOIN user_library_grants g ON g.library_id = e.library_id AND g.user_id = p_user WHERE e.title_id = t.id AND NULLIF(effective_edition_field(e.id, 'description') #>> '{}', '') IS NOT NULL), false) AS has_description,
    -- Read only by filters (ADR-0107): the title's tags and those of granted editions.
    COALESCE((SELECT array_agg(DISTINCT x.v) FROM (
        SELECT tg.v FROM metadata_values mv, jsonb_array_elements_text(CASE WHEN jsonb_typeof(mv.value) = 'array' THEN mv.value ELSE '[]'::jsonb END) AS tg(v)
          WHERE mv.subject_kind = 'title' AND mv.subject_id = t.id AND mv.field = 'tags' AND NOT mv.protected_clear
        UNION ALL
        SELECT et.v FROM editions e JOIN user_library_grants g ON g.library_id = e.library_id AND g.user_id = p_user
          JOIN edition_metadata_values ev ON ev.edition_id = e.id AND ev.field = 'tags' AND NOT ev.protected_clear,
          jsonb_array_elements_text(CASE WHEN jsonb_typeof(ev.value) = 'array' THEN ev.value ELSE '[]'::jsonb END) AS et(v)
          WHERE e.title_id = t.id) x), '{}')::text[] AS tags,
    -- Read only by filters (ADR-0107): the file extensions of granted recordings. "formats" keeps the single value "audio".
    COALESCE((SELECT array_agg(DISTINCT lower(substring(fv.filename from '\.([^.]+)$'))) FILTER (WHERE fv.filename ~ '\.[^.]+$')
        FROM active_recordings r
        JOIN user_library_grants g ON g.library_id = r.library_id AND g.user_id = p_user
        JOIN recording_files rf ON rf.recording_id = r.id
        JOIN file_versions fv ON fv.file_id = rf.file_id AND fv.current
        WHERE r.title_id = t.id), '{}')::text[] AS audio_formats,
    (SELECT count(*) FROM physical_copies p JOIN user_library_grants g ON g.library_id = p.library_id AND g.user_id = p_user WHERE p.title_id = t.id AND p.removed_at IS NULL)::bigint AS copy_count
  FROM titles t
$$;
-- +goose StatementEnd
DROP FUNCTION title_reading_status(uuid, uuid);
ALTER TABLE title_personal DROP COLUMN reading_status_at, DROP COLUMN reading_status;
