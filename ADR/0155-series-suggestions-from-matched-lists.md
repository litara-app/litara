# ADR-0155: Series suggestions from matched series lists

Status: Accepted
Date: 2026-12-09
Decision owner: Repository owner
Amends: [ADR-0150](0150-series-completion-new-and-upcoming-books.md) (member lists, until now display information only, may also be offered as suggestions for the catalog)
Amended by: [ADR-0164](0164-a-book-in-more-than-one-series.md) (2026-12-10): other matched series are also suggested as further series, with a preview.

## Context

On 2026-12-09 the owner noticed that "1632" by Eric Flint showed "Series: None" on its details page, while "1635: The Papal Stakes" showed Ring of Fire, and asked: "If we have series information are we adding it to the details page? I feel like we should be adding it if we have it". The live server showed why: the 1632 file carries a series number (1) but no series name, and Litara looks nothing up online unless someone asks ([ADR-0133](0133-metadata-administration-and-full-scan-field-rules.md)). A plain online fetch would not have helped much either: Hardcover files 1632 under "Ring of Fire Main Line Novels", while the owner's files say "Ring of Fire", so the books would split into two series.

Litara often already knows the answer. Once a series is matched ([ADR-0103](0103-series-data-and-missing-books.md), [ADR-0150](0150-series-completion-new-and-upcoming-books.md)), `series_members` holds the provider's numbered list. The owner's Ring of Fire is matched to Hardcover's "1632 Universe/Ring of Fire", which lists 1632 as Book 1.

The owner then asked how conflicts are handled: his files number "1636: The Kremlin Games" as Ring of Fire #1 and "1635: The Papal Stakes" as #2, while the matched list has them at 18 and 13, and both also appeared as missing "ghost" tiles. The file number always wins today, and nothing changes it. The ghosts came from the file titles "1635: The Papal Stakes-eARC" and "1636: The Kremlin Games-ARC": the advance-copy marker stopped the title comparison from recognising the books the list names.

## Decision

On 2026-12-09 the owner chose, from three options, "Suggest on details, you confirm": Litara shows what a matched list says, and nothing changes until someone clicks.

1. **Series suggestion.** When a title has no series and a matched series' list names it (same title, a shared author), administrators see "Hardcover lists this in <provider series> as Book N" with an "Add to <series>" button under the title's details. The series is offered under the spelling the library already uses (Ring of Fire), not the provider's name, so the book joins the books already filed there. If several matched series list it, each is offered.
2. **Number suggestion.** When a title is filed under a matched series and the list gives it another number (or it has none), administrators see "Hardcover lists this as Book N" with "Use N", on the title's details and under its tile in the series' reading order. A list that names one title at two positions suggests nothing for it.
3. **Saving is an ordinary edit.** The button saves the series and number as a person's edit on each of the title's ebook editions and audiobook recordings (or the title, for a paper-only book), through the existing metadata edit API. A rescan keeps it, and it can be reset or locked like any edit ([ADR-0097](0097-metadata-field-locks.md)).
4. **Never over a person's choice.** A series name or number that a person locked or deliberately cleared is never suggested. Nothing is suggested without a matched series, and nothing is written automatically.
5. **Advance copies.** When titles are compared (owned or missing books, follows, series lookups), a trailing advance-copy marker after a dash, underscore or bracket, such as "-eARC", "-ARC", "(Advance Reader Copy)" or "(Uncorrected Proof)", is ignored. Stored titles are not changed. A title that merely ends in the word "Arc" is left alone.

The suggestion lines are shown to administrators only, since only they can edit metadata. The two read endpoints are additive (`GET /titles/{titleId}/series-suggestions`, `GET /series/number-suggestions?name=`) and open to anyone who can see the title or series ([ADR-0082](0082-api-compatibility-policy-and-enforcement.md)).

## Alternatives

- **Fill automatically from matched lists** (recommended in the thread): no clicks, but a wrong match or an umbrella list (such as "1632 Universe", which numbers 38 books across the universe) would quietly renumber books. Not chosen.
- **Only when fetching metadata**: map a provider series to the library's matched name during an online fetch. Nothing automatic, but most books are never fetched, so 1632 would still show None. Not chosen.
- Strip any trailing word after a dash: catches more variants, but would merge different books. Only named advance-copy markers are ignored.

## Consequences

- A book the library files without a series, or under another number, gets a one-click fix wherever a matched list knows better, and the library's series names stay consistent.
- Umbrella lists produce unusual numbers (13, 18); because each is confirmed by a person, the owner decides per book.
- A title with several ebook editions and no recording keeps its displayed series until a single edition is left, as with any edit today; the edit is still stored on every edition.
- Every details page view by an administrator makes one extra small database query.

## Verification

- Completed: `TestSeriesSuggestions` (server integration) checks a series suggestion for an unfiled book under the library's spelling, a number suggestion for a differing number, none for an agreeing number, that suggestions change nothing, that a locked number is not suggested, and that an "-eARC" copy is not listed as missing.
- Completed: `TestSameTitleIgnoresPunctuationAndSubtitles` covers ARC, eARC and uncorrected-proof markers and keeps "Noah's Arc" and different books apart.
- Completed: web tests check that an administrator's Add saves the series and number as an edit, and that readers see no suggestion.
- Planned: the owner checks 1632, Papal Stakes and Kremlin Games on his server.

## Open questions

None within this record's scope.
