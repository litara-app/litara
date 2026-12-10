# ADR-0164: A book in more than one series

Status: Accepted
Date: 2026-12-10
Decision owner: Repository owner
Amends: [ADR-0150](0150-series-completion-new-and-upcoming-books.md) (a book stays in the one series its file names) and [ADR-0155](0155-series-suggestions-from-matched-lists.md) (series suggestions)

## Context

[ADR-0155](0155-series-suggestions-from-matched-lists.md) made matched series lists suggest a series for a book with none. On the owner's server a book was then offered two series at once ("Hardcover lists this in Assiti Shards as Book 2" and "in 1632 Universe/Ring of Fire as Book 3"). On 2026-12-10 the owner asked: "Maybe I want to see the series before deciding on that? Can a book live in 2 different series? I feel like it should be able to, does that make sense?"

A title stores one series name and number on its row (`titles.series_name`, `titles.series_index`). Files carry one series too (Calibre's `calibre:series`, EPUB 3 `belongs-to-collection` as Litara reads it), and write-back, sorting, filters, OPDS and the Android app all read that one value. On 2026-12-09 the owner had chosen that a book stays in the one series its file names ([ADR-0150](0150-series-completion-new-and-upcoming-books.md) point 3).

The same day the owner also asked for series information at the top of the title's Details tab, near the stars.

## Decision

On 2026-12-10 the owner was shown three options with mockups (main series plus "Also in"; several equal series; one series with read-only links to others) and chose **A: Main series plus "Also in"**.

1. **One main series.** A title keeps its main series and number on its row: the one its file names, which write-back, sorting, filters, OPDS and Android keep using.
2. **Further series.** An administrator can file a title under further series, each with its own number. They are stored in Litara only (`title_also_in`, migration 00010) and never written to files. A series the library already names is stored under the library's spelling. A title with no main series is given one instead of a further one, and the main series cannot also be a further one.
3. **Where they show.** The title page shows "Ring of Fire #3 · also in Assiti Shards #2" under the author, with links. The Details panel has an "Also in" row with a remove button for administrators. A further series' page shows the book in its reading order at its number there, noting its main series, and counts it.
4. **Suggestions.** Besides [ADR-0155](0155-series-suggestions-from-matched-lists.md)'s suggestions, each other matched series whose list names a book that has a main series is suggested as a further series ("Hardcover also lists this in …"). Nothing is filed until an administrator clicks.
5. **Preview.** Every series suggestion has "See series": a drawer with the matched list in order, which books the library has, where this book would go, and the Add button.

The ADR-0150 rule is kept for the main series: automatic matching and the file still decide it. Only the person's further series are new.

## Alternatives

- **B, several equal series:** no main series. The file holds one, so write-back and series sorting would pick one without asking. Not chosen.
- **C, one series with read-only links:** no storage change, but the book would not appear on or count toward the other series' pages. Not chosen.

## Consequences

- A book can appear in the reading order of each series it belongs to, and its further series are kept across rescans.
- Library filters, sorting, the series directory's counts, OPDS, smart shelves and the Android app still use the main series only. A further series reaches its own page and the title page, not those.
- A series that exists only as a further series (no book has it as main) has no directory entry; suggestions only offer series the library already has.
- Removing a title removes its further series. Merging two titles keeps only the surviving title's.

## Verification

- Completed: `TestTitleAlsoIn` (server integration) checks the further-series suggestion with the matched list's number, the preview list with what the library has, that readers cannot file books, that the main series cannot be a further one, adding under the library's spelling, that the main series is unchanged, the series' list of further books, and removal.
- Completed: web tests check the series line at the top of the title page, the "Also in" row, the preview drawer and its Add, and a further book's place and note on the series page.
- Planned: the owner checks a Ring of Fire / Assiti Shards book on his server.

## Open questions

None within this record's scope. Including further series in filters, the series directory and Android would each need their own decision.
