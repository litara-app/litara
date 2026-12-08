# ADR-0145: Library stats entries open the filtered library

Status: Accepted
Date: 2026-12-08
Decision owner: Repository owner

## Context

[ADR-0125](0125-library-stats.md) added a library stats page with charts of genres, formats, publication decades, page
counts and a publication-year timeline. The charts only showed counts: there was no way to see which titles a count
was made of. The library list already takes a filter tree in its URL ([ADR-0085](0085-stackable-filter-groups.md)) with
format, publication year and page-count rules, but no rule could test genres: the `tag` field reads `tags`, not the
`genres` the chart counts.

## Decision

On 2026-12-08 the owner wrote "It would be nice if you could click on some of these chart entries and it would bring
you to a filtered list showing all of the books matching that filter. Like formats or publication decade or timeline,
or genres."

- **Every chart entry with titles links to the library list**, filtered by one rule that finds the titles the entry
  counts.
- **A `genre` filter field** joins the filter catalogue so the genre chart can link. It reads the same values the chart
  counts, and the web and Android filter builders offer it as "Genre".

The owner did not decide the following. They are choices made while building, for the owner to check:

- The rules: a genre is `genre is <name>`, a format `format is <format>` (audiobooks `audio`, paper copies `paper`), a
  decade `published between 1990 and 1999`, a year `published is 1994`, a page band `pages between 200 and 299`
  (`under 100` is 1 to 99, `1000 or more` is `pages at least 1000`).
- The library opens with its filter panel showing the rule, sorted by title as usual, so the rule can be changed or
  removed there.
- The whole row of a ledger bar and the whole spine of the shelf are the link; the name takes a quiet foil underline
  when pointed at. In the almanac, a year cell and a decade label with titles are links for the mouse; they are outside
  the tab order because the grid is a picture, and its table view links each year for keyboards and screen readers.
- Years and decades with no titles, and the "left out" notes, do not link.
- "Paper" is added to the format choices of the web and Android filter builders, which lacked it though the server
  accepted it.

## Alternatives

- A filter carried in the stats response for each entry. Not chosen: the entries map onto the existing rules directly,
  and the server test checks each rule against the counts.
- Opening a separate results page under Stats. Not chosen: the library list already shows, sorts and refines a
  filtered set, and its URL can be shared.

## Consequences

The filter catalogue gains `genre`, an additive request enum value ([ADR-0082](0082-api-compatibility-policy-and-enforcement.md)).
There is no schema change: the field's expression reads the genre metadata through the existing
`effective_title_field` and `effective_edition_field` functions. A smart shelf may now hold a genre rule.

## Verification

- Server test with a real PostgreSQL: each entry's rule finds as many titles as the entry counts (genres, formats,
  decade, year, page bands, titles without a genre).
- Web unit tests: each chart's entries, the almanac's years and decades and the table view carry the right filter.
- The Android test that the app's filter fields match the server's and the web's.
- Checked in Chromium against the real server with a mocked stats response: hover states in the Reading Room theme, and a format and a genre link opening the library with the rule shown as applied. The clean theme, Firefox and Safari were not looked at.

## Open questions

None within this record's scope.
