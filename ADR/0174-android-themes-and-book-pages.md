# ADR-0174: Android gets Clean and Reading Room themes, and new book, library and series layouts

Status: Accepted
Date: 2026-12-11
Decision owner: Repository owner
Amended by: [ADR-0181](0181-android-reading-room-after-hours.md) (dark Reading Room presentation)
Amends: [ADR-0123](0123-android-app-layout.md) (screen layouts inside the tabs; the tab layout itself is unchanged)

## Context

On 2026-12-10 the owner said the Android title page "just looks like a blob of text" and asked to discuss a mobile Clean and Reading Room theme like the web's. He then added the Library tab: better formatting for the results, format chips that are not drawn on the cover, a star that is not grey, and series that show their book covers in a line.

Code observations on `main` (b4dfafc), not runtime tests:

- `TitlePage.kt` puts every part of a title (cover and author buttons, a facts line, synopsis, paper copies, rating, review, dates, Add to shelf, editions, audiobooks) as bare headings and text straight on the background, in one column.
- The app has one look: Material 3 with its own palette (`#0A0A0A` and `#4A9EFF`), close to but not the web's Clean tokens; System, Light or Dark; and an optional Material You palette. It uses the default Material typography and bundles no fonts.
- Library rows are `EntryRow`s whose last line is plain grey text such as `EPUB, 1 audiobook · Reading · ★ 4`.
- `GET /series` already returns `covers`: up to five titles in series order ([ADR-0100](0100-author-and-series-directories.md)), which Android does not read; it shows only `coverTitleId`.

Mockups (project files `android-title-page/`) showed three title page layouts in both themes, light and dark, two Library layouts and a series row with its covers in a line.

## Decision

The owner chose on 2026-12-10:

- **Two themes ("Lets do two themes").** Settings > Appearance offers **Reading Room** and **Clean**, kept per phone like the web's display preferences, separate from System / Light / Dark. Clean uses the web's Clean colours ([ADR-0079](0079-ui-sdk-only-web-interface.md) tokens in `apps/web/src/ui/tokens.css`); the Material You switch applies to Clean only. Reading Room uses the web's paper, bookcloth blue, ribbon and brass colours, a leather navigation bar and status bar strip, brass-cornered panels, and the web's Fraunces, IM Fell English and Source Sans 3 fonts, bundled as Latin subsets (SIL Open Font License; other scripts fall back to the system font). A phone that never chose starts on Reading Room, the web's default.
- **Reading Room controls are leather ("R2: leather controls", 2026-12-11).** After trying the first build in an emulator the owner found the cream page, see-through buttons and grey text "very hard to parse"; Clean was fine. Reading Room light uses darker ink, dim text and edges than the web's, and outlined buttons, filter chips, segmented buttons and the title page's icon actions are dark leather with cream lettering and a foil edge (the chosen chip or segment in bookcloth blue); search fields are white paper inside a dark edge. Rejected: white paper controls with a dark edge (R1).
- **Title page: centered cover with folded rows (layout C).** The cover centered at the top with title, authors, series, rating and reading status under it; full-width Read and Listen; a row of icon actions (Download, Add to shelf, Send, Reading log); then one panel of rows that open in place, each with a one-line summary when closed: About this book (open at first), Your reading, Formats, On paper. Every existing action stays on the page.
- **Library results: list with chips (L1).** Each book is a row inside a panel: cover, title, authors, series, then chips for each ebook format, audiobook and paper, the reading status, and the rating with a gold star. Nothing is drawn on the cover.
- **Series: covers in a line ("I like series, covers in a line").** Each series row shows its covers side by side from `covers`, with the book count, a finished bar and the series note; a `+N` tile stands for the rest.
- **Library header: one bar ("H1: one bar", 2026-12-11).** The owner found the Library tab lost too much room to the section buttons and an always-open search field. The tab's heading, section chips, search field and Filters/Sort/Refresh rows become one bar (leather in Reading Room): the section's name opens a menu of the other sections, then the count, then the section's tools as icons (Books: Filters with a dot when any is set, Sort with ascending and descending in its menu; Series: Show and Sort; Authors: Sort; Shelves: New shelf and Refresh; Coming soon: Show), then a search icon. The search field shows only while it is open or holds text. The library choice moves into Filters, and Books reloads by pulling the list down. Rejected: a header that scrolls away with the list (H2) and the sections as tabs inside the bar (H3).

## Alternatives

- Title page layouts A (hero and a card per section) and B (hero and tabs). Not chosen.
- Library cover grid (L2) or both with a switch. Not chosen.
- Reading Room only or Clean only. Not chosen.
- Library header H2 (scrolls away) and H3 (section tabs in the bar). Not chosen.
- Book numbers and a finished tick on each series cover need a number and finished state per cover, which `covers` does not send; left for a later, additive change.

## Consequences

- The APK grows by about 520 KB of fonts (one static file per weight: Android drew the variable files at their default ExtraLight or Black instance, found by the owner on 2026-12-11); the notices list them and their license text ships in `assets/licenses/`.
- Phones that never chose a theme change look on update: Reading Room, and Clean colours move to the web's.
- Screens outside the reader import `LitaraOutlinedButton` and `LitaraFilterChip` (`ui/theme/Controls.kt`) under Material's names, so new screens get the leather controls by importing those; the readers keep Material's.
- Section headings, panels and chips come from shared composables (`ui/theme/`), so other screens can adopt them; screens not touched here keep their current layout in both themes.
- No server or API change.

## Verification

- Planned: Android CI (`android` workflow, full and F-Droid builds, unit tests) compiles and passes; existing UI tests keep their tags (`title-rating`, `title-synopsis` and others stay on the title page). Library UI tests open the section menu (`browse-section-menu`) and the search icon (`browse-search-open`) first, and read the Filters and Sort state from the icons' descriptions.
- Not run here: the Android build or any device or emulator check, which this environment cannot do. The owner should look at the title page, Library and Series in both themes, light and dark, on a phone.

## Open questions

None within this record's scope.
