-- Renaming and merging series (ADR-0185).

-- name: SeriesTitlesToMove :many
-- The titles the user can see whose main series is this one.
SELECT t.id, t.title, t.authors, t.series_index FROM titles t
WHERE lower(t.series_name) = sqlc.arg(name_key)::text
  AND EXISTS (SELECT 1 FROM title_holdings h JOIN user_library_grants g ON g.library_id = h.library_id AND g.user_id = sqlc.arg(user_id) WHERE h.title_id = t.id)
ORDER BY t.id
FOR UPDATE OF t;

-- name: TitleEditionIDs :many
SELECT id FROM editions WHERE title_id = $1 ORDER BY id;

-- name: SeriesFieldLocked :one
-- Whether any file of the title has its series name locked (ADR-0097): a merge leaves such a title alone.
SELECT (EXISTS (SELECT 1 FROM metadata_values WHERE subject_kind = 'title' AND subject_id = sqlc.arg(title_id) AND field = 'series_name' AND locked)
     OR EXISTS (SELECT 1 FROM edition_metadata_values v JOIN editions e ON e.id = v.edition_id
                WHERE e.title_id = sqlc.arg(title_id) AND v.field = 'series_name' AND v.locked))::boolean;

-- name: SetTitleSeriesEdit :exec
INSERT INTO metadata_values (subject_kind, subject_id, field, source, value, protected_clear)
VALUES ('title', sqlc.arg(title_id), 'series_name', 'user', to_jsonb(sqlc.arg(name)::text), false)
ON CONFLICT (subject_kind, subject_id, field, source) DO UPDATE SET value = EXCLUDED.value, protected_clear = false, updated_at = now();

-- name: SetEditionSeriesEdit :exec
INSERT INTO edition_metadata_values (edition_id, field, source, value, protected_clear)
VALUES (sqlc.arg(edition_id), 'series_name', 'user', to_jsonb(sqlc.arg(name)::text), false)
ON CONFLICT (edition_id, field, source) DO UPDATE SET value = EXCLUDED.value, protected_clear = false, updated_at = now();

-- name: MoveAlsoIn :exec
-- Further series filed under the old name move to the new one; a title already filed under both keeps one row.
WITH gone AS (
  DELETE FROM title_also_in a WHERE a.series_key = sqlc.arg(from_key)::text
    AND EXISTS (SELECT 1 FROM title_also_in b WHERE b.title_id = a.title_id AND b.series_key = lower(sqlc.arg(into_name)::text))
)
UPDATE title_also_in SET series_name = sqlc.arg(into_name)::text WHERE series_key = sqlc.arg(from_key)::text;

-- name: DropAlsoInEqualToMain :exec
DELETE FROM title_also_in a USING titles t
WHERE t.id = a.title_id AND t.series_name IS NOT NULL AND a.series_key = lower(btrim(t.series_name));

-- name: CopyMissingSeriesValues :exec
INSERT INTO directory_values (kind, name_key, field, value, locked, provider, provider_url, updated_by)
SELECT 'series', sqlc.arg(target_key)::text, v.field, v.value, v.locked, v.provider, v.provider_url, sqlc.arg(updated_by)
FROM directory_values v WHERE v.kind = 'series' AND v.name_key = sqlc.arg(source_key)::text
ON CONFLICT (kind, name_key, field) DO NOTHING;

-- name: MoveSeriesMatch :execrows
-- The matched provider list moves with the series when the target has none; its members follow by key.
UPDATE series_matches SET name_key = sqlc.arg(target_key)::text
WHERE name_key = sqlc.arg(source_key)::text AND NOT EXISTS (SELECT 1 FROM series_matches m WHERE m.name_key = sqlc.arg(target_key)::text);

-- name: MoveSeriesFollows :exec
INSERT INTO follows (user_id, kind, name_key, name, following, changed_at)
SELECT f.user_id, 'series', sqlc.arg(target_key)::text, sqlc.arg(target_name)::text, f.following, f.changed_at
FROM follows f WHERE f.kind = 'series' AND f.name_key = sqlc.arg(source_key)::text
ON CONFLICT (user_id, kind, name_key) DO NOTHING;

-- name: UpsertSeriesAlias :exec
INSERT INTO series_aliases (alias_key, alias_name, target_name, merged_by) VALUES ($1, $2, $3, $4)
ON CONFLICT (alias_key) DO UPDATE SET alias_name = EXCLUDED.alias_name, target_name = EXCLUDED.target_name,
  merged_by = EXCLUDED.merged_by, merged_at = now();

-- name: RetargetSeriesAliases :exec
UPDATE series_aliases SET target_name = sqlc.arg(target_name)::text WHERE lower(btrim(target_name)) = sqlc.arg(old_key)::text;

-- name: DeleteSeriesAlias :execrows
DELETE FROM series_aliases WHERE alias_key = $1;

-- name: ListSeriesAliases :many
SELECT alias_key, alias_name FROM series_aliases WHERE lower(btrim(target_name)) = $1 ORDER BY lower(alias_name), alias_key;

-- name: SeriesKeys :many
-- Every series the user can see, for suggesting duplicates (ADR-0185).
SELECT lower(t.series_name)::text AS name_key, mode() WITHIN GROUP (ORDER BY t.series_name)::text AS name, count(*)::bigint AS titles
FROM titles t
WHERE btrim(COALESCE(t.series_name, '')) <> ''
  AND EXISTS (SELECT 1 FROM title_holdings h JOIN user_library_grants g ON g.library_id = h.library_id AND g.user_id = sqlc.arg(user_id) WHERE h.title_id = t.id)
GROUP BY lower(t.series_name);
