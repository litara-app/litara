# ADR-0173: Offer every series Hardcover lists when its metadata is pulled

Status: Accepted
Date: 2026-12-10
Decision owner: Repository owner
Amends: [ADR-0168](0168-hardcover-rating-and-featured-series.md) (Hardcover fills only its featured series) and [ADR-0164](0164-a-book-in-more-than-one-series.md) (how further series are filed)

## Context

On 2026-12-10 the owner asked: "Also does hardcover return multiple series? Since we allow multiple series pull from hardcover should we allow multiple series pull from hardcover as well?"

Hardcover does. Its `book_series` relation is a list, one row per series the book is in, each with `position`, `featured`, `compilation` and `details` (hardcover-docs `schema.graphql`, type `book_series`). A book record also has `featured_book_series`; a search hit has `series_names`, `featured_series` and `featured_series_position`, so a search hit gives a number only for its featured series.

Since [ADR-0168](0168-hardcover-rating-and-featured-series.md), Litara fills a book's series name and number from Hardcover's featured series and drops the rest. [ADR-0164](0164-a-book-in-more-than-one-series.md) lets an administrator file a title under further series ("Also in", `title_also_in`), but only from matched series lists.

## Decision

On 2026-12-10 the owner was asked whether metadata scans should also file Hardcover's other series automatically, and chose **only when I review (as built)**.

1. **Every series.** A Hardcover result lists every series Hardcover puts the book in, the featured one first, then the others in Hardcover's order, each once, with its number when Hardcover gives one (at most 20). The featured series still fills `series_name` and `series_index` exactly as in ADR-0168; nothing about the main series changes.
2. **API.** Provider search candidates (`ProviderCandidate.series`) and a proposed Auto-fill (`AutoFillResult.series`) carry that list as `{name, number?}` (additive). Other providers send none.
3. **Search online.** When the chosen result lists series besides the one the book will have as its main series (the offered one if *Use* is chosen for Series, otherwise the stored one), the review shows them under *Also in* as toggles. Series the book is not already filed under at that number start picked. Applying saves the fields first, then files each picked series with `PUT /titles/{titleId}/also-in`. Applying works with only series picked.
4. **Auto-fill.** The waiting draft shows the same *Also in* toggles, filed when the draft is saved.
5. **Not automatic** (the owner's choice). A metadata scan, and Auto-fill without review, still file no further series: as in ADR-0164, nothing is filed under a further series until an administrator picks it.
6. **No main series.** A book with no main series cannot be filed under further ones (ADR-0164), so the list is shown but cannot be picked until it has one. When Hardcover features none of several series, none fills the main series, as before.

## Alternatives

- **File every series automatically on any Hardcover pull, scans included:** least clicking, but a scan would file series nobody looked at, against ADR-0164's rule.
- **Store further series as an ordinary metadata field with sources and precedence:** would let scans and field rules handle it, but `title_also_in` is per title and not per source; it needs a migration and a new field across server, web and Android.
- **Keep only the featured series (ADR-0168 as is):** the other series could only arrive through matched series lists.

## Consequences

- One Hardcover lookup can now file a book under all its series in one apply.
- Text-search results give no number for series other than the featured one, so those are filed without a number; an ISBN match gives every number.
- Nothing is stored about which provider suggested a further series (as for other values, see ADR-0168).
- Book drop matching and adding a paper book receive the list but do not use it.

## Verification

- Completed: `TestHardcoverListsEverySeries` checks the list for an ISBN lookup (featured first and listed once, numbers, a blank name skipped) and a text search (only the featured series numbered; no featured series lists all and fills none).
- Completed: web tests check the *Also in* toggles in Search online (already filed series start unpicked, choosing Keep for Series offers Hardcover's main series as a further one, apply saves fields before filing) and in the Auto-fill draft.
- Completed: the OpenAPI baseline records the two additive properties; contract parity passes.
- Planned: the owner looks up *1633* with Hardcover and files it under Assiti Shards and 1632 Universe beside its main series.

## Open questions

None within this record's scope.
