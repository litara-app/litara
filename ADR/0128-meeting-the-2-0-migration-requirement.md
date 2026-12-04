# ADR-0128: Meeting the 2.0.0 migration requirement

Status: Proposed
Date: 2026-12-03
Decision owner: Repository owner

## Context

[ADR-0063](0063-optional-legacy-data-import.md) makes a verified personal-state migration from Litara v1 a release gate for 2.0.0: a one-time import into a fresh 2.0 installation, with a preview and a report of everything skipped. That import is task T008 in `TASKS.md`, which is unassigned and not ready to build: its source versions, account mapping, conversion rules and recovery limits have no decisions.

On 2026-12-03 the user asked for a migration guide and said they were ready to build and deploy. A check of the code on `main` that day found:

- No importer, export reader or `ctl` command reads v1 data. Nothing in `apps/server` touches the v1 Prisma schema.
- v1 metadata sidecars (`<book>.metadata.json`, written by v1's "write sidecar" action) are not read. The 2.0 scanner only associates `litara.json` / `*.litara.json` and `.opf` files, and its JSON parser rejects v1's field names (`subtitle`, `categories`, `seriesName` and others).
- Book files carry over because 2.0 indexes the same folders read-only. Embedded metadata, OPF sidecars, covers and CUE files are read from the files themselves.
- Everything else v1 keeps in its PostgreSQL database does not carry over: users and passwords, reading and audiobook progress, annotations, shelves and smart-shelf rules, ratings and reviews, the reading queue, metadata edited in the app, podcast subscriptions and episode progress, OPDS users, KOReader credentials, SMTP settings and recipient addresses.

So the guide written now ([docs/migrating-from-v1.md](../docs/migrating-from-v1.md)) can only describe a fresh install next to v1, a rescan of the same folders, and manual re-entry. Shipping 2.0.0 that way does not meet ADR-0063 as accepted.

## Decision

Proposed only; no option is selected. The user must choose one.

- **A. Keep the gate and build the importer first.** Accept the T008 open questions (which data imports automatically, which v1 versions, input from a v1 database dump), assign T008, and release 2.0.0 only after the import is verified. Deploy 2.0 for personal use before then as a pre-release.
- **B. Release 2.0.0 with the manual path, importer later.** Supersede ADR-0063's release gate. 2.0.0 ships with the guide's fresh-install-and-rescan path; the importer stays wanted and becomes optional work for a 2.x release. v1 keeps running read-only alongside so nothing is lost.
- **C. Release 2.0.0 with a narrow importer.** Supersede ADR-0063 with a smaller gate: import only the highest-value categories (for example accounts by name, finished/completion state, shelves, and ebook progress where the file matches by content hash), report the rest, and leave annotations and audio positions to manual recovery.

## Alternatives

The three options above are the alternatives. Upgrading the v1 database in place stays rejected by ADR-0003 and ADR-0063.

## Consequences

- A keeps the promise made to existing users but delays 2.0.0 by a whole package: fixtures from real v1 installs, a mapping UI or `ctl` flow, and the rerun and restore tests ADR-0063 lists.
- B lets the user deploy and release now. Existing users lose in-app history unless they keep v1 running or re-enter it, and the release notes must say so plainly.
- C is a middle path, but still needs decisions on matching, account mapping and fixtures before it can be built.

Under any option, the 2.0 container image must not be published to v1's `ghcr.io/litara-app/litara:latest` tag in a way that upgrades v1 installs automatically; see [ADR-0129](0129-publishing-the-2-0-container-image.md).

## Verification

After a choice: the guide states exactly what carries over under the chosen option; ADR-0063 is superseded (B or C) or T008 gets a brief (A); release notes repeat the guide's summary. For A or C, the ADR-0063 verification list applies to the importer.

## Open questions

- Which option: A, B or C?
- Under A or C, which v1 versions must be supported, and does the importer read a `pg_dump` of the v1 database or a live connection?
