-- Series and series-number suggestions from matched series lists (ADR-0155).

-- name: SuggestionTitle :one
-- A title the user can see, with whether a person has locked or deliberately cleared its series name or number on the
-- title or on any of its ebook editions. Such a field is never suggested.
SELECT t.id, t.title, t.authors, t.series_name, t.series_index,
  (EXISTS (SELECT 1 FROM metadata_values v WHERE v.subject_kind = 'title' AND v.subject_id = t.id AND v.field = 'series_name'
            AND v.source = 'user' AND (v.locked OR v.protected_clear))
  OR EXISTS (SELECT 1 FROM edition_metadata_values ev JOIN editions e ON e.id = ev.edition_id
            WHERE e.title_id = t.id AND ev.field = 'series_name' AND ev.source = 'user' AND (ev.locked OR ev.protected_clear)))::boolean AS series_held,
  (EXISTS (SELECT 1 FROM metadata_values v WHERE v.subject_kind = 'title' AND v.subject_id = t.id AND v.field = 'series_index'
            AND v.source = 'user' AND (v.locked OR v.protected_clear))
  OR EXISTS (SELECT 1 FROM edition_metadata_values ev JOIN editions e ON e.id = ev.edition_id
            WHERE e.title_id = t.id AND ev.field = 'series_index' AND ev.source = 'user' AND (ev.locked OR ev.protected_clear)))::boolean AS index_held
FROM titles t
WHERE t.id = sqlc.arg(title_id)
  AND EXISTS (SELECT 1 FROM title_holdings h JOIN user_library_grants g ON g.library_id = h.library_id AND g.user_id = sqlc.arg(user_id)
              WHERE h.title_id = t.id);

-- name: MatchedMembersByAuthor :many
-- Members of matched series credited to one of the authors. author_keys are lowercased letters and digits.
SELECT m.name_key, m.position, m.title, m.authors, s.provider, s.provider_name
FROM series_members m JOIN series_matches s ON s.name_key = m.name_key
WHERE EXISTS (SELECT 1 FROM unnest(m.authors) AS a(name)
              WHERE regexp_replace(lower(a.name), '[^[:alnum:]]', '', 'g') = ANY (sqlc.arg(author_keys)::text[]))
ORDER BY m.name_key, m.position;

-- name: SeriesTitlesForSuggestions :many
-- The titles filed under a series that the user can see, with whether their number is locked or deliberately cleared.
SELECT t.id, t.title, t.authors, t.series_index,
  (EXISTS (SELECT 1 FROM metadata_values v WHERE v.subject_kind = 'title' AND v.subject_id = t.id AND v.field = 'series_index'
            AND v.source = 'user' AND (v.locked OR v.protected_clear))
  OR EXISTS (SELECT 1 FROM edition_metadata_values ev JOIN editions e ON e.id = ev.edition_id
            WHERE e.title_id = t.id AND ev.field = 'series_index' AND ev.source = 'user' AND (ev.locked OR ev.protected_clear)))::boolean AS index_held
FROM titles t
WHERE lower(t.series_name) = sqlc.arg(name_key)::text
  AND EXISTS (SELECT 1 FROM title_holdings h JOIN user_library_grants g ON g.library_id = h.library_id AND g.user_id = sqlc.arg(user_id)
              WHERE h.title_id = t.id)
ORDER BY t.series_index NULLS LAST, t.title;
