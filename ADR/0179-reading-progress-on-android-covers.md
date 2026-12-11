# ADR-0179: Draw the reading progress line on Android covers and offer the account's choice in Settings

Status: Accepted
Date: 2026-12-11
Decision owner: Repository owner
Relates to: [ADR-0177](0177-reading-progress-on-covers.md) (the web's foil line and the server's `progress`), [ADR-0174](0174-android-themes-and-book-pages.md) (Android themes and layouts)

## Context

[ADR-0177](0177-reading-progress-on-covers.md) put a thin brass progress line on web covers and made the server send
`progress` (the bars to draw and every place the reader has) on library rows and on `GET /titles/{id}`, applying each
account's choice for a title read and heard at once (`GET`/`PUT /api/v1/progress-bar`). It left Android out as a
follow-up. On 2026-12-11 the owner asked for the same thing on Android.

## Decision

The owner said "same thing on Android", so the look is the web's foil line and the settings are the web's.

1. **The line.** `BookCover` takes an optional `progress` and draws one line per bar along the foot of the cover on a
   dark track: brass for reading, lilac for listening (two lines when the account chose to see both). It is a thin
   overlay, 3 to 6 dp by cover width, with a spoken description ("62% read"). The title lists (library, search, series,
   author pages) pass `row.progress`; the book page passes the detail's `progress` and adds a caption under the cover
   ("62% · ebook (audiobook 41%)"). Lists that already carry no per-person state (shelf member lists, Home's continue
   reading) are unchanged.
2. **The choice.** Settings > Appearance gets "Progress on covers": Server default, Further along, Used last, Ebook,
   Audiobook, Both lines and No line, read and written through `/progress-bar`. It is the account's choice, so it is the
   same on the web and on other phones, unlike the look and the light or dark choice, which stay on the phone. The
   administrator's default stays a web setting.
3. **No new wire.** Android only reads the fields ADR-0177 added.

## Alternatives

- **Compute progress on the phone.** It would need every place and the choice on every list row; the server already has them.
- **A phone-only choice.** The owner asked for the same behaviour as the web, where the choice follows the account.

## Consequences

- Older servers send no `progress`, so no line is drawn and the setting is hidden (its read fails quietly).
- Finished, unread and abandoned titles have no line, as on the web.
- Reading reported only by KOReader shows no ebook line, as on the web.

## Verification

- `BrowseTest`: a title row and detail decode the server's `progress` and an older server's absence of it; the caption
  for each case; the list of choices matches the server's.
- Planned, in CI: the `android` workflow (full and fdroid) compiles the change; it could not be built in the cloud
  session that wrote it. Not yet checked on a phone or emulator.

## Open questions

None within this record's scope.
