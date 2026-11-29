# ADR-0120: Folders the server may serve original files from

Status: Accepted
Date: 2026-11-28
Decision owner: Repository owner

## Context

The server reads a cataloged original only from inside one folder, `LITARA_MEDIA_ROOT`
([media.go](../apps/server/internal/media/media.go)). The Compose install
([compose.yaml](../deploy/compose.yaml)) sets it to `/media`, mounted read-only, and gives managed libraries a writable
volume at `/library`. A managed library under `/library` therefore scans healthy and lists its books, but downloading one
answers 503 `temporarily_unavailable`. This was seen on a new Compose install on 2026-11-28 and suspected earlier
([NAS rehearsal, finding F8](../research/t007/evidence/m4-nas/README.md)). The same check blocks OPDS downloads, email
delivery, comic pages, KOReader digests and covers read from ebook files.

Scanning and importing are not limited this way: the running server gives them an inspector without the folder limit,
and keeps their paths inside each library's own root
([ADR-0059](0059-canonical-root-boundaries-and-explicit-health.md)). Only a separate inspector, used by inspection jobs
and `ctl`, applies `LITARA_MEDIA_ROOT`.

No accepted record says which folders the server may serve. [ADR-0059](0059-canonical-root-boundaries-and-explicit-health.md)
bounds each library to its root, and an administrator can set that root to any absolute path.
[ADR-0007](0007-support-nas-book-storage.md) and [ADR-0054](0054-per-library-modes-and-managed-naming.md) cover NAS
folders and library modes, not this limit. Today `LITARA_MEDIA_ROOT` is the only limit that the person running the server
sets and an administrator cannot change in the web app. Left empty, it limits nothing.

## Decision

On 2026-11-28 the owner was offered the three first alternatives below and chose the first: **the operator lists every
folder the server may serve from**. The choice was relayed by the session coordinating this work, quoting the owner:
"Lets go with A". As presented:

- The operator lists extra allowed folders in `LITARA_EXTRA_MEDIA_ROOTS`.
- The Compose file adds `/library`.
- Existing stored paths do not change.

`LITARA_MEDIA_ROOT` keeps its meaning, and a file is served when it is inside it or inside a listed folder.

The owner did not decide the following. They are choices made while building, for the owner to check:

- The list is separated like `PATH` (`:` on Linux, `;` on Windows), through Go's `filepath.SplitList`.
- Every entry must be an absolute path, and extra folders without `LITARA_MEDIA_ROOT` stop the server at startup, so
  that adding one never narrows access by surprise. An empty `LITARA_MEDIA_ROOT` alone still limits nothing.
- The same list applies to the inspector used by inspection jobs and `ctl`. Scanning and importing in the server stay
  unlimited by it, as before.
- The Compose file sets the value itself; adding a folder means editing that file, like adding its mount.

## Alternatives

- **Operator lists the allowed folders (chosen; recommended when asked).** The person running the server still decides
  what can leave it. Stored file paths and mounts do not change, and the Compose install works after an update. A
  library outside the list, such as another NAS share, still needs one more entry.
- **Each library's own root is allowed.** A file is served when it is inside the root of the library it belongs to. No
  setting is needed, and any library an administrator creates works. But an administrator can then choose any folder the
  server process can read, and download the supported book and audio files in it after granting themselves access.
  `LITARA_MEDIA_ROOT` would no longer limit what is served.
- **Change the Compose layout: put both mounts under one parent.** For example `/data/media` and `/data/library` with
  `LITARA_MEDIA_ROOT=/data`. No server code changes. Existing installs store `/media/...` and `/library/...` paths, and
  no tool rewrites them, so their libraries would stop working. Other layouts keep the one-folder limit.
- Not offered: mounting the managed volume inside `/media` (a volume cannot reliably be mounted inside a read-only mount
  whose folder lacks the mount point), or setting `LITARA_MEDIA_ROOT` to `/` or leaving it empty (removes the limit).

## Consequences

One new setting and no database or API change. Installs that do not use Compose and keep all
libraries under `LITARA_MEDIA_ROOT` are unaffected. An existing Compose install must take the new compose file. The
setup guide and the first-run library step ([ADR-0119](0119-web-first-run-setup.md), not yet merged when this was
written) must describe the list instead of one folder.

Not changed by any alternative: the check compares path text and does not resolve symbolic links, so a file replaced by
a link after a scan is followed if its size still matches. That needs separate work against
[ADR-0059](0059-canonical-root-boundaries-and-explicit-health.md).

## Verification

Planned when the choice was made:

- An integration test serves an original from a managed library in an extra allowed folder.
- A file outside every allowed folder, including a sibling folder whose name starts like an allowed one and a `..`
  path, is refused.
- On a separate new Compose install, a book in a managed library under `/library` can be read and downloaded.

Done on 2026-11-28:

- Server tests: with an extra allowed folder, a managed library in it returns the original EPUB and CBZ bytes, answers a
  range request, serves a comic page and indexes both KOReader digests. A library in a sibling folder with a similar name
  is scanned and listed, but its downloads answer 503 and nothing in it is indexed. The media root still serves.
- Unit tests: the folder rule (including a sibling prefix, a `..` path and a relative path), refusal to open a file
  outside every folder, and the setting's parsing and startup errors.
- `go test ./...` with a real PostgreSQL and `LITARA_REQUIRE_INTEGRATION=1`: everything passed except the OPDS 2 schema
  test, which stopped because the new worktree lacked the pinned schema files. It passed when rerun with a copy of them
  from another local worktree (checksums match the manifest).
- On a new, separate Compose install built from this change: a managed library under `/library` returned the identical
  EPUB bytes and a range, and the book opened and showed its text in the web reader in the desktop app's built-in
  browser. A library in a mounted folder outside the list was listed, and its download and range requests answered 503.

Not verified: OPDS download, email delivery and ebook cover extraction from an extra folder (they use the same check),
a Windows `;` list in a running server, an upgrade of an existing Compose install, and a NAS share.

## Open questions

None about which folders are served. The owner has not confirmed the choices listed under Decision as made while
building.
