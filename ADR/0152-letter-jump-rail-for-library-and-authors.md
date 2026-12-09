# ADR-0152: A letter jump rail on the right edge of the library and the authors

Status: Accepted
Date: 2026-12-09
Decision owner: Repository owner
Amends: [ADR-0084](0084-tanstack-virtual-for-long-lists.md) (how the library loads its pages), [ADR-0104](0104-author-and-series-page-defaults.md) point 2 (the authors' letters filter the list)

## Context

The Authors page has an A to Z row above the cards. Under [ADR-0104](0104-author-and-series-page-defaults.md) a letter filters the list to authors filed under it. The library (all titles) had no letters. On 2026-12-09 the owner asked whether a letter rail made sense for the library too, and that the authors' row stay in view while scrolling.

Observed before this change:

- The library loads 24 titles at a time as the reader scrolls (`useInfiniteQuery`, [ADR-0084](0084-tanstack-virtual-for-long-lists.md)). Reaching the 3,000th title means loading the 124 pages before it, and the scroll bar only covers what is loaded.
- The server sorts titles by `lower(title)`, so "The Hobbit" is under T and "A Memory Called Empire" under A. It sorts by author on the first author's name as written, usually the first name, while the Authors page files authors by last name ([ADR-0101](0101-authors-by-last-name.md)).

Two options were shown as screenshots in both themes: (A) the Authors row reused as a filter above the library, and (B) a thin A to Z rail down the right edge that jumps to the letter, with a large letter shown while scrolling.

## Decision

On 2026-12-09 the owner chose **B, the jump rail on the right edge**, for the library, with the sort fixes it came with. The same day the owner asked that the Authors rail **move to the right side as well, for consistency**: the Authors page uses the same rail, which now jumps to a letter instead of filtering (this replaces ADR-0104's "the letters filter the list").

1. **Where and when.** A narrow A to Z rail, with # for titles that start with anything else, stays at the right edge of the page while the list scrolls. On the library it shows only when the list is sorted by title, author or series, in either direction, and it follows the search, library, type and filters in force. Letters with nothing under them are greyed out and cannot be chosen. The letter of the topmost visible item is marked. While scrolling or using the rail, a large letter shows beside it.
2. **Jumping.** Choosing a letter scrolls to the first item filed under it. Dragging along the rail moves through the letters.
3. **Where each letter starts.** The server returns, with the first page of an alphabetical library list, the position of the first title under each letter in that exact list and order (an additive `letters` field, [ADR-0082](0082-api-compatibility-policy-and-enforcement.md)). The authors directory already returns its letters and counts per letter; the positions follow from the counts.
4. **Loading around any position.** The library cover grid and table size themselves to the whole list and load the pages around what is on screen, so a jump does not load everything before it, and the scroll bar covers the whole library. Not yet loaded places show as blank tiles or rows. The Authors page loads pages up to the letter, then scrolls to it.
5. **Sort fixes.** Sorting by title or series ignores a leading "The", "A" or "An" and leading quotes or brackets, so "The Hobbit" files under H. Sorting by author uses the first author's last name, the same name the Authors page uses (a saved correction, or the guess), then the full name. Letters come from the same keys, with accents removed (`directory_letter`).

## Alternatives

- (A) The Authors filter row above the library. Smaller, but filtering hides the books around the letter, and the library already has filters.
- A jump that keeps endless scroll and loads every page up to the letter. Simple, but slow for large libraries and the scroll bar still covers only what is loaded.
- Starting the list at the letter, with earlier titles loaded when scrolling up. Avoids loading earlier pages, but scrolling upward in a virtual grid jumps as rows are added above.

## Consequences

The rail sits over the right page margin, so pages that show it keep room for it. Title prev/next on a title page follows the same server order, so it also skips leading articles. Android and other API clients see the new title and author order; the API shape is unchanged apart from the new `letters` field. The authors directory keeps its `letter` filter parameter for API clients, although the web no longer uses it. Leading articles are English only.

## Verification

Planned: Go tests for the new title, series and author sort keys and for the letter positions with filters, search and descending order; web tests for the rail (disabled letters, jumping, the marked letter) and for loading around a position; screenshots in Reading Room and Clean, light and dark, including phone width.

## Open questions

- Whether articles in other languages ("Der", "Le", "El") are ignored too. Not decided; English only for now.
