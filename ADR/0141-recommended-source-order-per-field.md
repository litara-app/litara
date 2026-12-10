# ADR-0141: Use a recommended source order per field when a field rule names no sources

Status: Accepted
Date: 2026-12-08
Decision owner: Repository owner
Amends: [ADR-0133](0133-metadata-administration-and-full-scan-field-rules.md)
Amended by: [ADR-0156](0156-hardcover-first-in-the-recommended-source-order.md) (2026-12-10): Hardcover first for every field it sets, Goodreads last.

## Context

Under [ADR-0133](0133-metadata-administration-and-full-scan-field-rules.md) a field rule that names no sources tries
every source that is on, in the server's order. On 2026-12-07 the owner noticed this tries Hardcover first for fields it
is a poor source for, and asked for a default order per field that depends on which sources are on.

Code observations on 2026-12-08 (provider mappings in `apps/server/internal/metadata`), not runtime tests:

- Narrators come only from Audnexus. Hardcover and Goodreads never set them.
- Open Library sets publisher, date, pages, subtitle, description and its own ID only on an ISBN match.
- The Open Library, Google Books and Hardcover IDs come only from their own source.
- No online source sets tags or age rating.
- Subtitle comes from Google Books and, by ISBN, Open Library; language from Google Books and Goodreads.

## Decision

On 2026-12-07 (America/New_York) the owner reviewed a proposed order per field and chose "Recommended replaces server
order":

- Litara ships a recommended source order for each field, listing only sources that can set it:

  | Field | Recommended order |
  | --- | --- |
  | Title, authors | Hardcover, Goodreads, Google Books, Audnexus, Open Library |
  | Subtitle | Google Books, Open Library |
  | Narrators | Audnexus |
  | Series | Hardcover, Goodreads, Audnexus |
  | Series number | Hardcover, Goodreads |
  | Publisher, published | Google Books, Hardcover, Goodreads, Open Library |
  | Pages | Hardcover, Google Books, Goodreads, Open Library |
  | Language | Google Books, Goodreads |
  | ISBN | Google Books, Hardcover, Goodreads |
  | Description | Hardcover, Goodreads, Google Books, Open Library |
  | Genres | Goodreads, Google Books |
  | Public rating, rating count | Goodreads, Google Books |
  | Open Library, Google Books, Hardcover IDs | that source only |
  | Tags, age rating | none |

- A field rule (server-wide or a library's, [ADR-0139](0139-per-library-field-rule-overrides.md)) that names no sources
  uses that field's recommended order, keeping only the sources that are on. A rule that names sources is unchanged.
- The server order in Sources keeps its other uses (searching for a person and Auto-fill).

## Alternatives

- Keep the server order as the default and offer a button that copies the recommended order into rules: not chosen,
  because the order would not follow sources being turned on or off.
- Include Open Library subjects for genres: left out, because they are crowdsourced and noisy.

## Consequences

- The recommended orders are a judgment of data quality, not a measurement, and can be changed in a later release.
  A changed order affects only rules that name no sources.
- A field with no recommended source (tags, age rating) is never set by a scan unless its rule names a source.
- The API reports each rule's recommended order as an additional read-only property, which is additive under
  [ADR-0082](0082-api-compatibility-policy-and-enforcement.md).

## Verification

Planned and covered by tests in this change: a rule naming no sources follows the recommended order and skips sources
that are off; a source outside a field's recommended order is not tried for it; a rule naming sources is unchanged; the
web shows the recommended order for such fields. A real scan against live sources has not been run.

## Open questions

None within this record's scope.
