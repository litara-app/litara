# ADR-0182: One series for every file of a book

Status: Proposed
Date: 2026-12-14
Decision owner: Repository owner
Amends: [ADR-0164](0164-a-book-in-more-than-one-series.md) (a book in more than one series)

## Context

On 2026-12-14 the owner opened "Children of Memory", which has an EPUB and an audiobook. The title page said "The Children of Time Novels #3 · also in Children of Time #3", but the Metadata tab's Series and Series number said "Not set". The owner wrote: "So this is an incorrect series (The children of time novels, should be Children of Time). But the series in metadata doesn't show anything?"

Code observations:

- The Metadata tab edits one file at a time. An ebook edition's values move the title's series only while it is the title's only file (`propagate` in `reading/editionadmin.go`); an audiobook's series is stored on the title and always moves it (`metadata.applyTitleQ`). So the EPUB tab showed the EPUB's own (empty) series while the title showed the audiobook's, and a series typed on the EPUB tab would not have changed the title at all.
- When the owner then set the audiobook's series to "Children of Time", the title page read "Children of Time #3 · also in Children of Time #3": the further series stayed stored after it became the main series. [ADR-0164](0164-a-book-in-more-than-one-series.md) refuses adding the main series as a further one, but nothing removed one that became main later.

## Decision

Recommended, not yet accepted:

1. **A series is the book's.** When a title has more than one file, saving Series or Series number on any file's Metadata tab saves it on every ebook edition and audiobook recording of the title, the same way an accepted series suggestion already does ([ADR-0155](0155-series-suggestions-from-matched-lists.md)). Locking and resetting stay per file.
2. **Say where the book's series comes from.** With more than one file, the Series section of each file's tab says what the book is listed under when this file says something else or nothing ("The book is listed under The Children of Time Novels #3, from another of its files; this file names no series."), and that a series saved there goes to every file.
3. **A main series is never also a further one.** Whenever a title's main series is written, a further series with the same name is removed. Migration 00018 removes the ones already stored.

## Alternatives

- **A separate book-level Series panel above the file tabs.** Clearer about what belongs to the book, but it duplicates rows the file tabs already have and still needs the file tabs to explain their own value.
- **Keep per-file series and only explain the difference.** Leaves the trap that a series typed on an ebook tab of a shared title changes nothing the owner can see.

## Consequences

- One edit fixes the series a book shows, whichever file tab it is made on, and write-back writes the same series to every file.
- A title with several ebook editions and no audiobook still does not move its series from an edition save (only a sole edition does); the edits are stored on every edition, but the title keeps the series it was created with. Fixing that needs its own decision about which edition wins.
- Renaming a series across many books and merging two spellings of one series are not covered here; they are the owner's next question and need their own record.

## Verification

- Completed: web test `bookSeries.test.tsx` checks the note on the EPUB tab of a title with an EPUB and an audiobook, and that saving Series there writes it to the edition and the recording.
- Completed: server integration `TestTitleAlsoIn` checks that a further series that becomes the main series is no longer listed as a further one.
- Planned: the owner checks "Children of Memory" on his server after the upgrade (the duplicate "also in" is gone and the EPUB tab explains the series).

## Open questions

- Whether the owner accepts points 1 to 3 as recommended.
