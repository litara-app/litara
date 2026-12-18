-- Author merges that rewrite the books (ADR-0186, amending ADR-0144).

-- name: AuthorTitlesToMove :many
-- The titles the user can see that list this author (its own names or names merged into it), with their authors after
-- the merge. A NULL user means every title (the one-time fix of merges made before ADR-0186).
SELECT t.id, t.title, t.authors, t.series_name, t.series_index,
       author_names_replace(t.authors, sqlc.arg(name_key)::text, sqlc.arg(into_name)::text)::text[] AS new_authors
FROM titles t
WHERE EXISTS (SELECT 1 FROM unnest(t.authors) AS a(name)
              WHERE author_match_key(a.name) = sqlc.arg(name_key)::text OR author_key(a.name) = sqlc.arg(name_key)::text)
  AND (sqlc.narg(user_id)::uuid IS NULL
       OR EXISTS (SELECT 1 FROM title_holdings h JOIN user_library_grants g ON g.library_id = h.library_id AND g.user_id = sqlc.narg(user_id)::uuid WHERE h.title_id = t.id))
ORDER BY t.id
FOR UPDATE OF t;

-- name: AuthorNamesReplace :one
SELECT author_names_replace(sqlc.arg(names)::text[], sqlc.arg(name_key)::text, sqlc.arg(into_name)::text)::text[];

-- name: AuthorsFieldLocked :one
-- Whether any file of the title has its authors locked (ADR-0097): a merge leaves such a title alone.
SELECT (EXISTS (SELECT 1 FROM metadata_values WHERE subject_kind = 'title' AND subject_id = sqlc.arg(title_id) AND field = 'authors' AND locked)
     OR EXISTS (SELECT 1 FROM edition_metadata_values v JOIN editions e ON e.id = v.edition_id
                WHERE e.title_id = sqlc.arg(title_id) AND v.field = 'authors' AND v.locked))::boolean;

-- name: SetTitleAuthorsEdit :exec
INSERT INTO metadata_values (subject_kind, subject_id, field, source, value, protected_clear)
VALUES ('title', sqlc.arg(title_id), 'authors', 'user', to_jsonb(sqlc.arg(names)::text[]), false)
ON CONFLICT (subject_kind, subject_id, field, source) DO UPDATE SET value = EXCLUDED.value, protected_clear = false, updated_at = now();

-- name: SetEditionAuthorsEdit :exec
INSERT INTO edition_metadata_values (edition_id, field, source, value, protected_clear)
VALUES (sqlc.arg(edition_id), 'authors', 'user', to_jsonb(sqlc.arg(names)::text[]), false)
ON CONFLICT (edition_id, field, source) DO UPDATE SET value = EXCLUDED.value, protected_clear = false, updated_at = now();

-- name: SetTitleAuthors :exec
UPDATE titles SET authors = sqlc.arg(authors)::text[] WHERE id = sqlc.arg(id);

-- name: MoveAuthorFollows :exec
-- Follows of the merged author become follows of the author it was merged into, unless the user already has one.
INSERT INTO follows (user_id, kind, name_key, name, following, changed_at)
SELECT f.user_id, 'author', sqlc.arg(target_key)::text, sqlc.arg(target_name)::text, f.following, f.changed_at
FROM follows f WHERE f.kind = 'author' AND f.name_key = sqlc.arg(source_key)::text
ON CONFLICT (user_id, kind, name_key) DO NOTHING;

-- name: InsertAuthorAliasNamed :exec
INSERT INTO author_aliases (alias_key, alias_name, target_key, target_name, merged_by) VALUES ($1, $2, $3, $4, $5);

-- name: RetargetAuthorAliasesNamed :exec
-- Aliases of an author being merged move to the new target and its spelling, so no alias points at another alias.
UPDATE author_aliases SET target_key = sqlc.arg(target_key), target_name = sqlc.arg(target_name)::text WHERE target_key = sqlc.arg(old_key);

-- name: AuthorAliasesToRewrite :many
-- Merges made before ADR-0186 whose books have not been rewritten yet.
SELECT alias_key, alias_name, target_key FROM author_aliases WHERE target_name IS NULL ORDER BY merged_at, alias_key;

-- name: AuthorTargetName :one
-- The spelling the directory shows for an author across every title (AuthorDirectoryName without a user).
WITH names AS (
  SELECT author_name_form(n.name) AS form, author_match_key(n.name) AS match_key
  FROM titles t CROSS JOIN LATERAL unnest(t.authors) AS n(name)
  WHERE btrim(n.name) <> '' AND author_key(n.name) = sqlc.arg(name_key)::text
)
SELECT COALESCE(mode() WITHIN GROUP (ORDER BY form) FILTER (WHERE match_key = sqlc.arg(name_key)::text), mode() WITHIN GROUP (ORDER BY form), '')::text AS name
FROM names;

-- name: SetAuthorAliasTargetName :exec
UPDATE author_aliases SET target_name = sqlc.arg(target_name)::text WHERE alias_key = sqlc.arg(alias_key);
