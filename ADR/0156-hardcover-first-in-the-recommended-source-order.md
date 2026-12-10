# ADR-0156: Put Hardcover first in the recommended source order and Goodreads last

Status: Accepted
Date: 2026-12-10
Decision owner: Repository owner
Amends: [ADR-0141](0141-recommended-source-order-per-field.md) (the recommended order per field), [ADR-0087](0087-hardcover-provider-search-cache-and-reviewed-autofill.md) (the fields Hardcover sets)

## Context

[ADR-0141](0141-recommended-source-order-per-field.md) ranked Goodreads first for genres and ratings and second, after
Hardcover, for most other fields. On 2026-12-09 Goodreads began refusing Litara's requests (a 403 from its firewall,
also seen from the owner's own computer), and [ADR-0151](0151-open-library-as-the-series-fallback.md) already replaced it
as the series fallback. Hardcover is the only source of full series lists, so series completion and upcoming books
([ADR-0150](0150-series-completion-new-and-upcoming-books.md)), series suggestions
([ADR-0155](0155-series-suggestions-from-matched-lists.md)) and Coming soon depend on it.

Before this change Hardcover set title, authors, description, series, series number and its own ID from both its ISBN
and text lookups, and publisher, published date, pages and ISBN only from an ISBN lookup. It did not set subtitle,
language, genres or ratings, though its API offers them (`books.subtitle`, `books.rating`, `books.ratings_count`,
`books.cached_tags`, `editions.language`, and `genres`, `rating`, `ratings_count`, `pages` and `release_date` in search
documents; [Hardcover books schema](https://docs.hardcover.app/api/graphql/schemas/books),
[editions schema](https://docs.hardcover.app/api/graphql/schemas/editions)).

## Decision

On 2026-12-09 (America/New_York) the owner asked, being "sick of Goodreads", that Hardcover be the default for every field
it can supply, and that the documentation and Litara itself say a Hardcover key is highly recommended to unlock all
functionality. This record implements that request:

- Hardcover also sets subtitle, language (ISBN lookups), genres (the `Genre` tags of `cached_tags`, or a search
  document's `genres`), public rating and rating count, and from text searches pages and published date. Search document
  fields of an unexpected type are skipped rather than failing the search.
- The recommended order per field becomes:

  | Field | Recommended order |
  | --- | --- |
  | Title, authors | Hardcover, Google Books, Audnexus, Open Library, Goodreads |
  | Subtitle | Hardcover, Google Books, Open Library |
  | Narrators | Audnexus |
  | Series | Hardcover, Audnexus, Goodreads |
  | Series number | Hardcover, Goodreads |
  | Publisher, published, pages, description | Hardcover, Google Books, Open Library, Goodreads |
  | Language, ISBN, genres, public rating, rating count | Hardcover, Google Books, Goodreads |
  | Open Library, Google Books, Hardcover IDs | that source only |
  | Tags, age rating | none |

- Goodreads stays available, last wherever it can set a field, and off until an administrator turns it on.
- Setup and Admin, Setup, Metadata list Hardcover first and Goodreads last, so sources turned on during setup start in
  that order, and show a note that Hardcover is highly recommended while it is off. The setup documentation says the same.

## Alternatives

- Remove Goodreads from the recommended orders: not chosen, because a rule that names no sources then could never use it
  even when it works; last place means it only fills what nothing else set.
- Keep Goodreads first for genres and ratings: not chosen, because it is blocked and the owner asked for Hardcover.

## Consequences

- Only rules that name no sources change. Saved rules naming sources and each server's saved source order are unchanged,
  so no migration is needed. Existing books change only when a later scan or Auto-fill applies new values under the
  field's mode.
- Hardcover genres are its readers' tags, ordered by how often they were applied, and its ratings come from its own
  (smaller) readership, so they can differ from what Goodreads showed.
- Hardcover's language name is mapped to a code with the same table as Goodreads'; a name the table lacks is left out.

## Verification

Covered by tests in this change: Hardcover leads every recommended order it appears in and Goodreads is last; a rule
naming no sources takes Hardcover's publisher first; an ISBN lookup maps subtitle, language, genres, rating and count;
a text search maps genres, rating, count, pages and published, and skips values of an unexpected type; setup shows the
recommendation until Hardcover is turned on. Not tested: a lookup against the live Hardcover API with the new query
fields.

## Open questions

None within this record's scope.
