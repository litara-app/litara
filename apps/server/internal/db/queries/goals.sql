-- name: GetReadingGoal :one
SELECT books, revision, changed_at FROM reading_goals WHERE user_id = $1 AND year = $2;

-- name: UpsertReadingGoal :exec
INSERT INTO reading_goals (user_id, year, books, revision, changed_at)
VALUES (sqlc.arg(user_id), sqlc.arg(year), sqlc.arg(books), sqlc.arg(revision), sqlc.arg(changed_at))
ON CONFLICT (user_id, year) DO UPDATE SET books = EXCLUDED.books, revision = EXCLUDED.revision, changed_at = EXCLUDED.changed_at;

-- name: CountBooksFinished :one
-- Distinct titles with a finish of any edition, recording or paper copy in the range (ADR-0124). A finish is taken
-- back when the next change to that same item, within the range, marks it unfinished.
SELECT count(DISTINCT f.title_id) FROM (
    SELECT h.title_id FROM edition_history h
    WHERE h.user_id = sqlc.arg(user_id) AND h.event = 'manual_finish'
      AND h.captured_at >= sqlc.arg(from_time) AND h.captured_at < sqlc.arg(to_time)
      AND NOT COALESCE((SELECT n.event = 'manual_unfinish' AND n.captured_at < sqlc.arg(to_time) FROM edition_history n
                        WHERE n.user_id = h.user_id AND n.edition_id = h.edition_id AND n.seq > h.seq ORDER BY n.seq LIMIT 1), false)
    UNION ALL
    SELECT h.title_id FROM completion_history h
    WHERE h.user_id = sqlc.arg(user_id) AND h.event IN ('manual_finish', 'natural_end')
      AND h.captured_at >= sqlc.arg(from_time) AND h.captured_at < sqlc.arg(to_time)
      AND NOT COALESCE((SELECT n.event = 'manual_unfinish' AND n.captured_at < sqlc.arg(to_time) FROM completion_history n
                        WHERE n.user_id = h.user_id AND n.recording_id = h.recording_id AND n.seq > h.seq ORDER BY n.seq LIMIT 1), false)
    UNION ALL
    SELECT h.title_id FROM paper_history h
    WHERE h.user_id = sqlc.arg(user_id) AND h.event = 'finished'
      AND h.captured_at >= sqlc.arg(from_time) AND h.captured_at < sqlc.arg(to_time)
      AND NOT COALESCE((SELECT n.event = 'unfinished' AND n.captured_at < sqlc.arg(to_time) FROM paper_history n
                        WHERE n.user_id = h.user_id AND n.copy_id = h.copy_id AND n.seq > h.seq ORDER BY n.seq LIMIT 1), false)
) f;
