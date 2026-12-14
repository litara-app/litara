# ADR-0182: Author names suggested in filter rules

Status: Proposed
Date: 2026-12-14
Decision owner: Repository owner

## Context

The library filter builder (ADR-0085) and smart shelf rules take an author as typed text. The owner asked for the author rule to autocomplete from the author names in the library, so a rule does not miss because of a spelling or a "Last, First" form. The server already matches an author rule by `author_key`, so merged names count as one author (ADR-0144), and `GET /api/v1/authors?q=` already finds authors by any part of their name.

## Decision

On the web and on Android, the value of an author rule is a text field that offers up to eight authors the reader can see whose name contains the typed text, each with its book count. Suggestions come from the existing `GET /api/v1/authors` (`q`, `size=8`), after typing pauses (200 ms on the web, 250 ms on Android). Choosing one fills in the field; any other text stays valid, so `contains` rules on part of a name still work. A suggestion equal to the typed text is not shown. The web uses UI SDK Autocomplete (`SuggestField` in `src/ui/controls.tsx`); Android uses Material 3's editable exposed dropdown in the rule editor. No API, schema or filter catalogue change.

## Alternatives

- A pick-only list (Combobox or Select): tidier for `is`, but breaks `contains` and `does not contain` on part of a name.
- Load every author once and filter in the browser: no request per pause, but large libraries would load thousands of names.
- Suggest for series, publisher, tag and genre too: useful, but each needs its own search endpoint or a new one; left for later.

## Consequences

- One small request per typing pause while an author value is edited.
- Suggestions show the name the Authors page shows; a merged name finds the same books as any of its aliases because the server matches by `author_key`.
- Android relies on PR CI (lint, unit, assemble) for the Compose change; it was not run on a device here.

## Verification

- Web unit test `src/pages/filter/authorSuggest.test.tsx`: typing asks `/authors?q=`, shows names with book counts, choosing one fills the field, and free text is kept.
- Screenshots of the web builder with suggestions open in Reading Room and Clean.
- Android: CI builds; device check pending.

## Open questions

- Should series, publisher, tag and genre rules get the same suggestions?
