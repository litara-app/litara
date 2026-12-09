# ADR-0151: Open Library as the series fallback

Status: Accepted
Date: 2026-12-09
Decision owner: Repository owner
Amends: [ADR-0150](0150-series-completion-new-and-upcoming-books.md) (point 2 and its open questions)

## Context

[ADR-0150](0150-series-completion-new-and-upcoming-books.md) point 2 made Goodreads the default fallback for series lists when the install has no Hardcover token, and left open how Goodreads would supply them. On 2026-12-09 a plain request to the Goodreads GraphQL endpoint from the owner's own computer got `403 WAFForbiddenException`, as requests from cloud hosts already did. Asked whether Goodreads lookups still work in Litara, the owner answered: "Naw goodreads is blocking us now". Litara does not get around a firewall (ADR-0115 relies on the endpoint answering ordinary requests).

Open Library already has an author and series adapter ([ADR-0102](0102-editable-lockable-author-data.md), [ADR-0103](0103-series-data-and-missing-books.md)). Series matching, scheduled checks and missing books ask providers in the people order, Hardcover first, and skip a provider that is not set up, so a library that lists Open Library already gets series lists from it when there is no Hardcover token.

## Decision

Chosen by the owner on 2026-12-09 ("Open Library fallback", from three options):

1. **Open Library is the fallback** for series lists, automatic matching and scheduled checks when Hardcover has no token or finds nothing. It replaces Goodreads in ADR-0150 point 2.
2. **Goodreads is not used for series.** ADR-0150's open question on how Goodreads would supply a series list is closed.
3. Author releases for the Coming soon page still come from Hardcover only; Open Library has no dependable future release dates. Without a Hardcover token, Coming soon shows only books from matched series.

## Alternatives

- **Hardcover only**: no fallback; without a token, series keep the "Book N is not in your libraries" gaps between owned numbers.
- **Keep Goodreads planned** and wait for its endpoint to answer again: nothing works in the meantime, and it may never answer.

## Consequences

- Open Library's series coverage is thin and it lists few future dates, so fewer series match, and fewer coming books show, than with Hardcover.
- Open Library must be in the provider order for it to be asked; the order is the administrator's (ADR-0133).
- The Goodreads book-metadata provider (ADR-0115) is blocked by the same firewall. What to do about it is outside this record.

## Verification

- Completed: an integration test matches a series automatically with only Open Library set up and listed (`TestSeriesAutoMatchOpenLibraryOnly`).
- Planned: with no Hardcover token and Open Library listed, a real series matches and its missing books show.

## Open questions

- Whether to remove Goodreads from the default provider order, or mark it unavailable, while its endpoint refuses requests.
