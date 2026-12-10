# ADR-0168: Hardcover's rating under the stars, and Hardcover's featured series

Status: Accepted
Date: 2026-12-10
Decision owner: Repository owner
Amends: [ADR-0081](0081-book-details-rating-review-and-dates.md) (what the title page shows beside the person's own rating) and [ADR-0087](0087-hardcover-provider-search-cache-and-reviewed-autofill.md) (which Hardcover series fills a book's series)

## Context

On 2026-12-10 the owner looked up *1633* with Hardcover and got no series, and saw the stored public rating as `4.060975609756097` in the metadata editor. He wrote: "Are we not pulling series information? I looked up 1633 in hardcover and it didn't seem to find series info? I think we need to get a hardcover logo and show hardcover ratings right below the stars, 4.060975609756097 <- Do we really need that precise of a rating? I would round up to 3 decimal places max, but show that under the stars (our rating) and on hover show the number of ratings."

Hardcover lists *1633* in several series (Ring of Fire Main Line Novels, Assiti Shards, 1632 Universe; see [ADR-0164](0164-a-book-in-more-than-one-series.md)). Litara filled series fields from Hardcover only when a book was in exactly one series, so a book in several got none. Hardcover marks one series per book as featured: the book record's `featured_book_series` and a search hit's `featured_series`, each with a position and a nested series. That is the series Hardcover's own book page shows.

The public rating and its count were stored per edition (`public_rating`, `public_rating_count`) but shown only in the metadata editor, at full precision. Litara does not record which provider a stored value came from.

## Decision

1. **Featured series.** A Hardcover result for a book in several series fills the series name and number from Hardcover's featured series. Without a featured series, a book in exactly one series still takes that one, and a book in several takes none, as before. This is the owner's request that Hardcover's series be pulled; choosing the featured series is how it is met, and the main series rule of ADR-0164 is unchanged.
2. **Rating under the stars.** The title page shows other readers' average rating on its own line under the person's stars, with at most three decimals (4.060975609756097 shows as 4.061; 4.5 as 4.5). Hovering or focusing it shows the number of ratings, for example "4.061 of 5 from 1,234 ratings on Hardcover".
3. **Hardcover's mark.** The line carries Hardcover's mark when the edition it comes from is linked to a Hardcover book (has a Hardcover id). Otherwise it shows "readers" in place of the mark. The mark is Hardcover's favicon from its MIT-licensed documentation repository, with its notice in the web app's third-party notices.
4. **API.** `GET /editions/{editionId}/details` gains `publicRating`, `publicRatingCount` and `hardcoverId` (additive).

## Alternatives

- **Pick the first listed series:** Hardcover does not promise an order, so it could pick a side series.
- **Record which provider each value came from:** would let the mark follow the actual source, but needs a migration and every write path to carry the provider, and existing values would stay unattributed. Not done here; see Open questions.
- **Show the rating in the Details panel:** the owner asked for it under the stars.

## Consequences

- Books already stored keep their series until they are looked up again (Search online, Auto-fill or a metadata scan). Searches are cached in memory for a while (ADR-0087), so a restart or the cache expiring may be needed first.
- Hardcover is first in the recommended source order for the public rating (ADR-0156), so a rating on an edition linked to Hardcover almost always came from Hardcover. If an administrator orders another source first, a rating from that source can still be shown with Hardcover's mark.
- Paper-only titles show no public rating; they have no edition details.

## Verification

- Completed: `TestHardcoverBookInSeveralSeriesTakesTheFeaturedOne` checks the featured series for an ISBN lookup and a text search, no series without a featured one, and that an unreadable featured series is skipped. Existing Hardcover tests still pass.
- Completed: `TestEditionDetailsFromProtectedEdits` (PostgreSQL integration) checks the three new details fields.
- Completed: web tests check the rounded rating, the hover text with the count, Hardcover's mark only for a linked edition, and nothing when there is no rating.
- Planned: the owner looks up *1633* again on his server and sees Ring of Fire Main Line Novels #2, and sees the rating under the stars.

## Open questions

- Whether to record each value's provider so the mark always follows the real source.
