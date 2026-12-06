# ADR-0137: Add Duplicate books, Missing files and Chapter health tools

Status: Accepted
Date: 2026-12-06
Decision owner: Repository owner

## Context

[ADR-0136](0136-tools-area-and-on-demand-scans.md) created the Tools area and left out BookOrbit's other tools. On
2026-12-06 the owner asked for all three to be built: Duplicate books, Missing files and Chapter health. The owner then
accepted the recommended shape below ("Accept, build").

The catalog already holds what each needs: `file_observations.missing` for files that have gone, `fingerprints.sha256`
for identical bytes, `titles` for same-title books, and `chapter_sources` with `recordings` and `recording_files` for
audiobook chapters ([ADR-0029](0029-recording-manifests-and-chapters.md)).

## Decision

On 2026-12-06 the owner accepted this shape:

1. **Read-only.** Each tool is an administrator-only list across the libraries the administrator manages, with an
   optional library filter and paging. A tool shows what is wrong and links to where it is fixed (a title page, Recording
   repair, or a scan). None of them edits, merges, deletes or rewrites anything.
2. **Missing files** (`GET /admin/tools/missing-files`): files the scanner has marked missing, with library, path, when
   they were last seen, how many scans missed them and the book they belonged to.
3. **Duplicate books** (`GET /admin/tools/duplicates?kind=identical_files|same_title`): groups of different files with
   the same content hash, and groups of different titles with the same normalised title and authors. Each member shows
   format and path.
4. **Chapter health** (`GET /admin/tools/chapter-health?kind=...`): audiobook recordings sorted into, in this order of
   precedence: *edited* (a user chapter list exists), *numbered tracks* (more than one chapter and every name is only a
   number such as "Track 3"), *one per file* (several files and no more chapters than files), and *no chapters* (one file
   with at most one chapter). Counts for every kind come with each answer. An online chapter lookup, as BookOrbit does
   for Audible, is not part of this record.
5. All three endpoints are additive under `/api/v1` ([ADR-0082](0082-api-compatibility-policy-and-enforcement.md)).

## Alternatives

- Offer a merge or delete button on duplicates: faster to act on, but deleting or merging files is irreversible and needs
  its own decision; the "same book" answer and Recording repair already merge safely.
- Compute the lists in the web app from existing endpoints: no server change, but the catalog has no endpoint listing
  hashes, missing files or chapter sources.
- One combined "health" page: fewer sidebar entries, but the three problems have different shapes and fixes.

## Consequences

- Three new read-only endpoints and three new pages under Tools. No schema change.
- A recording with no chapter source at all counts as having no chapters.
- The same-title list can include books the owner already chose to keep separate under Needs attention; the list does
  not hide those.

## Verification

Planned, none run yet: each endpoint is administrator-only and refuses a reader; a library filter limits results; paging works; a
file marked missing appears in Missing files and leaves it when it returns; two files with the same hash and two titles
with the same title and authors appear as groups; recordings fall into each chapter kind in the stated precedence. The
API compatibility check passes. Backend integration tests need Docker/PostgreSQL, which is not running in this
environment.

## Open questions

- Should a later record add fix actions (for example merge duplicate titles, or forget a missing file)?
- Should Chapter health gain an online chapter lookup later?
