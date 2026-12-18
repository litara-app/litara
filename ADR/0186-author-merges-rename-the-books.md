# ADR-0186: Author merges rename the books

Status: Accepted
Date: 2026-12-14
Decision owner: Repository owner
Amends: [ADR-0144](0144-author-name-normalization-and-merging.md) (author merging), [ADR-0185](0185-renaming-and-merging-series.md) (same model for authors)

## Context

[ADR-0144](0144-author-name-normalization-and-merging.md) stores an author merge as an alias and leaves book metadata alone; every place that matches authors reads through the alias (`author_key`). [ADR-0185](0185-renaming-and-merging-series.md) took the other approach for series: a merge rewrites each book's series as a user edit and remembers the old name, so books added later join.

On 2026-12-14 the owner asked whether the two should work the same way. The recommendation compared them: alias rows keep books matching their files and make undoing easy, but every consumer (filters, search, OPDS, Android, stats) must go through the lookup and the files keep the wrong name; rewriting means nothing else needs to know merges exist and write-back can fix the files, but undoing has to walk books back, and books often list several authors in a set order. The recommendation was to use rewrite-and-remember for both. The owner answered: "Yes plan and implement that."

## Decision

The owner chose, on 2026-12-14, **rewrite and remember for author merges**, the same model as series.

1. **A merge renames the books.** Every title the administrator can see that lists the merged author (any spelling with its key, or a name merged into it earlier) lists the target in the same position, as a user edit on the title and on each file whose effective authors name it. Other authors and their order stay. A name that would then appear twice keeps its first place. Titles whose authors are locked on any file are left alone.
2. **The old name is remembered** in `author_aliases`, which gains `target_name` (migration 00020). A trigger on `titles` stores any name later given to a title (scan, edit, import) under the author it was merged into, unless the title's authors are locked.
3. **Typed names still resolve.** `author_key` keeps reading the remembered names, so a saved filter, smart shelf, follow or URL that names the old author finds the merged one, and a locked book is still listed under it. Once books are renamed this lookup changes nothing for them; it is kept as a safety net rather than removed.
4. **Undo becomes Forget.** `POST /authors/unmerge` removes the remembered name: later books under it are no longer renamed, and locked books under it become their own author again. Books already renamed keep the new name. The wire contract is unchanged; the operation summary and the web wording say Forget.
5. **Follows move.** Follows of the merged author become follows of the target, unless the user already follows it.
6. **Earlier merges.** At startup the server renames, once, the books of every merge made before this change (aliases with no `target_name`), in the database only: files change only if written back. The spelling written is the one the directory shows for the target.

## Alternatives

- **Keep alias rows for authors only:** no change, but authors and series would behave differently, and book pages and files keep the merged spelling.
- **Drop the `author_key` read-through now:** simpler SQL, but saved filters, follows and links that name an old spelling would stop matching, and locked books would split off. Can be revisited later.
- **Rewrite and also undo by walking books back:** restores the old names, but must guess which books were renamed by the merge and which by later edits.

## Consequences

- A merge fixes the author name on book pages, in OPDS, on Android and, after write-back, in the files.
- A merge cannot be undone in one step; a renamed book's author is changed back by editing it.
- Only titles the administrator can see are renamed; others keep their spelling and are still grouped through the remembered name.
- The first start after the update rewrites books of earlier merges and logs how many.

## Verification

- Completed: `TestAuthorNormalizationAndMerging` (server integration) checks that a merge renames the title and an edit on each file, chains through an earlier merge, Forget leaves renamed books and lets a later import stand alone, co-authors keep their order with no duplicate, a later import under a merged name is stored under the target, and a locked book keeps its spelling but stays grouped.
- Completed: `TestRewriteEarlierAuthorMerges` checks the one-time fix renames a pre-existing merge's books, records the spelling and does nothing on a second run.
- Completed: web test for Merge here and Forget on the author Edit tab.
- Planned: the owner checks that his existing merges show the merged name on book pages after updating.

## Open questions

- None within this record's scope. Whether to remove the `author_key` read-through later is left for a future record.
