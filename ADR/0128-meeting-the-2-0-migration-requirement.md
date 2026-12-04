# ADR-0128: Release 2.0.0 with a manual migration path

Status: Accepted
Date: 2026-12-03
Decision owner: Repository owner
Supersedes: [ADR-0063](0063-optional-legacy-data-import.md)

## Context

[ADR-0063](0063-optional-legacy-data-import.md) made a verified personal-state import from Litara v1 a release gate for 2.0.0: a one-time import into a fresh 2.0 installation, with a preview and a report of everything skipped. That import is task T008 in `TASKS.md`, which is unassigned and not ready to build: its source versions, account mapping, conversion rules and recovery limits have no decisions.

On 2026-12-03 the user asked for a migration guide and said they were ready to build and deploy. A check of the code on `main` that day found:

- No importer, export reader or `ctl` command reads v1 data. Nothing in `apps/server` touches the v1 Prisma schema.
- v1 metadata sidecars (`<book>.metadata.json`, written by v1's "write sidecar" action) are not read. The 2.0 scanner only associates `litara.json` / `*.litara.json` and `.opf` files, and its JSON parser rejects v1's field names (`subtitle`, `categories`, `seriesName` and others).
- Book files carry over because 2.0 indexes the same folders read-only. Embedded metadata, OPF sidecars, covers and CUE files are read from the files themselves.
- Everything else v1 keeps in its PostgreSQL database does not carry over: users and passwords, reading and audiobook progress, annotations, shelves and smart-shelf rules, ratings and reviews, the reading queue, metadata edited in the app, podcast subscriptions and episode progress, OPDS users, KOReader credentials, SMTP settings and recipient addresses.

## Decision

On 2026-12-03 the user was offered three options: (A) keep the gate and build the importer first, (B) release 2.0.0 with the manual path and leave the importer for later, or (C) release with a narrow importer. The user chose **B**.

- 2.0.0 may ship without a v1 importer. ADR-0063's release gate is removed. Its other conclusions still hold: fresh database, no in-place upgrade of the v1 database, no transfer of credentials, original media and the old installation preserved.
- The supported path is [docs/migrating-from-v1.md](../docs/migrating-from-v1.md): back up v1, install 2.0 next to it or in its place, rescan the same folders, and re-enter personal state by hand. v1 stays available for reference and rollback.
- The guide and the 2.0.0 release notes must say plainly what does not carry over.
- An importer remains welcome as later, optional 2.x work. T008 stays unassigned. If it is picked up, ADR-0063's verification list is the starting point for its design. It is no longer a release blocker.

## Alternatives

- A. Keep the gate and build the importer first: keeps the earlier promise but delays 2.0.0 by a whole package.
- C. Release with a narrow importer (accounts, completion, shelves, matched ebook progress): a middle path that still needs matching and account-mapping decisions first.
- In-place upgrade of the v1 database: rejected by ADR-0003 and ADR-0063 and not reconsidered.

## Consequences

The user can deploy and release 2.0.0 without waiting for T008. Existing users lose in-app history unless they keep v1 running or re-enter it. The README, the release notes and the guide must not imply an automatic upgrade, and v1 installs must not be prompted to switch automatically. [ADR-0129](0129-publishing-the-2-0-container-image.md) covers the image name, the v1 notice and the GitHub "latest release" that v1 servers check.

## Verification

- `docs/migrating-from-v1.md` lists every category above with whether it carries over, and gives a rollback path. Done in the same change as this record.
- ADR-0063 is marked Superseded and links here. `TASKS.md` and `research/t007/release-gates.md` still list the migration gate as a 2.0.0 blocker and need a coordinator update.
- Planned: the 2.0.0 release notes repeat the guide's summary table.

## Open questions

None within this record's scope. Whether to build an importer later is a new decision when someone proposes it.
