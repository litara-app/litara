-- Reading progress on covers (ADR-0176).

-- name: GetProgressBarDefault :one
SELECT COALESCE((SELECT combined FROM progress_bar_settings WHERE singleton), 'ahead')::text AS combined;

-- name: SetProgressBarDefault :exec
INSERT INTO progress_bar_settings (singleton, combined, updated_by) VALUES (true, sqlc.arg(combined), sqlc.arg(updated_by))
ON CONFLICT (singleton) DO UPDATE SET combined = EXCLUDED.combined, updated_by = EXCLUDED.updated_by, updated_at = now();

-- name: GetUserProgressBar :one
SELECT COALESCE((SELECT combined FROM user_progress_bar WHERE user_id = sqlc.arg(user_id)), '')::text AS combined;

-- name: SetUserProgressBar :exec
INSERT INTO user_progress_bar (user_id, combined) VALUES (sqlc.arg(user_id), sqlc.arg(combined))
ON CONFLICT (user_id) DO UPDATE SET combined = EXCLUDED.combined, updated_at = now();

-- name: ClearUserProgressBar :exec
DELETE FROM user_progress_bar WHERE user_id = sqlc.arg(user_id);

-- name: TitlesProgress :many
-- Where one person is in each title, as fractions (-1 when there is none) with when each was reached. Ebook: the end
-- of the latest reading session. Audiobook: the saved place in the most recently played recording over its length,
-- else the end of the latest listening session. Paper: the page reached over the copy's page count.
SELECT t.id::uuid AS title_id,
    title_reading_status(sqlc.arg(user_id), t.id)::text AS status,
    COALESCE(e.fraction, -1)::float8 AS ebook, COALESCE(e.at, 'epoch')::timestamptz AS ebook_at,
    COALESCE(a.fraction, -1)::float8 AS audio, COALESCE(a.at, 'epoch')::timestamptz AS audio_at,
    COALESCE(p.fraction, -1)::float8 AS paper, COALESCE(p.at, 'epoch')::timestamptz AS paper_at
FROM unnest(sqlc.arg(title_ids)::uuid[]) AS t(id)
LEFT JOIN LATERAL (
    SELECT s.end_fraction::float8 AS fraction, s.ended_at AS at FROM reading_sessions s JOIN editions ed ON ed.id = s.edition_id
    WHERE s.user_id = sqlc.arg(user_id) AND ed.title_id = t.id AND s.end_fraction IS NOT NULL
    ORDER BY s.ended_at DESC LIMIT 1) e ON true
LEFT JOIN LATERAL (
    SELECT x.fraction, x.at FROM (
        -- The saved offset is within one file: add the lengths of the files before it, over all the files' length.
        SELECT LEAST((ps.offset_ms + d.before)::float8 / d.total, 1) AS fraction, ps.received_at AS at, 0 AS pref
        FROM position_state ps JOIN recordings r ON r.id = ps.recording_id
        JOIN recording_files rf ON rf.recording_id = r.id AND rf.file_id = ps.file_id
        CROSS JOIN LATERAL (
            SELECT COALESCE(sum(fv.duration_ms) FILTER (WHERE b.sequence < rf.sequence), 0) AS before, CASE WHEN count(*) = count(fv.duration_ms) THEN sum(fv.duration_ms) END AS total
            FROM recording_files b JOIN file_versions fv ON fv.file_id = b.file_id AND fv.current WHERE b.recording_id = r.id) d
        WHERE ps.user_id = sqlc.arg(user_id) AND r.title_id = t.id AND ps.offset_ms IS NOT NULL AND d.total > 0 AND ps.received_at IS NOT NULL
        UNION ALL
        SELECT s.end_fraction::float8, s.ended_at, 1 FROM listening_sessions s JOIN recordings r ON r.id = s.recording_id
        WHERE s.user_id = sqlc.arg(user_id) AND r.title_id = t.id AND s.end_fraction IS NOT NULL
    ) x ORDER BY x.pref, x.at DESC LIMIT 1) a ON true
LEFT JOIN LATERAL (
    SELECT LEAST(s.page::float8 / c.page_count, 1) AS fraction, s.changed_at AS at FROM paper_reading_state s JOIN physical_copies c ON c.id = s.copy_id
    WHERE s.user_id = sqlc.arg(user_id) AND c.title_id = t.id AND c.removed_at IS NULL AND s.status = 'reading'
      AND s.page IS NOT NULL AND c.page_count > 0 AND s.changed_at IS NOT NULL
    ORDER BY s.changed_at DESC LIMIT 1) p ON true;
