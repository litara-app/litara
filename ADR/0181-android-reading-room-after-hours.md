# ADR-0181: After Hours for Android Reading Room in dark mode

Status: Accepted
Date: 2026-12-11
Decision owner: Repository owner
Amends: [ADR-0174](0174-android-themes-and-book-pages.md) for dark Reading Room presentation only.

## Context

The Android theme uses bundled typefaces and shared panels. The owner liked the cover-derived backgrounds in Night Gallery and felt Letterpress typography better suited Reading Room. The combined After Hours prototype demonstrated both across Home, Books, title details and Series.

## Decision

On 2026-12-11 the owner approved starting the combined design after reviewing the prototype. Use its deep ink green ground, brass accents and warm lettering in dark Reading Room. Use IM Fell English for headings and book titles, Fraunces for prominent secondary type and Source Sans 3 for controls and metadata. Fade cover colors into the dark surface behind a featured book on Home and title details. Keep library and series lists visually stable across covers.

Retain the existing theme and mode selection, compact toolbar, centered title cover, actions, folding sections and series cover rows. Preserve [Android navigation](0123-android-app-layout.md). The mock data and illustrative controls do not define new functionality.

On 2026-12-11, after seeing it on the emulator, the owner asked for the prototype's progress bar and Resume and Listen
buttons on Home's featured book. In After Hours it shows the progress lines the server sends
([ADR-0177](0177-reading-progress-on-covers.md)), so the person's cover-progress choice applies, and it offers Resume
for a readable ebook and Listen for a recording. They open what the title page's buttons open. The rest of the
feature still opens the title page.

## Alternatives

Letterpress alone keeps the traditional type but loses the cover lighting. Night Gallery alone emphasizes artwork at the expense of the preferred typography and list density.

## Consequences

Cover rendering must handle missing artwork, contrast and rendering cost. This pass leaves Clean, light Reading Room and the readers unchanged.

## Verification

Check warm, cool, pale and missing covers, long titles, larger text, legibility and scrolling. Verify theme isolation, library navigation, reading and listening actions, and both Android flavors. Record actual results and device gaps in the handoff.

## Open questions

None within this record's scope.
