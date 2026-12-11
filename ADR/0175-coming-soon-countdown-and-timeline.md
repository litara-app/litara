# ADR-0175: Coming soon leads with a countdown and a timeline by month

Status: Accepted
Date: 2026-12-11
Decision owner: Repository owner
Amends: [ADR-0150](0150-series-completion-new-and-upcoming-books.md) point 7 (how the Coming soon page looks)

## Context

The Coming soon page (ADR-0150 point 7) showed each new or announced book as a small dashed tile with a faded cover and a "New · 13 Oct" or "Coming 12 Jan" plate, grouped under month headings. With a handful of books it left most of the page empty, and nothing said which book was next or how far off it was. On 2026-12-10 the owner asked for a redesign: "We need to redesign the look of coming soon books. Like we can get a little fancy here, give me some options."

Three mockups were shown in Reading Room light and dark and in Clean (project files `coming-soon/`): A, a countdown hero and a timeline by month; B, a shelf of recent books and a calendar wall of the next six months; C, large feature cards with a blurred cover backdrop and a calendar-leaf date.

## Decision

On 2026-12-11 the owner chose **A, countdown hero and timeline**. They then asked whether *Every author* looks the same; it does (point 4).

1. **Next to arrive.** A framed panel leads the page with the soonest coming book that has a known day (otherwise the first coming one): a large cover, its title, series and author, the number of days to go with the date, and its source tag. Beside it, *The months ahead* shows a bar for each of the next seven months, this month first, sized by how many books are announced in it, with how many are announced and which comes after it. Nothing is shown there when no book is coming.
2. **Timeline.** Below, books are grouped by month on a vertical line, each month as a node (month and year) on the line. Books already out come first, one node per month, filled; a red *Today* mark then separates them from coming books. A year known only by year follows that year's months, and undated books come last under *Later*.
3. **Book cards.** Each book is a framed card: the cover in full colour (not faded like a series gap, since nothing on this page is in the libraries yet), title, series place and author links, "Out 13 Oct" or "Coming 12 Jan" with how far off it is in days, and the source tag linking to the book's page. A book without a cover shows its title and author on a plain dashed board.
4. **Every author.** Same layout; books from a followed author or series carry a small *Following* mark.
5. **Themes.** Reading Room uses brass, IM Fell kickers, corner brackets and the cover spine shading (off when the reader turns the spine off, or limits it to books without a cover). Clean uses bookcloth blue and no ornament. On a phone the timeline line moves to the left edge with month labels above each group.
6. No API change: the page uses the existing `/releases` items.

## Alternatives

- **B, new shelf and calendar wall:** gives a year-at-a-glance view, but most months are empty for a reader following a few authors.
- **C, feature cards:** the most decorative, but each card is large, so a long *Every author* list gets very long.
- **Keep the tiles:** consistent with series gaps, but the page stays sparse and shows no countdown.

## Consequences

- Days are counted in the reader's own time zone from today's date; a book with only a month or a year gets no day count.
- `MissingMemberTile` is no longer used on this page; series pages keep it.

## Verification

- `apps/web/src/pages/coming/coming.test.tsx` covers grouping by month with books out first, the day words, the next book, the months-ahead counts, the Today mark, the hero countdown and the *Following* mark on *Every author* only.
- Screenshots of the built page in Reading Room light and dark, Clean light and dark, and on a phone are in the PR.

## Open questions

- Point 4's *Following* mark on *Every author* was added while building A and told to the owner, but not separately chosen; keep or drop it in review.
