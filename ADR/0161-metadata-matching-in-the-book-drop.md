# ADR-0161: Match book drop files with online metadata before import

Status: Accepted
Date: 2026-12-10
Decision owner: Repository owner
Amends: [ADR-0140](0140-book-drop-folder.md) (what a drop import brings into the library)

## Context

[ADR-0140](0140-book-drop-folder.md) imports drop files with the details they carry. Fixing a book's title, authors or
description meant finding it in the library after the import and searching for it there, one book at a time. On
2026-12-10 the owner asked: "I need to be able to do a metadata match and edit for each imported book, and also do
"automatic" match and import all of them with the automatic match. And maybe the option to see what data will be input
into the search for automatic match? And maybe edit that before we send them all to automatic match?"

Three layouts were mocked up (match in the drop table, a review step after planning, a side panel per file). The owner
chose "Match in the drop table".

## Decision

- Each drop file has **search terms**: title, authors, ISBN and ASIN. They are read from the file (EPUB, FB2 and CBZ
  metadata; audio tags), or, when the file has none, from its name ("Author - Title", an ISBN in the name, and a folder's
  name for a file named only "Part 1" or "01"). The listing shows where they came from. An administrator can change them
  (`PUT /admin/book-drop/search?path=`), or read them from the file again with `reset`. Terms need a title, ISBN or ASIN.
  Changed terms are kept while the file is unchanged, and clear any match.
- **Auto-match** (`POST /admin/libraries/{id}/book-drop-matches`, up to 20 files a call) searches the library's online
  sources with each file's terms and keeps only a clear match: a record found by identifier, or one with the exact title
  and every author, as the full metadata scan's title-and-author rule (on here even where the scan has it off). Anything
  else is left as "choose" (results need a person), "no match", or "failed" (the sources could not be reached). With no
  source enabled the call answers `409 no_online_sources`.
- **Choose a match**: `POST /admin/libraries/{id}/book-drop-search` returns the results as the edition and recording
  searches do, and `PUT /admin/libraries/{id}/book-drop-match` takes one (`409 candidate_gone` if it is no longer
  offered). `DELETE /admin/book-drop/match?path=` drops a match, so the file is imported with its own details.
- Terms and matches are stored per file in `book_drop_files` (migration `00009_book_drop_matches.sql`), keyed by path and
  reread when the file's size or time changes. When an import publishes a matched file, its match moves to
  `book_drop_pending` under the library path it was copied to. After each library scan, a pending match whose file is
  now a catalogued edition or recording is applied with the library's field rules, each allowed to replace what the
  file said (the administrator matched it on purpose); a rule that is off stays off, and nothing replaces a person's edit
  or lock. A pending match whose file never reaches the catalog is dropped after 14 days.
- Web: the drop table gains a "Search with" column (title and author fields, saved on leaving them, with a reset) and a
  "Match" column (the match shown with its source tag and rule, or the state), with Choose match / Change match, which
  opens the search results, and Clear match. "Auto-match the N chosen" runs auto-match on the selected files in groups
  of 20. The import button and plan are unchanged.

## Alternatives

- A review step after planning, where each planned item is matched. It splits the work across two screens, and the owner
  chose the table.
- A side panel per file with the full field editor. Too heavy for a batch, and the library's own Edit tab already exists
  for the fine work after import.
- Apply the match at import time, by writing the details into the copied file. That changes the owner's file, which
  write-back does only on request.

## Consequences

A matched file's details arrive with the first scan after the import rather than at the moment of copying. Covers are
not taken from the match; the library's cover rules apply as for any new book. A lookup sends only the terms shown to the
sources the library allows. Android has no book drop screen, so it needs no change.

## Verification

Completed: `internal/dropmatch` unit test of terms from file names; the HTTP flow test reads terms from tags and names,
edits and resets them, refuses an empty search and a non-administrator, checks auto-match with no sources, a clear match
and a result that needs a choice, choosing and clearing, and that an import carries only the matched file's match and the
scan applies it to the recording. Web tests cover the new columns, saving terms, auto-match and the choose dialog. Not
checked: real online sources.

## Open questions

None within this record's scope.
