# ADR-0133: Give metadata its own administration tab and set field rules for a full metadata scan

Status: Accepted
Date: 2026-12-05
Decision owner: Repository owner
Amends: [ADR-0047](0047-metadata-source-priority-and-protected-clears.md), [ADR-0049](0049-opt-in-metadata-providers.md), [ADR-0060](0060-provider-priority-and-identifier-match-review.md), [ADR-0090](0090-auto-fill-from-a-single-title-and-author-match.md) and [ADR-0095](0095-field-level-metadata-editing-and-provider-review.md)
Amended by: [ADR-0139](0139-per-library-field-rule-overrides.md) (2026-12-08): a library may override a field's rule.
Amended by: [ADR-0141](0141-recommended-source-order-per-field.md) (2026-12-08): a rule that names no sources uses a recommended order per field.

## Context

On 2026-12-05 the owner reported that each library's page mixes metadata settings into the library: the provider keys
are server-wide ([ADR-0132](0132-metadata-provider-keys-stored-in-litara.md)) but are entered under each library's
provider switches. The owner asked for the metadata settings to be pulled out, for metadata to have its own
administration tab with provider setup, and for field rules that apply to a full metadata scan.

Code observations on 2026-12-05, not runtime tests:

- Provider switches, their order and the title-and-author setting are stored per library
  ([ADR-0049](0049-opt-in-metadata-providers.md), [ADR-0060](0060-provider-priority-and-identifier-match-review.md),
  [ADR-0090](0090-auto-fill-from-a-single-title-and-author-match.md)).
- There is no full metadata scan. A timer in the server looks up audiobook recordings every 15 minutes, once per
  provider, filling gaps on an identifier match. Ebooks are only looked up when a person asks.
- Its uncertain matches become `provider` review items, which the web app cannot resolve.
- Old Litara had a bulk match with one source and an on/off switch per field, an "overwrite existing values" option,
  a request delay, and per-library overrides
  (`archive/litara-v1/apps/api/src/bulk-metadata/`).

## Decision

On 2026-12-05 the owner chose "Server-wide, library opt-in", and then answered the remaining questions:

- **Metadata tab.** Administration gets a Metadata tab holding the online sources, their order, their keys, the
  title-and-author setting, the field rules and the full metadata scan. Library pages hold no metadata settings.
- **Server-wide with a library opt-in.** Source switches, order and title-and-author matching are stored once for the
  server. Each library keeps one switch, off by default, that allows online lookup for it. Nothing about a library that
  is not allowed is sent to a source, by a scan or by hand.
- **Upgrade.** Start fresh: server sources start off and every library starts not allowed. Saved keys stay. Earlier
  per-library source settings are not carried over.
- **Full metadata scan.** An administrator starts it, for one library or for all allowed libraries they can manage.
  Each field has a rule: whether the scan sets it, which sources to try in what order, and what it may replace. A rule
  may fill an empty value, also replace values an earlier online lookup set, or also replace values read from the file
  or sidecar. A scan never replaces a user edit, a locked field or a deliberate clear.
- **Matches.** A scan applies without review what Auto-fill accepts: identifier matches, plus exact title-and-author
  matches when that is turned on. Everything else waits for the administrator.
- **Timer.** The 15-minute audiobook lookup is removed. Nothing is looked up unless someone asks.

## Alternatives

- Keep provider settings per library and only move their screen, or fully server-wide with no library switch.
- Merge the libraries' settings on upgrade: not chosen, because a library could start sending titles to a new source.
- Field rules that only fill gaps, or only replace online values: not chosen. File and sidecar values may be replaced
  per field.
- Identifier matches only; or running the scan rules on a timer, or keeping the old timer.

## Consequences

- To outlast later file scans, a value that replaced a file or sidecar value is stored as its own source, `scan`,
  ranked below user values and above sidecar, embedded and provider values. This amends the order in ADR-0047 for those
  fields only. Default rules fill empty values, so nothing is replaced until an administrator chooses it.
- A scan stores values without a person reviewing each one. The Auto-fill button keeps ADR-0090's review before saving.
- Any administrator can change the server-wide settings, as with keys
  ([ADR-0132](0132-metadata-provider-keys-stored-in-litara.md)). Allowing a library or scanning it needs a grant on it.
- Within `/api/v1` ([ADR-0082](0082-api-compatibility-policy-and-enforcement.md)) the library configuration keeps
  `providerOrder` and `autoFillTitleMatch`. They now report what applies to that library, and values sent in them are
  ignored. The new optional `onlineLookup` sets the library's switch; leaving it out keeps the current value.
- The schema change goes into the single pre-production migration ([ADR-0030](0030-consolidate-preproduction-migrations.md)),
  so a database created earlier does not gain it by restarting the server.
- Review items already raised by the removed timer can still be resolved through the API. The web app's review screen
  is not changed by this record.

## Verification

Planned: library pages show no metadata settings; a library not allowed online lookup is never searched; each field
rule is honoured; user edits, locks and clears survive a scan; replaced file values survive a rescan of the files; an
uncertain match changes nothing and is listed; a scan can be cancelled; the API compatibility check passes.

## Open questions

None within this record's scope. How the other review items are presented is not decided here.
