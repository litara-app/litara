# ADR-0139: Let a library override field rules for a full metadata scan

Status: Accepted
Date: 2026-12-08
Decision owner: Repository owner
Amends: [ADR-0133](0133-metadata-administration-and-full-scan-field-rules.md)

## Context

[ADR-0133](0133-metadata-administration-and-full-scan-field-rules.md) stores one set of field rules for the whole
server. On 2026-12-07 the owner said the field rules screen (a flat table of a mode dropdown and a "Try only…" source
picker per field) was hard to use, pointed at BookOrbit's per-field rows with inline source chips, a quick merge toggle
and an expandable detail panel, and asked for rules by library as well.

Code observations on 2026-12-08, not runtime tests:

- Rules live in `metadata_field_rules` (one row per field) and are read by `metadata.Service.GetSettings`.
- `metascan.Service.one` already knows each book's library, but passes the server's rules to `metadata.PickFields` for
  every book.
- Old Litara's bulk match had per-library overrides (`archive/litara-v1/apps/api/src/bulk-metadata/`).

Three mockups were shown to the owner (ledger rows with library tabs; field groups with a scope picker; a source grid
with a side panel).

## Decision

On 2026-12-07 (America/New_York) the owner chose option A, "ledger rows with library tabs", with per-library rules as
proposed with it:

- **Defaults stay server-wide.** The rules in ADR-0133 become the defaults for every library.
- **A library may override a field.** An override replaces that field's whole rule (mode and sources) for that library.
  A field with no override follows the defaults, including later changes to them. Removing the override returns the
  field to the defaults.
- **Sources stay server-wide.** Which sources are on, their keys and their server order are not per library. An
  override that names a source that is off server-wide keeps it, and a scan skips it, as it does for the defaults.
- **Who may change them.** Any administrator may change the defaults (ADR-0133). Reading or changing a library's
  overrides needs a grant on that library, as allowing or scanning it does.
- **Screen.** The Metadata tab's field rules become one row per field: numbered source chips, a four-way mode toggle
  and an expand control that opens the source order and a description of each mode. Tabs switch between the defaults
  and each book library the administrator manages; a library tab marks the fields it overrides.

## Alternatives

- Field groups with a scope picker: fewer rows, but groups are a screen-only idea and per-field differences are hidden.
- A source grid with a side panel: shows every order at once, but is dense and hides per-library rules behind a row.
- Overriding mode and sources separately, so each can inherit on its own: more flexible, but harder to read and
  explain. Not chosen.

## Consequences

- New table `library_field_rules (library_id, field, mode, providers)`, keyed by library and field and deleted with
  its library. Within the single pre-production migration
  ([ADR-0030](0030-consolidate-preproduction-migrations.md)), so a database created earlier does not gain it by
  restarting the server.
- New endpoints `GET` and `PUT /admin/metadata/libraries/{libraryId}/field-rules`. A `PUT` replaces that library's
  whole set of overrides; an empty list removes them all. The change is additive under
  [ADR-0082](0082-api-compatibility-policy-and-enforcement.md).
- A full scan applies each book's library rules: the defaults with that library's overrides in place.
- Nothing about what a rule may replace changes: user edits, locks and deliberate clears are never replaced.

## Verification

Planned and covered by tests in this change: an override replaces the default for that library only; a field without
an override follows a later change to the defaults; an empty `PUT` removes the overrides; deleting a library deletes
its overrides; a user without a grant on the library cannot read or change them; unknown fields, modes and sources are
rejected; the web tabs show and save a library's overrides. A real scan against live sources has not been run.

## Open questions

None within this record's scope.
