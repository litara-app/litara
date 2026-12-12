# ADR-0175: After Hours for Android Reading Room in dark mode

Status: Accepted
Date: 2026-12-11
Decision owner: Repository owner
Amends: [ADR-0174](0174-android-themes-and-book-pages.md) for dark Reading Room presentation only.

## Context

The Android theme uses bundled typefaces and shared panels. The owner liked the cover-derived backgrounds in Night Gallery and felt Letterpress typography better suited Reading Room. The combined After Hours prototype demonstrated both across Home, Books, title details and Series.

## Decision

On 2026-12-11 the owner approved starting the combined design after reviewing the prototype. Use its deep ink green ground, brass accents and warm lettering in dark Reading Room. Use IM Fell English for headings and book titles, Fraunces for prominent secondary type and Source Sans 3 for controls and metadata. Fade cover colors into the dark surface behind a featured book on Home and title details. Keep library and series lists visually stable across covers.

Retain the existing theme and mode selection, compact toolbar, centered title cover, actions, folding sections and series cover rows. Preserve [Android navigation](0123-android-app-layout.md). The mock data and illustrative controls do not define new functionality.

## Alternatives

Letterpress alone keeps the traditional type but loses the cover lighting. Night Gallery alone emphasizes artwork at the expense of the preferred typography and list density.

## Consequences

Cover rendering must handle missing artwork, contrast and rendering cost. This pass leaves Clean, light Reading Room and the readers unchanged.

## Verification

Check warm, cool, pale and missing covers, long titles, larger text, legibility and scrolling. Verify theme isolation, library navigation, reading and listening actions, and both Android flavors. Record actual results and device gaps in the handoff.

## Open questions

None within this record's scope.
