# ADR-0179: Coloured placeholders for authors without a photo

Status: Proposed
Date: 2026-12-11
Decision owner: Repository owner

## Context

An author with no photo showed pale parchment with dim initials, so a directory of mostly photo-less authors looked blank. The owner asked for the placeholder to be more colourful, like a dark green or blue leather binding with gold initials.

## Decision

On the web, an author card or portrait without a photo shows a leather-coloured arch with gold initials. The colour is one of eight bindings (green, blue, plum, slate, bronze, teal, violet, oxblood) chosen by an FNV-1a hash of the lower-cased name, so an author keeps the same colour on every visit and device. Reading Room keeps the arch frame and adds an inner shadow; Clean shows the same colour in its plain rounded frame. A real photo always replaces it.

## Alternatives

- One fixed colour: simpler, but every card looks the same.
- A random colour per load: lively, but authors change colour between visits.
- Colour from the author's id: stable, but differs from a name-only rule Android can share.

## Consequences

Purely visual; no API or data change. Android has no author cards on main yet (PR #262 adds them), so it can adopt the same palette and hash there as a follow-up.

## Verification

Unit-free visual change: checked with screenshots of Reading Room and Clean in light and dark. Web type check passes.

## Open questions

Whether Android author pages (ADR-0178) should use the same palette.
