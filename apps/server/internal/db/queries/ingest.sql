-- name: CreateScanRun :one
INSERT INTO scan_runs (library_id, trigger) VALUES ($1, $2)
ON CONFLICT (library_id) WHERE state IN ('queued', 'running') DO NOTHING
RETURNING *;

-- name: GetScanRun :one
SELECT * FROM scan_runs WHERE id = $1;

-- name: MarkScanRunning :one
UPDATE scan_runs SET state = 'running', started_at = COALESCE(started_at, sqlc.arg(now)::timestamptz)
WHERE id = $1 AND state IN ('queued', 'running') RETURNING *;

-- name: FinishScanRun :exec
UPDATE scan_runs SET state = $2, health = $3, files_seen = $4, failure = $5, completed_at = sqlc.arg(now)::timestamptz
WHERE id = $1 AND state IN ('queued', 'running');

-- name: ListDueLibraries :many
-- Podcast libraries are never scanned for books (ADR-0126).
SELECT c.library_id FROM library_config c
JOIN libraries l ON l.id = c.library_id AND l.content = 'books'
WHERE NOT EXISTS (
    SELECT 1 FROM scan_runs r
    WHERE r.library_id = c.library_id
      AND (r.state IN ('queued', 'running')
           OR (r.created_at > sqlc.arg(now)::timestamptz - make_interval(secs => c.scan_interval_secs)))
);

-- name: ListObservations :many
SELECT o.file_id, o.rel_path, o.size_bytes, o.mtime, o.missing_scans, o.missing,
       v.content_version, v.locator, v.available,
       fp.sha256, fp.size_bytes AS fp_size, fp.mtime AS fp_mtime, fp.verified_at
FROM file_observations o
JOIN file_versions v ON v.file_id = o.file_id AND v.current
LEFT JOIN fingerprints fp ON fp.content_version = v.content_version
WHERE o.library_id = $1
ORDER BY o.rel_path;

-- name: ListCandidates :many
SELECT * FROM file_candidates WHERE library_id = $1;

-- name: UpsertCandidate :exec
INSERT INTO file_candidates (library_id, rel_path, size_bytes, mtime, first_seen_at, last_seen_at)
VALUES ($1, $2, $3, $4, sqlc.arg(now)::timestamptz, sqlc.arg(now)::timestamptz)
ON CONFLICT (library_id, rel_path) DO UPDATE SET
    size_bytes = EXCLUDED.size_bytes, mtime = EXCLUDED.mtime,
    first_seen_at = CASE WHEN file_candidates.size_bytes = EXCLUDED.size_bytes AND file_candidates.mtime = EXCLUDED.mtime
                         THEN file_candidates.first_seen_at ELSE EXCLUDED.first_seen_at END,
    last_seen_at = EXCLUDED.last_seen_at;

-- name: DeleteCandidate :exec
DELETE FROM file_candidates WHERE library_id = $1 AND rel_path = $2;

-- name: DeleteCandidatesNotIn :exec
DELETE FROM file_candidates WHERE library_id = $1 AND NOT (rel_path = ANY(sqlc.arg(paths)::text[]));

-- name: InsertMediaFile :exec
INSERT INTO media_files (id) VALUES ($1);

-- name: InsertFileVersion :exec
INSERT INTO file_versions (content_version, file_id, locator, filename, mime_type, size_bytes, duration_ms, available, current)
VALUES ($1, $2, $3, $4, $5, $6, $7, true, true);

-- name: RetireCurrentVersion :exec
UPDATE file_versions SET current = false WHERE file_id = $1 AND current;

-- name: SetCurrentVersionAvailable :exec
UPDATE file_versions SET available = $2 WHERE file_id = $1 AND current;

-- name: SetVersionLocator :exec
UPDATE file_versions SET locator = $2, filename = $3 WHERE file_id = $1 AND current;

-- name: InsertFingerprint :exec
INSERT INTO fingerprints (content_version, sha256, size_bytes, mtime, computed_at, verified_at)
VALUES ($1, $2, $3, $4, sqlc.arg(now)::timestamptz, sqlc.arg(now)::timestamptz);

-- name: TouchFingerprint :exec
UPDATE fingerprints SET size_bytes = $2, mtime = $3, verified_at = sqlc.arg(now)::timestamptz WHERE content_version = $1;

-- name: InsertObservation :exec
INSERT INTO file_observations (file_id, library_id, rel_path, size_bytes, mtime, first_observed_at, last_observed_at, stable)
VALUES ($1, $2, $3, $4, $5, sqlc.arg(now)::timestamptz, sqlc.arg(now)::timestamptz, true);

-- name: UpdateObservation :exec
UPDATE file_observations SET rel_path = $2, size_bytes = $3, mtime = $4, last_observed_at = sqlc.arg(now)::timestamptz,
    missing_scans = 0, missing = false, stable = true
WHERE file_id = $1;

-- name: TouchObservations :exec
UPDATE file_observations SET last_observed_at = sqlc.arg(now)::timestamptz, missing_scans = 0, missing = false
WHERE file_id = ANY(sqlc.arg(file_ids)::uuid[]);

-- name: MarkObservationsAbsent :exec
UPDATE file_observations SET missing_scans = missing_scans + 1, missing = (missing_scans + 1 >= 2)
WHERE file_id = ANY(sqlc.arg(file_ids)::uuid[]);

-- name: BumpLayoutForFile :exec
UPDATE recordings SET layout_revision = gen_random_uuid()
WHERE id IN (SELECT recording_id FROM recording_files WHERE file_id = $1);

-- name: InsertFileMetadata :exec
INSERT INTO file_metadata (content_version, completeness, result, failure)
VALUES ($1, $2, $3, $4)
ON CONFLICT (content_version) DO UPDATE SET completeness = EXCLUDED.completeness, result = EXCLUDED.result,
    failure = EXCLUDED.failure, inspected_at = now();

-- name: UpsertOpenReview :exec
-- An ignored question is not asked again while it is about the same files (ADR-0134).
INSERT INTO review_items (library_id, kind, subject_key, candidates)
SELECT sqlc.arg(library_id)::uuid, sqlc.arg(kind)::text, sqlc.arg(subject_key)::text, sqlc.arg(candidates)::jsonb
WHERE NOT EXISTS (SELECT 1 FROM review_items d WHERE d.library_id = sqlc.arg(library_id)::uuid AND d.kind = sqlc.arg(kind)::text
    AND d.subject_key = sqlc.arg(subject_key)::text AND d.state = 'dismissed' AND d.candidates = sqlc.arg(candidates)::jsonb)
ON CONFLICT (library_id, kind, subject_key) WHERE state = 'open' DO UPDATE SET candidates = EXCLUDED.candidates;

-- name: ListOpenReviews :many
SELECT * FROM review_items WHERE library_id = $1 AND state = 'open' ORDER BY created_at, id;

-- name: CloseReviewByKey :exec
UPDATE review_items SET state = 'resolved', resolved_at = sqlc.arg(now)::timestamptz, resolution = '{"auto": true}'::jsonb
WHERE library_id = $1 AND kind = $2 AND subject_key = $3 AND state = 'open';

-- name: SetRootHealthAt :exec
INSERT INTO root_health (library_id, state, detail, checked_at) VALUES ($1, $2, $3, sqlc.arg(now)::timestamptz)
ON CONFLICT (library_id) DO UPDATE SET state = EXCLUDED.state, detail = EXCLUDED.detail, checked_at = EXCLUDED.checked_at;

-- name: ListDueVerification :many
-- A library is verified one interval after its last verification, or after its first scan if it never was.
SELECT c.library_id FROM library_config c
JOIN libraries l ON l.id = c.library_id AND l.content = 'books'
WHERE NOT EXISTS (SELECT 1 FROM scan_runs r WHERE r.library_id = c.library_id AND r.state IN ('queued', 'running'))
  AND EXISTS (SELECT 1 FROM scan_runs r WHERE r.library_id = c.library_id)
  AND COALESCE((SELECT max(r.created_at) FROM scan_runs r WHERE r.library_id = c.library_id AND r.trigger = 'verify'),
               (SELECT min(r.created_at) FROM scan_runs r WHERE r.library_id = c.library_id))
      <= sqlc.arg(now)::timestamptz - make_interval(secs => c.verify_interval_secs);

-- name: ListUngroupedAudio :many
SELECT o.file_id, v.content_version, o.rel_path, v.duration_ms, fm.result
FROM file_observations o
JOIN file_versions v ON v.file_id = o.file_id AND v.current AND v.available
LEFT JOIN file_metadata fm ON fm.content_version = v.content_version
WHERE o.library_id = $1 AND v.mime_type LIKE 'audio/%'
  AND NOT EXISTS (SELECT 1 FROM recording_files rf WHERE rf.file_id = o.file_id)
ORDER BY o.rel_path;

-- name: GetRecordingByGroupKey :one
SELECT * FROM recordings WHERE library_id = $1 AND group_key = $2 AND tombstoned_at IS NULL;

-- name: ListRecordingMembers :many
SELECT rf.recording_id, rf.sequence, o.file_id, v.content_version, o.rel_path, v.duration_ms, fm.result
FROM recording_files rf
JOIN file_observations o ON o.file_id = rf.file_id
JOIN file_versions v ON v.file_id = rf.file_id AND v.current
LEFT JOIN file_metadata fm ON fm.content_version = v.content_version
WHERE rf.recording_id = ANY(sqlc.arg(recording_ids)::uuid[])
ORDER BY rf.recording_id, rf.sequence;

-- name: ListLibraryRecordings :many
SELECT id, title_id, group_key, link_state FROM active_recordings WHERE library_id = $1 ORDER BY created_at, id;

-- name: InsertIngestTitle :exec
INSERT INTO titles (id, title, authors, group_key, identifier) VALUES ($1, $2, $3, $4, $5);

-- name: InsertIngestRecording :exec
INSERT INTO recordings (id, title_id, library_id, narrators, group_key, link_state) VALUES ($1, $2, $3, '{}', $4, $5);

-- name: ListLibraryTitlesByKey :many
-- Titles with a recording in this library, and paper titles in any library, which are offered for review (ADR-0116).
SELECT t.id, t.identifier FROM titles t
WHERE t.group_key = $2 AND (
  EXISTS (SELECT 1 FROM active_recordings r WHERE r.title_id = t.id AND r.library_id = $1)
  OR EXISTS (SELECT 1 FROM physical_copies p WHERE p.title_id = t.id AND p.removed_at IS NULL));

-- name: BumpRecordingLayout :exec
UPDATE recordings SET layout_revision = gen_random_uuid() WHERE id = $1;

-- name: UpsertIngestChapterSource :exec
INSERT INTO chapter_sources (recording_id, source, starts) VALUES ($1, $2, $3)
ON CONFLICT (recording_id, source) DO UPDATE SET starts = EXCLUDED.starts
WHERE EXCLUDED.source <> 'user';

-- name: UpsertAssociation :exec
INSERT INTO associations (library_id, kind, rel_path, recording_id, state, detail) VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (library_id, rel_path) DO UPDATE SET kind = EXCLUDED.kind, recording_id = EXCLUDED.recording_id,
    edition_id = NULL, state = EXCLUDED.state, detail = EXCLUDED.detail;

-- name: ListAssociations :many
SELECT * FROM associations WHERE library_id = $1 ORDER BY rel_path;

-- name: GetReviewItem :one
SELECT * FROM review_items WHERE id = $1;

-- name: ResolveReviewItem :one
UPDATE review_items SET state = 'resolved', resolution = $2, resolved_by = $3, resolved_at = sqlc.arg(now)::timestamptz
WHERE id = $1 AND state = 'open' RETURNING *;

-- name: HasKeepSeparate :one
SELECT EXISTS (SELECT 1 FROM review_items WHERE library_id = $1 AND kind = 'move' AND subject_key = $2
               AND state = 'resolved' AND resolution->>'keepSeparate' = 'true');

-- name: SetRecordingTitle :exec
UPDATE recordings SET title_id = $2, link_state = 'confirmed' WHERE id = $1;

-- name: ConfirmRecordingLink :exec
UPDATE recordings SET link_state = 'confirmed' WHERE id = $1;

-- name: DeleteTitleIfUnused :exec
-- A removed paper copy still holds its title, so that readers keep their history (ADR-0116).
DELETE FROM titles t WHERE t.id = $1 AND NOT EXISTS (SELECT 1 FROM active_recordings r WHERE r.title_id = t.id)
  AND NOT EXISTS (SELECT 1 FROM physical_copies p WHERE p.title_id = t.id);

-- name: SetAssociationState :exec
UPDATE associations SET state = $3, detail = $4, recording_id = $5, edition_id = NULL WHERE library_id = $1 AND rel_path = $2;

-- name: GetResolvedChoice :one
SELECT COALESCE(resolution->>'path', '')::text FROM review_items
WHERE library_id = $1 AND kind = 'association' AND subject_key = $2 AND state = 'resolved'
ORDER BY resolved_at DESC LIMIT 1;

-- name: RecordResolution :one
UPDATE review_items SET resolution = $2, resolved_by = $3, resolved_at = sqlc.arg(now)::timestamptz
WHERE id = $1 AND state = 'resolved' AND resolution->>'auto' = 'true' RETURNING *;

-- name: ListScanRuns :many
SELECT * FROM scan_runs WHERE library_id = $1 ORDER BY created_at DESC, id LIMIT 20;

-- name: GetEditionByFileID :one
SELECT * FROM editions WHERE file_id = $1;

-- name: ConfirmEditionLink :exec
UPDATE editions SET link_state = 'confirmed' WHERE id = $1;

-- name: DismissReviewItem :one
UPDATE review_items SET state = 'dismissed', resolution = '{"action": "ignore"}'::jsonb, resolved_by = $2, resolved_at = sqlc.arg(now)::timestamptz
WHERE id = $1 AND state = 'open' RETURNING *;

-- name: GetLastResolution :one
SELECT resolution FROM review_items
WHERE library_id = $1 AND kind = $2 AND subject_key = $3 AND state = 'resolved' AND resolution->>'action' IS NOT NULL
ORDER BY resolved_at DESC LIMIT 1;

-- name: HasResolvedAction :one
SELECT EXISTS (SELECT 1 FROM review_items WHERE library_id = $1 AND kind = $2 AND subject_key = $3
    AND state = 'resolved' AND resolution->>'action' = sqlc.arg(action)::text);

-- name: ListAttentionItems :many
-- The questions a person can answer (ADR-0134); older online-match reviews are not among them, and neither are details
-- files that match no book (ADR-0138).
SELECT r.*, l.name AS library_name FROM review_items r JOIN libraries l ON l.id = r.library_id
WHERE r.state = 'open' AND r.kind IN ('move', 'grouping', 'ordering', 'association') AND r.library_id = ANY(sqlc.arg(library_ids)::uuid[])
    AND NOT (r.kind = 'association' AND r.candidates->>'sidecar' IS NOT NULL
      AND CASE WHEN jsonb_typeof(r.candidates->'recordings') = 'array' THEN jsonb_array_length(r.candidates->'recordings') ELSE 0 END = 0
      AND CASE WHEN jsonb_typeof(r.candidates->'editions') = 'array' THEN jsonb_array_length(r.candidates->'editions') ELSE 0 END = 0)
ORDER BY r.created_at, r.id LIMIT sqlc.arg(page_size)::int OFFSET sqlc.arg(page_offset)::int;

-- name: CountAttentionItems :one
SELECT count(*) FROM review_items
WHERE state = 'open' AND kind IN ('move', 'grouping', 'ordering', 'association') AND library_id = ANY(sqlc.arg(library_ids)::uuid[])
    AND NOT (kind = 'association' AND candidates->>'sidecar' IS NOT NULL
      AND CASE WHEN jsonb_typeof(candidates->'recordings') = 'array' THEN jsonb_array_length(candidates->'recordings') ELSE 0 END = 0
      AND CASE WHEN jsonb_typeof(candidates->'editions') = 'array' THEN jsonb_array_length(candidates->'editions') ELSE 0 END = 0);

-- name: AttentionBookByTitle :one
SELECT t.id AS title_id, t.title, t.authors,
    ARRAY(SELECT DISTINCT e.format FROM editions e WHERE e.title_id = t.id
          UNION SELECT 'audiobook' FROM active_recordings r WHERE r.title_id = t.id)::text[] AS formats,
    COALESCE((SELECT o.rel_path FROM editions e JOIN file_observations o ON o.file_id = e.file_id WHERE e.title_id = t.id ORDER BY o.rel_path LIMIT 1),
             (SELECT o.rel_path FROM active_recordings r JOIN recording_files rf ON rf.recording_id = r.id JOIN file_observations o ON o.file_id = rf.file_id
              WHERE r.title_id = t.id ORDER BY rf.sequence LIMIT 1), '')::text AS rel_path
FROM titles t WHERE t.id = $1;

-- name: AttentionRecording :one
SELECT r.title_id, t.title, t.authors,
    COALESCE((SELECT o.rel_path FROM recording_files rf JOIN file_observations o ON o.file_id = rf.file_id
              WHERE rf.recording_id = r.id ORDER BY rf.sequence LIMIT 1), '')::text AS rel_path
FROM active_recordings r JOIN titles t ON t.id = r.title_id WHERE r.id = $1 AND r.library_id = $2;

-- name: AttentionEdition :one
SELECT e.title_id, t.title, t.authors, e.format,
    COALESCE((SELECT o.rel_path FROM file_observations o WHERE o.file_id = e.file_id LIMIT 1), '')::text AS rel_path
FROM editions e JOIN titles t ON t.id = e.title_id WHERE e.id = $1 AND e.library_id = $2;

-- name: ListWatchRoots :many
-- The roots the folder watcher follows (ADR-0050 event hints). Podcast libraries are never scanned for books (ADR-0126).
SELECT c.library_id, c.root_path, c.follow_symlinks FROM library_config c
JOIN libraries l ON l.id = c.library_id AND l.content = 'books'
ORDER BY c.library_id;
