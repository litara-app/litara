# ADR-0139: Add a book drop folder that empties after verified imports

Status: Proposed
Date: 2026-12-07
Decision owner: Repository owner

## Context

Litara v1 had a book drop: a folder named by `BOOK_DROP_PATH` that it watched, plus uploads from the apps. Each arrival
became a pending book that an administrator reviewed, gave a target library and approved; approval moved the file into
the library and rejection deleted it (`archive/litara-v1/apps/api/src/book-drop/book-drop.service.ts`). 2.0 shipped
without one (`docs/migrating-from-v1.md`): books enter through index libraries, which are scanned in place, or through
reviewed copy-only imports from a server folder into a managed library (ADR-0046, ADR-0054).

On 2026-12-07 the owner asked for a book drop feature, using v1 as the reference. On the same day the owner chose, when
asked whether book drop should remove dropped files once they are imported, "Remove after a verified import": the file
leaves the drop folder only after its copy in the library checks out.

ADR-0046 keeps every import source and defers destructive moves. That rule stays for every other import source; this
record narrows it for the drop folder only, which exists to be emptied.

## Decision

Recommended, pending the owner's acceptance. Only the removal rule is already the owner's choice.

- One server-wide drop folder, set by `LITARA_BOOK_DROP_PATH` (an absolute path). Unset means no book drop. It must not
  contain, or lie inside, a library root. The shipped compose file mounts a writable `bookdrop` volume at `/bookdrop`.
- Administrators can also upload files from the web app. An upload is written to a hidden temporary file in the drop
  folder and appears under its own name only when complete, without replacing a file of the same name (a visible
  ` (n)` suffix is added instead).
- Nothing in the drop folder is imported on its own (ADR-0046: watched-folder arrivals are not automatically approved).
  The web app lists the drop folder's supported files. An administrator picks files and a managed library they manage,
  and Litara makes an ordinary import plan from them, showing destinations, duplicates and collision suffixes. The plan
  is approved and run exactly as other imports are.
- A file still changing is not offered: it must be unchanged for the library's stability time (ADR-0050), except a file
  this server uploaded, which is complete when it appears.
- Owner's choice: once an item of a drop plan is published and verified in the library, Litara reads the drop file
  again and removes it only if it still has the reviewed bytes, then removes folders the removal left empty, never the
  drop folder itself. A skipped item, a duplicate, a failed copy or a file that changed is left where it is, with the
  reason on the item.
- An administrator can delete a file from the drop folder from the web app, as v1's reject did. It is an explicit action
  with a confirmation, and it applies to the drop folder only.

## Alternatives

- Keep dropped files (ADR-0046 unchanged) and remember what was imported. Declined by the owner on 2026-12-07.
- One drop folder per managed library, so no library choice is needed at review. Each library would need its own
  mount and setting, and v1 used one folder.
- Import automatically into a default library. Conflicts with ADR-0046's review requirement.

## Consequences

The drop folder must be writable by the server, unlike the read-only `/media` mount. Removal follows publication, so a
crash between the two leaves the file in the drop folder and its copy in the library; offering it again shows it as a
duplicate, which the reviewer skips, and the file can then be deleted from the drop folder. Uploads go through the
server's temporary directory while the request is read, so that directory needs room for the largest upload. Files
added to the drop folder over SMB or NFS from another computer appear when the list is read; no event is needed. No
moves from other import sources are authorized.

## Verification

Planned: an upload appears only when complete and never replaces a file; a file younger than the stability time is not
offered; a drop plan lists destinations, duplicates and suffixes and copies nothing before approval; after execution
each published item's drop file is gone and its empty folder removed; a skipped duplicate, a failed copy and a drop
file changed after review stay in place; a path outside the drop folder or a linked file is refused; deleting a drop
file needs an administrator. No NAS, Windows or Android check is planned in this record.

## Open questions

- Accept the recommended shape (one server-wide folder, web uploads, library chosen at review, explicit delete), or
  choose otherwise.
- Whether the Android app should upload to the drop folder (v1's mobile app had a book drop screen).
