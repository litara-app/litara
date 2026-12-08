# ADR-0148: Freeze the schema baseline and ship every schema change as a new migration

Status: Accepted
Date: 2026-12-08
Decision owner: Repository owner
Supersedes: [ADR-0030](0030-consolidate-preproduction-migrations.md)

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
that the owner's database never received. Asked whether to fix this now, the owner said: "Yeah I suppose now is a good
time. I guess I thought we were already using goose or something for migrations?"

## Decision

Accepted by the owner on 2026-12-08, choosing "No catch-up, wipe instead" over the recommended catch-up migration for
installs made since 2026-12-03, and over a catch-up reaching further back:

1. **Freeze the baseline.** `00001_init.sql` as it is on `main` on 2026-12-08 (after PR #167) is the frozen baseline.
   It is never edited again; a header in the file says so.
2. **Every later schema change is a new numbered Goose migration** (`00002_<what>.sql`, `00003_...`), applied by the
   server at startup as ADR-0130 already does. A released migration is never edited either. Migrations are numbered
   in order with no gaps; two branches that both add one get the same number and must be renumbered before merge (the
   same rule as ADR numbers).
3. **Write migrations for a database that has data.** A change that needs it carries its data move in the same
   migration (for example, rekeying rows). Down migrations stay unused: the server never runs them (ADR-0130).
4. **No catch-up for databases made before the freeze.** A database created from an older copy of `00001_init.sql` is
   recreated once from an empty database. Migrations from `00002` onward assume the frozen baseline.
5. **Guard it in tests.** A test fails if the bytes of a released migration change (line endings aside), or if
   migration numbers have gaps or a bad name.

This supersedes ADR-0030's single-init rule; freezing was ADR-0030's own planned end state. River's own migrations stay
managed by River, as before.

## Alternatives

- **Keep editing `00001_init.sql` and give manual SQL with each change** (ADR-0030 as it stood): every upgrade can break
  a running install, which is what happened on 2026-12-08.
- **An idempotent catch-up migration for every init shipped in an image since 2026-12-03** (recommended, not chosen):
  existing installs would have upgraded in place. It was built and tested against all seven published init versions in
  the first revision of PR #178, then removed at the owner's choice.
- **A catch-up reaching databases from before the first image:** larger, for databases that only developers had.
- **Rewrite history into many small migrations matching each past change:** Goose would then try to run them on
  existing databases whose version-1 schema already contains some of them, which fails.
- **A different migration tool** (Atlas, golang-migrate, schema diffing): Goose already does what is needed once files
  stop being edited; changing tools does not fix the edit-in-place habit.

## Consequences

- After this change, pulling a new image upgrades the database in place; nobody needs to run SQL by hand.
- Once, now: any database made before the freeze (including the owner's) must be backed up if needed and recreated
  from an empty database. Such a database still reports version 1, so the server starts on it and fails on the newer
  queries, as before; nothing detects it automatically.
- Contributors and agents must add a migration instead of editing `00001_init.sql`; the frozen-file test makes a
  mistake fail CI. sqlc reads every file in `migrations/`, so generated code still sees the whole schema.
- On an upgraded database a column added by a migration sits last in its table. Queries name their columns (sqlc
  expands `*`), so this does not matter.
- Backups before upgrading matter more now that the schema changes underneath existing data (as ADR-0130 noted).

## Verification

Completed on 2026-12-08 (PostgreSQL 16, cloud sandbox): `go test ./migrations/ ./internal/db/` pass, including the
frozen-file and numbering tests; `sqlc diff` is clean. The first `00002` migration, when one is added, must be tested
on a database that already holds data from the baseline.

## Open questions

None within this record's scope.
