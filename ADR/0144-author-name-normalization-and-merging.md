# ADR-0144: Normalize author names, merge authors and suggest duplicates

Status: Accepted
Date: 2026-12-08
Decision owner: Repository owner
Amends: [ADR-0100](0100-author-and-series-directories.md), [ADR-0102](0102-editable-lockable-author-data.md)
Amended by: [ADR-0186](0186-author-merges-rename-the-books.md) (2026-12-14): a merge renames the books as edits and remembers the old name; undo becomes Forget.

## Context

[ADR-0100](0100-author-and-series-directories.md) decided that an author is a name matched ignoring case, with "no
author records, aliases or merging". [ADR-0102](0102-editable-lockable-author-data.md) kept aliases and merging
unselected. On 2026-12-08 the owner found the same person twice in the Authors directory: "Campbell, Jack" (4 series)
and "Jack Campbell" (no series). Their books' files name the author in two forms, and nothing in Litara relates them:
the import stores names exactly as each source gives them, and the only fix is editing each book's author field.

The only place Litara reads the "Last, First" form today is the last-name guess ([ADR-0101](0101-authors-by-last-name.md)),
so both entries are filed under C but stay separate.

## Decision

On 2026-12-08 the owner was offered three fixes (automatic normalization, a manual merge action for administrators,
and suggested duplicates) and chose **all three**.

1. **Normalization.** Names that differ only in "Last, First" order, spacing, periods or case are one author. "Campbell,
   Jack", "Jack Campbell" and "jack  campbell" match; so do "J.R.R. Tolkien" and "J. R. R. Tolkien". A trailing
   suffix stays a suffix: "King, Stephen" is "Stephen King", but "Martin Luther King, Jr." is not flipped, and
   "King, Martin Luther, Jr." becomes "Martin Luther King Jr.". New imports store names from files, sidecars and online
   sources in "First Last" form. Names an administrator types are stored as typed.
2. **Merging.** An administrator can merge one author into another from the author page. From then on both names are
   one author, shown under the name it was merged into, now and for books imported later. Saved details (last name,
   introduction, biography, photo) the target lacks are copied from the merged author. A merge can be undone from the
   target's page.
3. **Suggested duplicates.** An administrator sees likely duplicates on an author page, each with a one-click merge.

Implementation choices made with this record, open to the owner's change:

- **A merge records an alias; it does not rewrite book metadata.** The books keep the name their files give, and every
  place that matches authors (the directory, author pages, the Library's "author is" filter, smart shelves, continue
  reading, online lookups) treats the alias as the target. This keeps a merge reversible, survives rescans and locked
  fields, and covers books imported later. A book page still shows the spelling its metadata has, and its link opens
  the merged author.
- Aliases are global, like other saved author details: a merge is seen by everyone, including in libraries the merging
  administrator cannot open. Merging needs an administrator who can see both authors (the [ADR-0104](0104-author-and-series-page-defaults.md)
  editing rule).
- Merging an author that is itself the target of earlier merges moves those aliases to the new target, so no alias
  points at another alias. Undoing a merge restores only that name.
- The author shown for a group is the most common normalized spelling of the target's own names.
- Duplicates are suggested when two names are equal once accents, punctuation and spaces are ignored; when they share
  a surname and their given names agree letter for initial ("Jack" and "J."); or when they differ by one or two
  letters in a long name. At most five suggestions are shown, among the authors the administrator can see.
- Saved author details are keyed by the normalized name. The schema goes into the init migration
  ([ADR-0030](0030-consolidate-preproduction-migrations.md)), so a database made before this change needs the one-off
  SQL given in the pull request, which adds the new functions and table and moves saved author details to the new key,
  or must be recreated.

Series identity ([ADR-0100](0100-author-and-series-directories.md), [ADR-0103](0103-series-data-and-missing-books.md))
is unchanged.

## Alternatives

- Rewrite each affected book's author field on merge, as a protected edit: book pages show the new name, but a merge
  cannot be undone cleanly, it must skip or unlock locked fields, and books imported later split again.
- Normalization only: fixes "Last, First" automatically, but initials, typos and pen names still need per-book edits.
- Author records with stable IDs in place of names: the most general, but a large schema and API change.

## Consequences

The Authors directory and author pages group "Last, First" with "First Last" as soon as the server is updated; book
metadata already stored keeps its spelling until the next metadata scan re-reads it. Merges are stored in a new
`author_aliases` table, and author matching goes through an `author_key` SQL function that reads it, which costs one
lookup per author name in directory queries. The API gains additive operations to merge, undo a merge and list
suggestions ([ADR-0082](0082-api-compatibility-policy-and-enforcement.md)), and author details list the merged names.
"Jack Campbell, David Weber" typed as one name with a comma is read as "Last, First"; the last-name guess already
read it that way.

## Verification

- Go and SQL normalization agree on the same table of names (comma forms, suffixes, initials, spacing, case).
- The directory lists "Campbell, Jack" and "Jack Campbell" as one author with the books of both.
- A merge groups the two names everywhere listed above, copies only details the target lacks, is refused for an author
  merged into itself or by a non-administrator, and is undone by its undo.
- A merge made before an import covers the imported book.
- Suggestions include initials, comma and near-spelling variants and exclude unrelated names with the same surname.
- Web: the author page shows suggestions and merged names to administrators, merges and undoes them, and opens the
  merged author from either name.

## Open questions

- Whether book pages should show the merged author's name in place of the spelling in the book's metadata.
- Whether series need the same merging.
- Whether a site-wide list of suggested duplicates is wanted in addition to the author page.
