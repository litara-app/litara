-- A book's further series (ADR-0164).

-- name: ListTitleAlsoIn :many
SELECT series_name, series_index FROM title_also_in WHERE title_id = $1 ORDER BY series_key;

-- name: UpsertTitleAlsoIn :exec
INSERT INTO title_also_in (title_id, series_name, series_index, added_by) VALUES ($1, $2, $3, $4)
ON CONFLICT (title_id, series_key) DO UPDATE SET series_name = EXCLUDED.series_name, series_index = EXCLUDED.series_index,
  added_by = EXCLUDED.added_by, added_at = now();

-- name: DeleteTitleAlsoIn :execrows
DELETE FROM title_also_in WHERE title_id = $1 AND series_key = lower(sqlc.arg(series_name)::text);

-- name: SeriesAlsoIn :many
-- The titles the user can see that are also in a series, with their number there.
SELECT t.id, t.title, t.series_name AS main_series, a.series_index
FROM title_also_in a JOIN titles t ON t.id = a.title_id
WHERE a.series_key = sqlc.arg(name_key)::text
  AND EXISTS (SELECT 1 FROM title_holdings h JOIN user_library_grants g ON g.library_id = h.library_id AND g.user_id = sqlc.arg(user_id)
              WHERE h.title_id = t.id)
ORDER BY a.series_index NULLS LAST, t.title;
