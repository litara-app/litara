# ADR-0148: Freeze the schema baseline and ship every schema change as a new migration

Status: Proposed
Date: 2026-12-08
Decision owner: Repository owner
Supersedes in part: [ADR-0030](0030-consolidate-preproduction-migrations.md)

## Context

[ADR-0024](0024-go-backend-tooling.md) chose Goose for application migrations, and the server applies them at startup
([ADR-0130](0130-server-migrates-on-startup.md)). [ADR-0030](0030-consolidate-preproduction-migrations.md) then kept
every first-party schema change inside one file, `apps/server/migrations/00001_init.sql`, "until ready for production",
and planned to freeze that baseline before production.

Goose records each migration version once in `goose_db_version` and never runs it again. So an edit to
`00001_init.sql` reaches only databases created after the edit. Since 2026-12-03 the server has been published as
`ghcr.io/litara-app/litara-server:edge` ([ADR-0129](0129-publishing-the-2-0-container-image.md)), and people run it
against a database volume that outlives the container. From then until 2026-12-08, seven pull requests changed
`00001_init.sql` (#147, #150, #153, #157, #158, #165, #167). Each one left existing databases behind, and two of them
told the owner to run hand-written SQL or start from an empty database.

On 2026-12-08 the owner's server answered `temporarily_unavailable` on the Authors page and on the podcast folder scan
after pulling a newer image: the queries needed `author_key()` (PR #167) and a wider `podcasts.dir_name` check (PR #165)
that the owner's database never received. Asked whether to fix this now, the owner said: "Yeah I suppose now is a good time. I
guess I thought we were already using goose or something for migrations?"

## Decision

Proposed (awaiting the owner's acceptance):

1. **Freeze the baseline.** `00001_init.sql` as it is on `main` on 2026-12-08 (after PR #167) is the frozen baseline.
   It is never edited again; a header in the file says so.
2. **Every later schema change is a new numbered Goose migration** (`00003_<what>.sql`, `00004_...`), applied by the
   server at startup as ADR-0130 already does. A released migration is never edited either. Migrations are numbered
   in order with no gaps; two branches that both add one get the same number and must be renumbered before merge (the
   same rule as ADR numbers).
3. **Write migrations for a database that has data.** Changes that need it carry their data move in the same migration
   (for example, rekeying rows). Down migrations stay unused: the server never runs them (ADR-0130).
4. **Catch up existing installs once.** `00002_catch_up_to_baseline.sql` brings a database created from any
   `00001_init.sql` that shipped in a published image (2026-12-03, commit `6f3eecd`, through the baseline) up to the
   baseline. Every statement is idempotent (`IF NOT EXISTS`, `CREATE OR REPLACE`, drop-and-re-add of the changed
   checks), so on a fresh install it changes nothing. It includes PR #167's move of saved author details to the new
   author key. It follows [ADR-0133](0133-metadata-administration-and-full-scan-field-rules.md)'s upgrade rule: the old
   per-library source columns are dropped, not carried over.
5. **Refuse what cannot be caught up.** A database without the `podcasts` table predates the first published image.
   The catch-up stops with an error that says to back up and start from an empty database, rather than half-upgrade it.
   Goose runs the migration in a transaction, so a refusal or failure leaves the database unchanged.
6. **Guard it in tests.** A test fails if the bytes of a released migration change, or if migration numbers have gaps.
   An integration test builds a database from the first published image's schema, runs the server's migrations and
   requires the result to match the baseline (columns, constraints, indexes, functions, views and triggers), with
   author details moved. Another requires the catch-up to change nothing on a fresh install.

River's own migrations stay managed by River, as before.

## Alternatives

- **Keep editing `00001_init.sql` and give manual SQL with each change** (ADR-0030 as it stood): every upgrade can break
  a running install, which is what happened on 2026-12-08.
- **Freeze without a catch-up, and ask existing installs to start over:** simplest, but loses accounts, progress,
  annotations and settings on every install made since 2026-12-03.
- **A catch-up for every historical init back to 2026-11-13:** those versions were never in a published image, so the
  only databases made from them are developer databases, and covering them would roughly double the catch-up's size.
- **Rewrite history into many small migrations (00001 to 000NN) matching each past change:** Goose would then try to
  run migrations 2 to NN on existing databases whose version-1 schema already contains some of them, which fails.
- **A different migration tool** (Atlas, golang-migrate, schema diffing): Goose already does what is needed once files
  stop being edited; changing tools does not fix the edit-in-place habit.

## Consequences

- Pulling a new image upgrades the database in place; nobody needs to run SQL by hand or wipe the volume.
- Contributors and agents must add a migration instead of editing `00001_init.sql`; the frozen-file test makes a
  mistake fail CI. sqlc reads every file in `migrations/`, so generated code still sees the whole schema.
- On an upgraded database a column added by a migration sits last in its table, while a fresh install may have it in
  the middle. Queries name their columns (sqlc expands `*`), so this does not matter, and the integration test ignores
  column order.
- Databases created by unpublished builds before 2026-12-03 are refused and must be recreated. Developer databases
  created between 2026-12-03 and 2026-12-08 from a branch, rather than from `main`, may hold objects the catch-up does
  not know; they are not supported.
- Backups before upgrading matter more now that the schema changes underneath existing data (as ADR-0130 noted).
- Hand-applied fixes from earlier pull requests (such as PR #167's SQL) are harmless: the catch-up skips what exists.

## Verification

Completed on 2026-12-08 (PostgreSQL 16, cloud sandbox):

- Each of the seven distinct `00001_init.sql` versions published on `main` since 2026-12-03 (at `6f3eecd`, #147, #150,
  #153, #157, #158, #165) was applied to an empty database, followed by the catch-up twice; the normalized `pg_dump
  --schema-only` of each matched the baseline exactly except for column order.
- A fresh install (baseline then catch-up) gave a byte-identical `pg_dump --schema-only` to the baseline alone.
- `go test ./internal/db/ ./migrations/` passes, including the new catch-up, refusal and frozen-file tests; temporarily
  removing one statement from the catch-up made the schema comparison fail.

Still to verify: the owner's own server starts on its existing database after pulling the new image, and the Authors
page and podcast folder scan work without a manual step.

## Open questions

- Acceptance of this record by the owner; on acceptance ADR-0030's single-init rule is marked Superseded.
