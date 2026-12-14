# ADR-0185: Renaming and merging series

Status: Proposed
Date: 2026-12-14
Decision owner: Repository owner
Amends: [ADR-0164](0164-a-book-in-more-than-one-series.md) (a book in more than one series)

## Context

On 2026-12-14 the owner found "Children of Memory" listed under "The Children of Time Novels" while the rest of the series was "Children of Time", and wrote: "we need an elegant way to handle moving or renaming a series... need a way to manually 'merge' series that might be caused from a naming mismatch."

A series is a name on each title (`titles.series_name`, from the file or an edit), not a record of its own. Saved series details, the online match, follows and further series (`title_also_in`) are keyed by the lower-cased name. Authors already have merging ([ADR-0144](0144-author-name-normalization-and-merging.md)), which stores alias rows and leaves book metadata alone.

## Decision

The owner was shown three places with mockups (series Edit tab like author merging; selecting cards on the Series list; an Upkeep list of likely duplicates) and on 2026-12-14 chose **A: the series page's Edit tab**. The way a merge is stored was recommended in the same message and not objected to; it is recorded here as the recommendation (see Open questions).

1. **Where.** A series' Edit tab gains a Name section (Rename), Also listed as (names merged into it, each with Forget), Possible duplicates (series whose names differ only by case, punctuation, "&"/"and", a leading or trailing article, or filler words such as Series, Novels, Saga, Trilogy, Books, Cycle), and Merge into another series (search by name). Administrators only.
2. **A rename to a name the library already has is a merge**, and the confirmation says which.
3. **How books move.** Every title the administrator can see in the series gets the new name as a user edit on the title and on each ebook edition, with its number unchanged, so a rescan keeps it and write-back can put it in the files. A title whose series is locked on any file stays, and the result names it.
4. **What else moves.** Further series under the old name move to the new one; a further series equal to a title's main series is removed ([ADR-0183](0183-one-series-for-every-file-of-a-book.md)). Saved details and the online match the target lacks are taken from the old series; follows of the old series become follows of the new one.
5. **The old name is remembered** (`series_aliases`, migration 00019) when every book moved. A database trigger stores any title later given that name (a new scan, an edit, an import) under the series it was merged into. Forget removes the remembered name; books already moved stay.

## Alternatives

- **B, select cards on the Series list** and **C, an Upkeep list of every likely duplicate**: not chosen. C could reuse the duplicate finder later.
- **Alias rows only, like authors:** no book changes, but filters, sorting, OPDS, series pages and the Android app would all need to read through the alias, and the files would keep the old name.

## Consequences

- One action fixes a misnamed series everywhere it is shown, and the fix survives rescans.
- A merge cannot be undone in one step: the books' edits stay. Renaming back moves them again (and drops the remembered name being renamed to).
- Only titles the administrator can see are moved; a series that also exists in a library they cannot see keeps those books under the old name.
- Android shows the result (series names come from the server) but has no rename or merge screen.

## Verification

- Completed: `TestSeriesMergeAndRename` (server integration) checks duplicates (and that readers cannot list them), a merge under the library's spelling with the number kept, the edition edit, the further-series cleanup, a later book under the old name joining, Forget, refusal of the same name and of readers, a rename to a new name, and a locked title staying.
- Completed: `seriesname` unit test for the duplicate rule; web test for Merge here and Rename on the Edit tab.
- Planned: the owner merges "The Children of Time Novels" into "Children of Time" on his server.

## Open questions

- The place (point 1) is the owner's choice. Points 3 to 5 (rewrite as edits plus a remembered name) are the recommendation; the owner has not yet accepted them over author-style alias rows.
