-- name: ListMetadataValues :many
SELECT * FROM metadata_values WHERE subject_kind = $1 AND subject_id = $2 ORDER BY field, source;

-- UpsertMetadataValue reports one row when the stored value or clear changed and none when it was already the same, so
-- callers advance the title's metadata revision only for a real change. The lock is never changed here (ADR-0097).
-- name: UpsertMetadataValue :execrows
INSERT INTO metadata_values (subject_kind, subject_id, field, source, value, protected_clear)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (subject_kind, subject_id, field, source) DO UPDATE SET value = EXCLUDED.value,
    protected_clear = EXCLUDED.protected_clear, updated_at = now()
WHERE (metadata_values.value, metadata_values.protected_clear) IS DISTINCT FROM (EXCLUDED.value, EXCLUDED.protected_clear);

-- name: DeleteMetadataValue :execrows
DELETE FROM metadata_values WHERE subject_kind = $1 AND subject_id = $2 AND field = $3 AND source = $4;

-- name: SetMetadataLock :execrows
UPDATE metadata_values SET locked = sqlc.arg(locked), updated_at = now()
WHERE subject_kind = sqlc.arg(subject_kind) AND subject_id = sqlc.arg(subject_id) AND field = sqlc.arg(field) AND source = 'user'
  AND locked <> sqlc.arg(locked);

-- name: LockTitleMetadataRevision :one
SELECT metadata_revision FROM titles WHERE id = $1 FOR UPDATE;

-- name: GetTitleMetadataRevision :one
SELECT metadata_revision FROM titles WHERE id = $1;

-- name: BumpTitleMetadataRevision :exec
UPDATE titles SET metadata_revision = metadata_revision + 1 WHERE id = $1;

-- name: GetTitleRow :one
SELECT id, title, authors, series_name, series_index, identifier FROM titles WHERE id = $1;

-- name: UpdateTitleFields :exec
-- A series name merged into another one is stored under the series it was merged into (ADR-0185), and a series that
-- becomes the title's main one stops being one of its further series (ADR-0183).
WITH s AS (
  SELECT COALESCE((SELECT a.target_name FROM series_aliases a WHERE a.alias_key = lower(btrim(sqlc.narg(series_name)::text))), sqlc.narg(series_name)::text) AS name
), promoted AS (
  DELETE FROM title_also_in WHERE title_id = sqlc.arg(id) AND series_key = lower(btrim(COALESCE((SELECT name FROM s), '')))
)
UPDATE titles SET title = sqlc.arg(title), authors = sqlc.arg(authors), series_name = (SELECT name FROM s), series_index = sqlc.narg(series_index)
WHERE id = sqlc.arg(id);

-- name: GetRecordingRow :one
SELECT id, title_id, library_id, narrators FROM active_recordings WHERE id = $1;

-- name: UpdateRecordingNarrators :exec
UPDATE recordings SET narrators = $2 WHERE id = $1;

-- name: ListLibraryAssociated :many
SELECT kind, rel_path, recording_id FROM associations
WHERE library_id = $1 AND state = 'associated' AND kind IN ('json', 'opf') AND recording_id IS NOT NULL ORDER BY rel_path;

-- name: GetProviderLookup :one
SELECT * FROM provider_lookups WHERE recording_id = $1 AND provider = $2;

-- name: SetProviderLookup :exec
INSERT INTO provider_lookups (recording_id, provider, outcome, detail) VALUES ($1, $2, $3, $4)
ON CONFLICT (recording_id, provider) DO UPDATE SET outcome = EXCLUDED.outcome, detail = EXCLUDED.detail, looked_up_at = now();

-- name: GetFileLibrary :one
SELECT x.library_id::uuid FROM (
    SELECT o.library_id FROM file_observations o WHERE o.file_id = $1
    UNION
    SELECT r.library_id FROM recording_files rf JOIN active_recordings r ON r.id = rf.recording_id WHERE rf.file_id = $1
) x LIMIT 1;
