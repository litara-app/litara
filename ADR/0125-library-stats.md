# ADR-0125: Library stats

Status: Accepted
Date: 2026-12-02
Decision owner: Repository owner

## Context

[ADR-0098](0098-reading-stats-and-heatmap.md) and [ADR-0109](0109-audiobook-listening-sessions.md) give the Stats page the
account's own reading and listening. BookOrbit also has a page about the collection itself. Litara had none, though
`title_rows` already carries each visible title's formats, publication date and page count
([ADR-0085](0085-stackable-filter-groups.md)).

## Decision

On 2026-12-02 the owner wrote "implement a library stats page like bookorbit has with genre breakdowns, Formats
distribution, publication decade page count distribution, publication year timeline".

- **A library stats page** shows the collection with five charts: genre breakdown, formats distribution, publication
  decades, page-count distribution and a publication-year timeline.
- **The charts' look.** On 2026-12-02, offered three styles (book spines on a shelf, a gilt ledger, a decade-by-year
  almanac grid), the owner wrote "Lets do a mix of A/B/C". Genres are drawn as spines, the year timeline as the almanac
  grid, and formats, decades and page counts as the ledger. Still drawn with the UI kit's own markup; no chart library.
  For the clean theme the owner chose "Option 1" of four clean styles: soft rounded bars with the figure at the bar's end
  and the largest in full blue (genres included, without the shelf), and the almanac drawn as round dots.

The owner did not decide the following. They are choices made while building, for the owner to check:

- The five charts are read as five separate ones: decade and page count are not one combined chart.
- It counts what the signed-in account can see: titles with an ebook, comic, audiobook or paper copy in a library it
  has a grant on. It follows grants like the library list does, and is private to no one account in particular.
- Each chart counts titles, not files. A title with an EPUB and a PDF counts once under each format. Audiobooks count as
  "audio" and paper copies as "paper", as in the library filters.
- The year comes from the first four digits of the title's publication date, the same value the library shows. A
  title with no date, or no page count, or no genre, is left out of that chart and counted in a "not set" figure.
- Genres are the edition and title `genres` values, compared ignoring case. The chart shows the 20 most common and
  says how many more there are.
- Page counts fall in fixed bands (under 100, 100-199, 200-299, 300-399, 400-499, 500-699, 700-999, 1000 or more).
- It sits under Stats as a second page, `/stats/library`, reached from a link on the Stats page.
- Charts are drawn with the UI kit's own markup and tokens, with a table behind each for keyboard and screen-reader use.

## Alternatives

- One combined decade-by-page-count chart. Not chosen.
- A chart library. Not chosen: [ADR-0079](0079-ui-sdk-only-web-interface.md) allows UI SDK only, and these are plain bars.
- Folding the charts into the reading stats page. Not chosen: those are the account's own activity over a year; these
  describe the collection.

## Consequences

The API gains `GET /api/v1/stats/library`, an additive change ([ADR-0082](0082-api-compatibility-policy-and-enforcement.md)).
There is no schema change.

## Verification

- A server test with a real PostgreSQL of what counts, grants and bands.
- Web unit tests of the page; typecheck.
- Not verified at the time of writing: how the page looks in a browser.

## Open questions

None within this record's scope.
