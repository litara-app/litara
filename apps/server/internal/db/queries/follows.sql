-- Follows, author releases and release-day notices (ADR-0150 points 7 and 8).

-- name: StartedNames :many
-- The authors and series of titles the user can see and has started or finished: these are followed without a choice.
-- Author keys are author_key (ADR-0144); series keys are lowercased names.
WITH started AS (
  SELECT t.authors, t.series_name FROM titles t
  WHERE EXISTS (SELECT 1 FROM title_holdings h JOIN user_library_grants g ON g.library_id = h.library_id AND g.user_id = sqlc.arg(user_id) WHERE h.title_id = t.id)
    AND (EXISTS (SELECT 1 FROM edition_position_state s JOIN editions e ON e.id = s.edition_id WHERE s.user_id = sqlc.arg(user_id) AND e.title_id = t.id AND s.captured_at IS NOT NULL)
      OR EXISTS (SELECT 1 FROM edition_completion_state c JOIN editions e ON e.id = c.edition_id WHERE c.user_id = sqlc.arg(user_id) AND e.title_id = t.id AND c.finished)
      OR EXISTS (SELECT 1 FROM position_state s JOIN recordings r ON r.id = s.recording_id WHERE s.user_id = sqlc.arg(user_id) AND r.title_id = t.id AND s.captured_at IS NOT NULL)
      OR EXISTS (SELECT 1 FROM completion_state c JOIN recordings r ON r.id = c.recording_id WHERE c.user_id = sqlc.arg(user_id) AND r.title_id = t.id AND c.finished)
      OR EXISTS (SELECT 1 FROM paper_reading_state s JOIN physical_copies p ON p.id = s.copy_id WHERE s.user_id = sqlc.arg(user_id) AND p.title_id = t.id AND s.status IN ('reading', 'finished'))
      OR EXISTS (SELECT 1 FROM title_personal p WHERE p.user_id = sqlc.arg(user_id) AND p.title_id = t.id AND (p.started_at IS NOT NULL OR p.finished_at IS NOT NULL)))
)
SELECT 'author'::text AS kind, author_key(a.name)::text AS name_key,
       COALESCE(min(author_name_form(a.name)) FILTER (WHERE author_match_key(a.name) = author_key(a.name)), min(author_name_form(a.name)))::text AS name
FROM started s CROSS JOIN LATERAL unnest(s.authors) AS a(name)
WHERE btrim(a.name) <> ''
GROUP BY 2
UNION ALL
SELECT 'series'::text, lower(s.series_name)::text, (mode() WITHIN GROUP (ORDER BY s.series_name))::text
FROM started s
WHERE s.series_name IS NOT NULL AND btrim(s.series_name) <> ''
GROUP BY 2;

-- name: ListFollowChoices :many
SELECT kind, name_key, name, following FROM follows WHERE user_id = $1 ORDER BY kind, lower(name);

-- name: SetFollow :exec
INSERT INTO follows (user_id, kind, name_key, name, following) VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (user_id, kind, name_key) DO UPDATE SET name = EXCLUDED.name, following = EXCLUDED.following, changed_at = now();

-- name: ClearFollow :exec
DELETE FROM follows WHERE user_id = $1 AND kind = $2 AND name_key = $3;

-- name: ActiveUsers :many
SELECT id FROM users WHERE active ORDER BY created_at, id;

-- name: VisibleAuthorKeys :many
-- The author_key of every author with a title the user can see.
SELECT DISTINCT author_key(a.name)::text AS name_key
FROM titles t CROSS JOIN LATERAL unnest(t.authors) AS a(name)
WHERE btrim(a.name) <> ''
  AND EXISTS (SELECT 1 FROM title_holdings h JOIN user_library_grants g ON g.library_id = h.library_id AND g.user_id = sqlc.arg(user_id) WHERE h.title_id = t.id);

-- name: ReleaseProviderEnabled :one
-- Whether any library with online lookups on exists while the provider is in the configured order: author releases
-- are asked for no one in particular.
SELECT EXISTS (
  SELECT 1 FROM library_config lc JOIN metadata_settings ms ON true
  WHERE lc.online_lookup AND sqlc.arg(provider)::text = ANY (ms.provider_order)
)::boolean AS enabled;

-- name: SyncAuthorReleaseChecks :exec
-- Adds every author held in a library with online lookups on, due at once.
INSERT INTO author_release_checks (author_key, name)
SELECT author_key(a.name),
       COALESCE(min(author_name_form(a.name)) FILTER (WHERE author_match_key(a.name) = author_key(a.name)), min(author_name_form(a.name)))
FROM titles t
CROSS JOIN LATERAL unnest(t.authors) AS a(name)
WHERE btrim(a.name) <> ''
  AND EXISTS (SELECT 1 FROM title_holdings h JOIN library_config lc ON lc.library_id = h.library_id AND lc.online_lookup WHERE h.title_id = t.id)
GROUP BY 1
ON CONFLICT (author_key) DO NOTHING;

-- name: DueAuthorReleaseChecks :many
SELECT author_key, name FROM author_release_checks
WHERE next_check_at <= now()
ORDER BY checked_at NULLS FIRST, next_check_at, author_key
LIMIT sqlc.arg(n);

-- name: ScheduleAuthorReleaseCheck :exec
UPDATE author_release_checks
SET checked_at = now(), next_check_at = now() + make_interval(secs => sqlc.arg(after_seconds)::double precision), failures = 0
WHERE author_key = sqlc.arg(author_key);

-- name: DeferAuthorReleaseCheck :exec
-- A failed check is tried again a day later, longer after each failure, at most a week.
UPDATE author_release_checks
SET failures = failures + 1, next_check_at = now() + make_interval(days => least(failures + 1, 7))
WHERE author_key = $1;

-- name: ListAuthorReleaseCovers :many
SELECT provider, book_id, cover_url, cover, cover_version FROM author_releases WHERE author_key = $1 AND cover IS NOT NULL;

-- name: DeleteAuthorReleases :exec
DELETE FROM author_releases WHERE author_key = $1;

-- name: InsertAuthorRelease :exec
INSERT INTO author_releases (author_key, provider, book_id, title, authors, released, url, series_name, series_position, cover_url, cover, cover_version)
VALUES (sqlc.arg(author_key), sqlc.arg(provider), sqlc.arg(book_id), sqlc.arg(title), sqlc.arg(authors), sqlc.arg(released), sqlc.arg(url),
        sqlc.arg(series_name), sqlc.arg(series_position), sqlc.arg(cover_url), sqlc.narg(cover)::bytea,
        CASE WHEN sqlc.narg(cover)::bytea IS NULL THEN NULL ELSE COALESCE(sqlc.narg(cover_version)::uuid, gen_random_uuid()) END)
ON CONFLICT (author_key, provider, book_id) DO NOTHING;

-- name: AuthorReleasesFor :many
-- The stored releases of these authors on or after a day (YYYY-MM-DD, compared as text).
SELECT author_key, provider, book_id, title, authors, released, url, series_name, series_position, cover_version
FROM author_releases
WHERE author_key = ANY (sqlc.arg(author_keys)::text[]) AND released >= sqlc.arg(since)::text
ORDER BY released, title, provider, book_id;

-- name: GetAuthorReleaseCover :one
-- A stored release cover, only for a user who can see a title of that author.
SELECT r.cover, r.cover_version FROM author_releases r
WHERE r.provider = sqlc.arg(provider) AND r.book_id = sqlc.arg(book_id) AND r.cover IS NOT NULL
  AND EXISTS (SELECT 1 FROM titles t CROSS JOIN LATERAL unnest(t.authors) AS a(name)
              WHERE author_key(a.name) = r.author_key
                AND EXISTS (SELECT 1 FROM title_holdings h JOIN user_library_grants g ON g.library_id = h.library_id AND g.user_id = sqlc.arg(user_id) WHERE h.title_id = t.id))
LIMIT 1;

-- name: MarkReleaseNotice :execrows
INSERT INTO release_notices (user_id, book_key) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: PruneReleaseNotices :exec
DELETE FROM release_notices WHERE sent_at < now() - interval '400 days';
