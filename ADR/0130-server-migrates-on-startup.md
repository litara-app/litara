# ADR-0130: The server applies database migrations at startup

Status: Accepted
Date: 2026-12-04
Decision owner: Repository owner

## Context

Since T001 the server has refused to start against a schema that is behind and never migrated it itself. The compose
stack therefore ran three services: `db`, a one-shot `migrate` container (`ctl migrate up`) and `server`. The production
migration execution policy was left open by [ADR-0030](0030-consolidate-preproduction-migrations.md) and listed in
`research/backend/README.md` (explicit-only, a startup flag, or an init job).

On 2026-12-04, after asking what the `migrate` container was, the owner said: "No I do not want that, we need db
container and litara container, nothing else."

## Decision

The deployed stack is two containers: PostgreSQL and the Litara server. The server applies pending application (Goose)
and River migrations itself at startup, before it starts workers or listeners, and stops with an error if a migration
fails. Migration runs under a PostgreSQL advisory lock so that two processes starting together (two servers, or a server
and `ctl migrate up`) apply them one at a time. `ctl migrate up|status` remains for manual use and diagnosis.

This resolves the migration execution question left open by ADR-0030. It does not change ADR-0030's single-init policy
before production, and it authorizes no down migrations, resets or deletion of data.

## Alternatives

- Explicit-only (`ctl migrate up` by hand or a separate init container), the previous behaviour: rejected by the owner.
- Migrate only behind an opt-in flag: still needs configuration to get a working two-container stack.

## Consequences

Upgrading is pulling a new image and restarting it; the schema follows the binary. An upgrade migrates without a
separate confirmation step, so a backup before upgrading matters more. A failed migration keeps the server down until it
is fixed. The server needs a database role that can change the schema (the compose role already can).

## Verification

- `deploy/compose.yaml` defines only `db` and `server`; `server` waits for a healthy `db`.
- A server started against an empty database applies the migrations and reports ready on `/readyz`; a restart applies
  nothing.
- Concurrent `MigrateUp` calls on one fresh database both succeed and leave a current schema.
- Scripts and operations docs no longer name a `migrate` service.

## Open questions

None within this record's scope.
