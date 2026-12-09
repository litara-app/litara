-- Online author and series data (ADR-0102 to ADR-0106).

-- name: DirectoryProviders :many
-- The providers enabled in any library the user is granted that holds a title of this author or series (ADR-0104).
SELECT DISTINCT p.provider::text AS provider
FROM titles t
CROSS JOIN LATERAL (SELECT DISTINCT h.library_id FROM title_holdings h WHERE h.title_id = t.id) held
JOIN user_library_grants g ON g.library_id = held.library_id AND g.user_id = sqlc.arg(user_id)
JOIN library_config lc ON lc.library_id = held.library_id AND lc.online_lookup
JOIN metadata_settings ms ON true
CROSS JOIN LATERAL unnest(ms.provider_order) AS p(provider)
WHERE CASE WHEN sqlc.arg(kind)::text = 'author' THEN EXISTS (SELECT 1 FROM unnest(t.authors) AS a(name) WHERE author_key(a.name) = sqlc.arg(name_key)::text)
           ELSE lower(t.series_name) = sqlc.arg(name_key)::text END
ORDER BY 1;

-- name: SeriesLookupBooks :many
-- A few of the user's books in a series, to find the series through: those with an ISBN first, then in reading order.
SELECT t.title, t.authors, COALESCE(isbn.value, '')::text AS isbn
FROM titles t
LEFT JOIN LATERAL (
  SELECT x.value FROM (
    SELECT NULLIF(effective_edition_field(e.id, 'isbn') #>> '{}', '') AS value
    FROM editions e JOIN user_library_grants g ON g.library_id = e.library_id AND g.user_id = sqlc.arg(user_id)
    WHERE e.title_id = t.id
    UNION ALL
    SELECT p.isbn FROM physical_copies p JOIN user_library_grants g ON g.library_id = p.library_id AND g.user_id = sqlc.arg(user_id)
    WHERE p.title_id = t.id AND p.removed_at IS NULL
  ) x ORDER BY x.value NULLS LAST LIMIT 1
) isbn ON true
WHERE lower(t.series_name) = sqlc.arg(name_key)::text
  AND (EXISTS (SELECT 1 FROM title_holdings h JOIN user_library_grants g ON g.library_id = h.library_id AND g.user_id = sqlc.arg(user_id) WHERE h.title_id = t.id))
ORDER BY (isbn.value IS NULL), t.series_index NULLS LAST, lower(t.title), t.id
LIMIT 4;

-- name: OwnedForSeries :many
-- Every title the user can see that could be a member of a series: those in it, and those by one of its authors, so a
-- book filed under no series, or another one, is still recognised as owned. author_keys are lowercased letters and digits.
SELECT t.id, t.title, t.authors, t.series_index, COALESCE(t.series_name, '')::text AS series_name,
  COALESCE(lower(t.series_name) = sqlc.arg(name_key)::text, false)::boolean AS in_series
FROM titles t
WHERE (lower(t.series_name) = sqlc.arg(name_key)::text
    OR EXISTS (SELECT 1 FROM unnest(t.authors) AS a(name)
               WHERE regexp_replace(lower(a.name), '[^[:alnum:]]', '', 'g') = ANY (sqlc.arg(author_keys)::text[])))
  AND (EXISTS (SELECT 1 FROM title_holdings h JOIN user_library_grants g ON g.library_id = h.library_id AND g.user_id = sqlc.arg(user_id) WHERE h.title_id = t.id));

-- name: GetSeriesMatch :one
SELECT provider, provider_ref, provider_name, url, checked_at FROM series_matches WHERE name_key = $1;

-- name: UpsertSeriesMatch :exec
INSERT INTO series_matches (name_key, provider, provider_ref, provider_name, url, matched_by) VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (name_key) DO UPDATE SET provider = EXCLUDED.provider, provider_ref = EXCLUDED.provider_ref,
  provider_name = EXCLUDED.provider_name, url = EXCLUDED.url, matched_by = EXCLUDED.matched_by, matched_at = now(),
  checked_at = now(), check_failures = 0;

-- name: DeleteSeriesMatch :exec
DELETE FROM series_matches WHERE name_key = $1;

-- name: DeleteSeriesMembers :exec
DELETE FROM series_members WHERE name_key = $1;

-- name: InsertSeriesMember :exec
-- A cover kept from before a refresh keeps its version, so browsers keep their copy.
INSERT INTO series_members (name_key, position, title, authors, released, url, cover_url, cover, cover_version)
VALUES ($1, $2, $3, $4, $5, $6, sqlc.arg(cover_url), sqlc.narg(cover),
  CASE WHEN sqlc.narg(cover)::bytea IS NULL THEN NULL ELSE COALESCE(sqlc.narg(cover_version)::uuid, gen_random_uuid()) END);

-- name: ListSeriesMemberCovers :many
-- The stored covers of a series with the address each came from, so a refresh downloads only new or changed ones.
SELECT position, cover_url, cover, cover_version FROM series_members WHERE name_key = $1 AND cover IS NOT NULL;

-- name: ScheduleSeriesCheck :exec
-- Records a successful check of a matched series and when it is due again (ADR-0150).
UPDATE series_matches SET checked_at = now(), next_check_at = now() + make_interval(secs => sqlc.arg(after_seconds)::double precision),
  check_failures = 0, completed = sqlc.arg(completed)
WHERE name_key = sqlc.arg(name_key);

-- name: DeferSeriesCheck :exec
-- Records a failed check: it is tried again later, a day further away for each failure in a row, up to a week.
UPDATE series_matches SET check_failures = check_failures + 1,
  next_check_at = now() + make_interval(days => LEAST(check_failures + 1, 7))
WHERE name_key = sqlc.arg(name_key);

-- name: DueSeriesChecks :many
-- Matched series whose check is due, oldest first.
SELECT name_key, provider, provider_ref FROM series_matches WHERE next_check_at <= now() ORDER BY next_check_at LIMIT sqlc.arg(max_rows);

-- name: SeriesProviderEnabled :one
-- Whether any library that holds a title of this series has online lookups on and lists the provider (ADR-0104), for
-- background checks that run for no one in particular.
SELECT EXISTS (
  SELECT 1 FROM titles t
  JOIN title_holdings h ON h.title_id = t.id
  JOIN library_config lc ON lc.library_id = h.library_id AND lc.online_lookup
  JOIN metadata_settings ms ON true
  WHERE lower(t.series_name) = sqlc.arg(name_key)::text AND sqlc.arg(provider)::text = ANY (ms.provider_order)
)::boolean AS enabled;

-- name: TakeSeriesCheckBudget :one
-- Counts one background provider call for today and returns how many have been made, this one included.
INSERT INTO series_refresh_budget (day, calls) VALUES (current_date, 1)
ON CONFLICT (day) DO UPDATE SET calls = series_refresh_budget.calls + 1
RETURNING calls;

-- name: PruneSeriesCheckBudget :exec
DELETE FROM series_refresh_budget WHERE day < current_date - 7;

-- name: ListSeriesMembers :many
SELECT position, title, authors, released, url, cover_version FROM series_members WHERE name_key = $1 ORDER BY position;

-- name: GetSeriesMemberCover :one
SELECT cover, cover_version FROM series_members WHERE name_key = $1 AND position = $2;

-- name: VisibleSeriesMembers :many
-- The provider's books of every matched series the user can see a title of, with the series' most common spelling
-- among those titles (ADR-0150).
WITH seen AS (
  SELECT lower(t.series_name) AS name_key, (mode() WITHIN GROUP (ORDER BY t.series_name))::text AS series_name
  FROM titles t
  WHERE t.series_name IS NOT NULL AND btrim(t.series_name) <> ''
    AND EXISTS (SELECT 1 FROM title_holdings h JOIN user_library_grants g ON g.library_id = h.library_id AND g.user_id = sqlc.arg(user_id) WHERE h.title_id = t.id)
  GROUP BY 1
)
SELECT m.name_key, s.series_name, m.position, m.title, m.authors, m.released, m.url, m.cover_version
FROM series_members m JOIN seen s ON s.name_key = m.name_key
ORDER BY m.name_key, m.position;

-- name: OwnedForAllSeries :many
-- Every title the user can see that could be a member of one of these series: those in them, and those by one of
-- their authors (as OwnedForSeries, for many series at once).
SELECT t.title, t.authors, t.series_index, COALESCE(lower(t.series_name), '')::text AS series_key
FROM titles t
WHERE (lower(t.series_name) = ANY (sqlc.arg(name_keys)::text[])
    OR EXISTS (SELECT 1 FROM unnest(t.authors) AS a(name)
               WHERE regexp_replace(lower(a.name), '[^[:alnum:]]', '', 'g') = ANY (sqlc.arg(author_keys)::text[])))
  AND (EXISTS (SELECT 1 FROM title_holdings h JOIN user_library_grants g ON g.library_id = h.library_id AND g.user_id = sqlc.arg(user_id) WHERE h.title_id = t.id));

-- name: TakeSeriesCheckBudgetN :one
-- Counts n background provider calls for today and returns how many have been made, these included.
INSERT INTO series_refresh_budget (day, calls) VALUES (current_date, sqlc.arg(n)::integer)
ON CONFLICT (day) DO UPDATE SET calls = series_refresh_budget.calls + sqlc.arg(n)::integer
RETURNING calls;

-- name: UnmatchedSeriesDue :many
-- Series held in a library with online lookups on that are not matched and are due a lookup: never tried, or tried
-- and due again. Dismissed ones are never due (ADR-0150).
SELECT (mode() WITHIN GROUP (ORDER BY t.series_name))::text AS name, lower(t.series_name)::text AS name_key
FROM titles t
JOIN title_holdings h ON h.title_id = t.id
JOIN library_config lc ON lc.library_id = h.library_id AND lc.online_lookup
WHERE t.series_name IS NOT NULL AND btrim(t.series_name) <> ''
  AND NOT EXISTS (SELECT 1 FROM series_matches m WHERE m.name_key = lower(t.series_name))
  AND NOT EXISTS (SELECT 1 FROM series_match_attempts a WHERE a.name_key = lower(t.series_name)
                  AND (a.outcome = 'dismissed' OR a.next_attempt_at > now()))
GROUP BY lower(t.series_name)
ORDER BY lower(t.series_name)
LIMIT sqlc.arg(max_rows);

-- name: SeriesProvidersAnywhere :many
-- The providers, in the configured order, enabled in any library with online lookups on that holds a title of this
-- series: for background lookups that run for no one in particular.
SELECT p.provider::text AS provider
FROM metadata_settings ms CROSS JOIN LATERAL unnest(ms.provider_order) WITH ORDINALITY AS p(provider, ord)
WHERE EXISTS (SELECT 1 FROM titles t JOIN title_holdings h ON h.title_id = t.id
              JOIN library_config lc ON lc.library_id = h.library_id AND lc.online_lookup
              WHERE lower(t.series_name) = sqlc.arg(name_key)::text)
ORDER BY p.ord;

-- name: SeriesLookupBooksAny :many
-- As SeriesLookupBooks, over every library: a few books of the series, those with an ISBN first.
SELECT t.title, t.authors, COALESCE(isbn.value, '')::text AS isbn
FROM titles t
LEFT JOIN LATERAL (
  SELECT x.value FROM (
    SELECT NULLIF(effective_edition_field(e.id, 'isbn') #>> '{}', '') AS value FROM editions e WHERE e.title_id = t.id
    UNION ALL
    SELECT p.isbn FROM physical_copies p WHERE p.title_id = t.id AND p.removed_at IS NULL
  ) x ORDER BY x.value NULLS LAST LIMIT 1
) isbn ON true
WHERE lower(t.series_name) = sqlc.arg(name_key)::text AND EXISTS (SELECT 1 FROM title_holdings h WHERE h.title_id = t.id)
ORDER BY (isbn.value IS NULL), t.series_index NULLS LAST, lower(t.title), t.id
LIMIT 4;

-- name: CountSeriesBooks :one
SELECT count(*)::bigint FROM titles t
WHERE lower(t.series_name) = sqlc.arg(name_key)::text AND EXISTS (SELECT 1 FROM title_holdings h WHERE h.title_id = t.id);

-- name: RecordMatchAttempt :exec
INSERT INTO series_match_attempts (name_key, name, outcome, reason, candidates, attempted_at, next_attempt_at)
VALUES (sqlc.arg(name_key), sqlc.arg(name), sqlc.arg(outcome), sqlc.arg(reason), sqlc.arg(candidates), now(),
        now() + make_interval(days => sqlc.arg(retry_days)::integer))
ON CONFLICT (name_key) DO UPDATE SET name = EXCLUDED.name, outcome = EXCLUDED.outcome, reason = EXCLUDED.reason,
  candidates = EXCLUDED.candidates, attempted_at = now(), next_attempt_at = EXCLUDED.next_attempt_at;

-- name: ClearMatchAttempt :exec
DELETE FROM series_match_attempts WHERE name_key = $1;

-- name: SeriesToConfirm :many
-- Series an automatic lookup could not settle, among those the user can see (ADR-0150).
SELECT a.name_key, a.name, a.reason, a.candidates, a.attempted_at
FROM series_match_attempts a
WHERE a.outcome = 'confirm'
  AND NOT EXISTS (SELECT 1 FROM series_matches m WHERE m.name_key = a.name_key)
  AND EXISTS (SELECT 1 FROM titles t JOIN title_holdings h ON h.title_id = t.id
              JOIN user_library_grants g ON g.library_id = h.library_id AND g.user_id = sqlc.arg(user_id)
              WHERE lower(t.series_name) = a.name_key)
ORDER BY lower(a.name);
