# ADR-0162: Search online and Auto-fill for books held only on paper

Status: Accepted
Date: 2026-12-10
Decision owner: Repository owner
Amends: [ADR-0116](0116-physical-copy-records.md) (editing a paper-only title's details)

## Context

[ADR-0116](0116-physical-copy-records.md) stores a paper-only title's details as title values, edited through
`/admin/titles/{titleId}/metadata`. Ebook editions and audiobook recordings also have Search online and Auto-fill
([ADR-0049](0049-opt-in-metadata-providers.md), [ADR-0060](0060-provider-priority-and-identifier-match-review.md),
[ADR-0090](0090-auto-fill-from-a-single-title-and-author-match.md)); paper-only titles do not, because no route was ever
added for them. An ISBN lookup exists only while adding a paper book.

On 2026-12-10 the owner asked whether there was a reason paper books lack Search online and Auto-fill. No accepted
record excludes them. Asked to choose between adding both, adding Search online only, or leaving it, the owner chose
"Yes, add both".

## Decision

- `POST /admin/titles/{titleId}/metadata/provider-search` searches the enabled sources for a paper-only title, with the
  same request and the same `prepare`, `fresh` and `providers` options as an edition. It answers
  `PaperProviderSearchResults`.
- `POST /admin/titles/{titleId}/metadata/auto-fill` proposes values for the title's empty fields under the ADR-0060 and
  ADR-0090 rules. It only proposes (outcome `proposed`); nothing is stored until the person saves what they keep through
  the existing save route, based on the revision it returns.
- Both need an administrator with access to a library holding a copy, like the existing paper metadata routes. The
  library searched is the first such library. The query uses the stored title and authors, and the ISBN (and language for
  Auto-fill) of the first live copy in that library that has one.
- Candidates and proposals carry only the fields a paper-only title can edit: title, authors, series, series number,
  publisher, published and description. An ISBN stays on the copy.
- The web Edit tab of a paper-only title shows Search online and Auto-fill, with the same review as an ebook.

## Alternatives

- Search online only: not chosen.
- Leave it: paper books would keep hand editing and the add-time ISBN lookup only.
- Auto-fill that stores directly: not chosen, since the web always reviews first (ADR-0090) and a proposal is enough.

## Consequences

- Two additive `/api/v1` routes and one response type, recorded in the API baseline.
- A paper title whose copies have no ISBN is matched by title and author only, so Auto-fill needs the title-and-author
  setting to fill anything.
- Android does not get these buttons by this record.

## Verification

Completed before merge: server integration tests for both routes (search results limited to paper fields; Auto-fill
proposes only empty fields and stores nothing; refusal for a title with an ebook); web unit tests that the paper Edit tab
shows both buttons and calls the title routes; `go test ./...` for the API baseline; `tsc` and `vitest`.

## Open questions

None within this record's scope.
