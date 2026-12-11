# ADR-0178: Android author pages get a new layout and online author lookup

Status: Accepted
Date: 2026-12-11
Decision owner: Repository owner
Amends: [ADR-0118](0118-android-editing-parity-and-background-annotations.md) (online lookups for authors), [ADR-0174](0174-android-themes-and-book-pages.md) (Authors list and author page layouts)

## Context

On 2026-12-11 the owner asked for two things on Android: "on android authors I need to be able to pull and update metadata", and "a redesign of the authors listing page and the author detail page".

Code observations on `claude/android-themes-title-page` (PR #255), not runtime tests:

- [ADR-0118](0118-android-editing-parity-and-background-annotations.md) left online lookups on the web as a building choice the owner had not made: Android edits author details and photos but does not search providers. The server already offers what the web's "Find author online" uses: `POST /authors/lookup`, `GET /authors/lookup/photo` and `POST /authors/lookup/apply` ([ADR-0102](0102-editable-lockable-author-data.md), [ADR-0106](0106-provider-text-and-images.md)).
- The Authors list was a row of letter chips and plain rows (initials or photo, name, "14 books · 3 series"). The author page put the photo, introduction, Continue, Follow, biography and every book as plain rows on the background, with Edit details as a button in the page.
- `GET /authors` sends one `coverTitleId` per author and, without a letter filter, `starts` (where each letter begins, [ADR-0152](0152-letter-jump-rail-for-library-and-authors.md)), which Android did not read.

Mockups (project files `android-authors/`) showed three list layouts, three page layouts and the lookup flow, in Reading Room light and Clean dark.

## Decision

The owner chose on 2026-12-11:

- **Authors list: rows with covers (LA).** Inside a panel, each author is a row with their portrait (a brass ring in Reading Room), their name, a plaque of counts ("14 books | 3 series": engraved brass in Reading Room, as on the web's author cards, a soft pill in Clean) and a fan of up to three of their covers. A letter rail down the right edge jumps to where a letter starts (tap or slide); a server that sends no `starts` keeps the letter chips, which filter.
- **Author page: centered portrait with shelves (DA).** Like the title page ([ADR-0174](0174-android-themes-and-book-pages.md) layout C): the portrait centered at the top, the name and plaque under it, Continue and Follow side by side, a folded About row (introduction, biography and their source, open at first), then each series as a panel whose heading opens the series and whose covers run in a line with their number and a tick on finished ones, then the books in no series as Library rows.
- **Pull and update metadata.** For administrators the page's bar has a menu with Find author online and Edit details. Find author online works as on the web: it lists each enabled provider's candidates (Hardcover, Open Library) in a sheet, saving nothing; picking one shows its photo and biography beside what is saved, nothing ticked; Use all ticks what the web's Use all ticks (not a value a person saved, not a locked one, the photo only when there is none); Apply saves the ticked values under the page's revision. An author with no introduction or biography offers Find author online inside About.

Choices made while building, for the owner to check:

- **`GET /authors` adds `covers`**: up to three of the author's titles by title (the first is `coverTitleId`'s title), each with `titleId`, `title` and the ebook or audio `medium`, as `GET /series` already does for five. Additive under [ADR-0082](0082-api-compatibility-policy-and-enforcement.md).
- **Series lookups stay on the web**, as do merging authors and the duplicates list; the mockup's "Merge with another author" was not built.

## Alternatives

- List LB (portrait cards, three across, like the web directory) and LC (contacts style, letter headings and compact rows). Not chosen.
- Page DB (portrait beside the name, books as the Library list grouped by series) and DC (Books / Series / About tabs). Not chosen.
- One cover per author from `coverTitleId`, with no API change. A fan of three needed the new field.

## Consequences

- Third-party clients see a new `covers` array on each author; older Android versions ignore it.
- The list computes each author's covers with the same ebook-or-audio test the series list uses, over the same visible titles.
- Android's author page no longer shows Edit details as a button; administrators find it in the bar's menu. UI tests open `author-menu` first.
- Reading Room portraits everywhere (Search results, the editor) get the brass ring.

## Verification

- Done in a cloud sandbox: `TestAuthorAndSeriesDirectories` (Postgres 16) checks an author's three covers in title order, the first being `coverTitleId`, and a one-book author's single cover; `go test ./internal/apicompat/` and `scripts/contracts/compare.py` pass with the updated baseline.
- Planned: Android CI compiles and runs the unit tests, including the lookup and apply requests (`BrowseTest`) and reading `covers` and `starts` with and without them.
- Not run here: the Android build or any emulator check. The owner should look at the Authors list (rail jumps, fan of covers), an author page in both themes, light and dark, and Find author online against a library with Hardcover or Open Library turned on.

## Open questions

None within this record's scope.
