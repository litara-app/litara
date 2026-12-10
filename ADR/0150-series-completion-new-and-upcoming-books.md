# ADR-0150: Series completion with new and upcoming books

Status: Accepted
Date: 2026-12-09
Decision owner: Repository owner
Amended by: [ADR-0151](0151-open-library-as-the-series-fallback.md) (2026-12-09): Open Library, not Goodreads, is the series fallback.; [ADR-0155](0155-series-suggestions-from-matched-lists.md) (2026-12-09): matched lists also suggest series and numbers for a person to confirm.; [ADR-0163](0163-a-book-in-more-than-one-series.md) (2026-12-10): further series besides the one the file names.
Amends: [ADR-0103](0103-series-data-and-missing-books.md), [ADR-0104](0104-author-and-series-page-defaults.md), [ADR-0115](0115-goodreads-through-its-graphql-endpoint.md)

## Context

On 2026-12-09 the owner asked: "As a reader I would like to know if my series is missing books. We need to figure out when/how we fetch that, and display "ghost" books in the reading order. I know we do this now with "Book 2 is not in your libraries" But I actually want to fetch cover/name. Also what if the missing ones are the new books that are out? Don't we want to know about that?" He then asked about "a release calendar for new book releases, specifically for authors you follow? Or maybe just all authors?"

What the code does today:

- A series shows titles and covers of missing books only after an administrator matches it by hand on its Edit tab ([ADR-0103](0103-series-data-and-missing-books.md)). `ApplySeries` stores the provider's numbered books with their covers; `MissingBooks` lists the released ones the viewer lacks.
- The stored list is never refreshed, so a book released or announced after the match never appears.
- Unreleased and undated books are dropped ([ADR-0104](0104-author-and-series-page-defaults.md) point 6).
- An unmatched series shows "Book N is not in your libraries" only for whole numbers between the first and last owned book ([ADR-0100](0100-author-and-series-directories.md)).
- There is no way to follow an author or series and no release calendar. The per-account notification history ([ADR-0089](0089-notification-system.md)) receives no book news.

Sources ([research](../research/author-series-sources.md)):

- **Hardcover** returns a series' main books with positions, release dates (future ones included), covers and completion in one request, and its books can be filtered by author. Free plan: 60 requests a minute, 5,000 a day. It needs the operator's token.
- **Open Library** has series members but thin coverage and few future dates; 1 request a second (3 with a contact).
- **Goodreads** ([ADR-0115](0115-goodreads-through-its-graphql-endpoint.md)) is used today for book metadata only and is barred from author and series pages. Its website has series pages listing main books, positions and expected publication dates. Whether its GraphQL endpoint answers a series query is not yet known: the endpoint has introspection turned off, and it answered `403 Forbidden` (WAF) to a request from a cloud host on 2026-12-09.
- Google Books and Audnexus adapters give no series lists.

Options were drawn on a [design canvas](https://claude.ai/artifact/8bWeh5oHEYWPSK5VNfQdZU).

## Decision

Chosen by the owner on 2026-12-09:

1. **Option A, faded covers.** Missing books appear in the reading order as today's greyed tile with cover, number and title. A plain tag reads "Not in your libraries"; a brass tag marks a new book ("New · 12 Nov") or a coming one ("Coming 4 Mar", or the year when only that is known). A coming book without a cover is a plain paper tile with its title. A summary line above the order counts what the viewer has, what is new and what is coming, and when the list was last checked.
2. **Goodreads is the default fallback** for series lists when the install has no Hardcover token. How it reads a series is open (below).

Recommended and accepted by the owner on 2026-12-09 ("Defaults for the rest look okay"):

3. **Automatic matching.** After a scan adds a series or a book to one, a background job looks the series up from its books, ISBN first. When two owned books, or the only owned book by ISBN, lead to the same provider series, the match is stored without review. Less certain results go on a "Series to confirm" list under Upkeep. A book may belong to several provider series (Hardcover lists "1635: The Eastern Front" in Ring of Fire Main Line Novels, Assiti Shards and 1632 Universe/Ring of Fire); on 2026-12-09 the owner chose that a book stays in the one series its file names, and automatic matching takes only the provider series whose name matches that series' name. No match by name, or several, goes to the confirm list. Showing a book's other series, and nesting sub-series under umbrella series, were offered and not chosen. Administrators can change or remove any match; a locked series is never changed. This replaces ADR-0103 point 1 (a person reviews every match).
4. **Scheduled refresh.** A daily River job refreshes a slice of matched series: ongoing ones every 7 days, those with a book due within 30 days every 2 days, completed ones every 90 days. Administrators get "Check for new books" on the series page. A cover is downloaded only for a new member or a changed cover URL and is stored locally as now.
5. **Request budget.** Background work waits at least 2 seconds between Hardcover calls and stops at 500 a day; Goodreads and Open Library keep their 1-a-second budgets. Failures back off to the next day.
6. **New and coming books are kept.** Members with a future date, and undated main books the provider lists, are stored and shown as coming. A book is "new" for 60 days after its release date. This replaces ADR-0104 point 6 for display; missing books still never create catalog records (ADR-0103 point 3).
7. **Follows and Coming soon.** Each reader automatically follows authors and series they have started or finished, and can follow or unfollow any author or series by hand. A Coming soon page lists new and upcoming books of followed authors and series by month, with a switch to show every author in the viewer's libraries. Author releases come from one batched provider query a day.
8. **Notices.** One notification per book on its release day for followed series and authors, plus a quiet brass "1 new" pill on series cards. No email.

## Alternatives

- Ghost styles B (bookplate slips) and C (owned books with gaps as spines and a list below) were shown and not chosen.
- Keep manual matching only: no wrong automatic matches, but most series never show titles or covers.
- Fetch on page view: always fresh, but slow pages and unbounded provider use.
- Releases for every author by default: no setup, but noisy with anthologies and one-off authors, and many more provider calls.
- Open Library as the fallback: an official API, but thin series coverage and almost no future dates.

## Consequences

- New schema (follows, refresh schedule and state, unreleased members) needs new numbered migrations ([ADR-0148](0148-freeze-the-schema-baseline-and-ship-incremental-migrations.md)) and additive API changes ([ADR-0082](0082-api-compatibility-policy-and-enforcement.md)).
- Automatic matching can show wrong missing books; the confirm list and undo limit the damage.
- Provider release dates are community-entered and move. The UI shows a year when only that is known and credits the source.
- Goodreads is unofficial and can break or block requests (ADR-0115). Using it for series widens that exposure to background work.
- Android needs the same tile states to keep parity.

## Verification

Planned, none done: an owned book is never shown as missing, including under another edition or number; unreleased books show as coming and become new on their date; refresh adds a newly announced book without an administrator; background calls stay inside the budget; nothing is created in the catalog; only libraries the viewer can see count as owned (ADR-0013); a follow only affects that reader; a release-day notice is sent once.

## Open questions

- How Goodreads supplies a series list: a GraphQL series query if the endpoint has one (needs a test from a non-cloud address), or reading the public series page, which ADR-0115 rules out today.
- Whether Goodreads also serves author releases for the Coming soon page, or that page needs Hardcover.
