-- Saved author and series details (ADR-0102 to ADR-0105).

-- name: DirectoryName :one
-- The most common spelling of an author or series among the titles the user can see. No row when they see none, which
-- is also who may read or edit its details.
SELECT n.name::text AS name, lower(n.name)::text AS name_key
FROM titles t
CROSS JOIN LATERAL unnest(CASE WHEN sqlc.arg(kind)::text = 'author' THEN t.authors ELSE ARRAY[t.series_name] END) AS n(name)
WHERE lower(n.name) = lower(sqlc.arg(name)::text) AND btrim(n.name) <> ''
  AND (EXISTS (SELECT 1 FROM title_holdings h JOIN user_library_grants g ON g.library_id = h.library_id AND g.user_id = sqlc.arg(user_id) WHERE h.title_id = t.id))
GROUP BY n.name
ORDER BY count(*) DESC, n.name
LIMIT 1;

-- name: AuthorDirectoryName :one
-- The author a name belongs to (ADR-0144) among the titles the user can see, with the spelling the directory shows and
-- the key its details are saved under. No row when they see none of its books.
WITH names AS (
  SELECT n.name, author_name_form(n.name) AS form, author_match_key(n.name) AS match_key, author_key(n.name) AS name_key
  FROM titles t CROSS JOIN LATERAL unnest(t.authors) AS n(name)
  WHERE btrim(n.name) <> '' AND author_key(n.name) = author_key(sqlc.arg(name)::text)
    AND (EXISTS (SELECT 1 FROM title_holdings h JOIN user_library_grants g ON g.library_id = h.library_id AND g.user_id = sqlc.arg(user_id) WHERE h.title_id = t.id))
)
SELECT COALESCE(mode() WITHIN GROUP (ORDER BY form) FILTER (WHERE match_key = name_key), mode() WITHIN GROUP (ORDER BY form))::text AS name,
       name_key::text AS name_key
FROM names GROUP BY name_key;

-- name: AuthorKeys :many
-- Every author the user can see, for suggesting duplicates (ADR-0144).
SELECT n.name_key::text AS name_key,
       COALESCE(mode() WITHIN GROUP (ORDER BY n.form) FILTER (WHERE n.match_key = n.name_key), mode() WITHIN GROUP (ORDER BY n.form))::text AS name,
       count(DISTINCT n.id)::bigint AS titles
FROM (
  SELECT t.id, author_name_form(a.name) AS form, author_match_key(a.name) AS match_key, author_key(a.name) AS name_key
  FROM titles t CROSS JOIN LATERAL unnest(t.authors) AS a(name)
  WHERE btrim(a.name) <> ''
    AND (EXISTS (SELECT 1 FROM title_holdings h JOIN user_library_grants g ON g.library_id = h.library_id AND g.user_id = sqlc.arg(user_id) WHERE h.title_id = t.id))
) n
GROUP BY n.name_key;

-- name: AuthorMatchKey :one
SELECT author_match_key(sqlc.arg(name)::text)::text;

-- name: GetAuthorAlias :one
SELECT alias_key, alias_name, target_key FROM author_aliases WHERE alias_key = $1;

-- name: ListAuthorAliases :many
SELECT alias_key, alias_name FROM author_aliases WHERE target_key = $1 ORDER BY lower(alias_name), alias_key;

-- name: InsertAuthorAlias :exec
INSERT INTO author_aliases (alias_key, alias_name, target_key, merged_by) VALUES ($1, $2, $3, $4);

-- name: RetargetAuthorAliases :exec
-- Aliases of an author being merged move to the new target, so no alias points at another alias.
UPDATE author_aliases SET target_key = sqlc.arg(target_key) WHERE target_key = sqlc.arg(old_key);

-- name: DeleteAuthorAlias :execrows
DELETE FROM author_aliases WHERE alias_key = $1;

-- name: CopyMissingAuthorValues :exec
-- A merge copies the saved details the target lacks (ADR-0144).
INSERT INTO directory_values (kind, name_key, field, value, locked, provider, provider_url, updated_by)
SELECT 'author', sqlc.arg(target_key)::text, v.field, v.value, v.locked, v.provider, v.provider_url, sqlc.arg(updated_by)
FROM directory_values v WHERE v.kind = 'author' AND v.name_key = sqlc.arg(source_key)::text
ON CONFLICT (kind, name_key, field) DO NOTHING;

-- name: CopyMissingAuthorPhoto :exec
INSERT INTO author_photos (name_key, source, image, locked, provider, provider_url, updated_by)
SELECT sqlc.arg(target_key)::text, p.source, p.image, p.locked, p.provider, p.provider_url, sqlc.arg(updated_by)
FROM author_photos p WHERE p.name_key = sqlc.arg(source_key)::text
ON CONFLICT (name_key) DO NOTHING;

-- name: GuessLastName :one
SELECT guess_last_name(sqlc.arg(name)::text)::text;

-- name: EnsureDirectoryEntry :exec
INSERT INTO directory_entries (kind, name_key) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: LockDirectoryEntry :one
SELECT revision FROM directory_entries WHERE kind = $1 AND name_key = $2 FOR UPDATE;

-- name: GetDirectoryRevision :one
SELECT COALESCE((SELECT revision FROM directory_entries WHERE kind = $1 AND name_key = $2), 0)::bigint;

-- name: BumpDirectoryEntry :exec
UPDATE directory_entries SET revision = revision + 1 WHERE kind = $1 AND name_key = $2;

-- name: ListDirectoryValues :many
SELECT field, value, locked, provider, provider_url FROM directory_values WHERE kind = $1 AND name_key = $2;

-- name: UpsertDirectoryValue :exec
INSERT INTO directory_values (kind, name_key, field, value, updated_by, provider, provider_url) VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (kind, name_key, field) DO UPDATE SET value = EXCLUDED.value, updated_by = EXCLUDED.updated_by,
  provider = EXCLUDED.provider, provider_url = EXCLUDED.provider_url, updated_at = now();

-- name: SetDirectoryValueLock :exec
UPDATE directory_values SET locked = $4, updated_at = now() WHERE kind = $1 AND name_key = $2 AND field = $3;

-- name: DeleteDirectoryValue :exec
DELETE FROM directory_values WHERE kind = $1 AND name_key = $2 AND field = $3;

-- name: GetAuthorPhoto :one
SELECT source, image, locked, version FROM author_photos WHERE name_key = $1;

-- name: GetAuthorPhotoMeta :one
SELECT source, locked, version, provider, provider_url FROM author_photos WHERE name_key = $1;

-- name: UpsertAuthorPhoto :exec
INSERT INTO author_photos (name_key, source, image, updated_by, provider, provider_url) VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (name_key) DO UPDATE
SET source = EXCLUDED.source, image = EXCLUDED.image, updated_by = EXCLUDED.updated_by,
  provider = EXCLUDED.provider, provider_url = EXCLUDED.provider_url, version = gen_random_uuid(), updated_at = now();

-- name: SetAuthorPhotoLock :exec
UPDATE author_photos SET locked = $2, updated_at = now() WHERE name_key = $1;

-- name: DeleteAuthorPhoto :exec
DELETE FROM author_photos WHERE name_key = $1;
