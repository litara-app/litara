-- +goose Up
-- A further series that has since become the title's main series is a duplicate ("Children of Time #3 · also in
-- Children of Time #3"). Saving a title's fields now drops it (ADR-0182); this removes the ones already stored.
DELETE FROM title_also_in a
USING titles t
WHERE t.id = a.title_id AND t.series_name IS NOT NULL AND a.series_key = lower(btrim(t.series_name));

-- +goose Down
SELECT 1;
