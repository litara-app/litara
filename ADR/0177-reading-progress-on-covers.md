# ADR-0177: Show reading progress as a foil line on covers, with a server default and a per-person choice

Status: Accepted
Date: 2026-12-11
Decision owner: Repository owner
Relates to: [ADR-0163](0163-reading-status-you-can-pick.md) (reading status), [ADR-0092](0092-record-reading-sessions.md) (reading sessions), [ADR-0109](0109-audiobook-listening-sessions.md) (listening sessions)

## Context

Covers in the library grid and on the title page say nothing about how far into a book the person is. On 2026-12-11 the
owner asked for a reading progress bar at the bottom of the cover, in the title details view and in the library view.
For a title held as an ebook and an audiobook (one combined title) that is being read and listened to at the same time,
he asked that by default the bar show whichever is further ahead, that an administrator can change that default, and
that each person can choose otherwise in their own settings.

The server already knows each place: reading sessions end with a fraction through the edition, the saved listening
place is a file and an offset inside a recording whose files have lengths, and a paper copy has a page reached and a
page count. Hardcover push (ADR-0170) already reads the latest fraction the same way.

Three looks were mocked up on the real app in the Reading Room (dark and light) and Clean themes: (A) a thin brass line
along the cover's bottom edge with no text, (B) an inset brass bar with a small percent tag, and (C) a dark band with
"Reading 62%" over a hairline.

## Decision

On 2026-12-11 the owner chose **A, the foil line**.

1. **The line.** A cover of a title the person is reading (status Reading, Re-reading or On hold) carries a thin brass
   (`--lt-foil`) line along its foot on a dark track, the length of the fraction read. The title page's cover has a
   slightly thicker line and, under the cover, a caption such as "62% · ebook (audiobook 41%)". Finished, unread, want to
   read and abandoned titles have no line. Library tiles (the shared `TitleTile`, so author pages too) and the title page
   show it.
2. **Where the fractions come from.** Ebook: the end of the latest reading session. Audiobook: the saved listening place
   (the offset plus the lengths of the earlier files, over all the files' length), else the end of the latest listening
   session. Paper: the page reached over the copy's page count, while the copy is being read. "Reading" is the ebook or
   the paper copy, whichever moved last; "listening" is the audiobook.
3. **Reading and listening at once.** When a title has both a reading and a listening place, a mode decides the bar:
   `ahead` (the default: whichever fraction is larger), `recent` (the one that moved last), `ebook` (reading), `audio`
   (listening), `both` (two lines, brass for reading above lilac for listening) or `off` (no bar at all). With only one
   place there is one bar whatever the mode, except `off`.
4. **Settings.** The administrator's default is a one-row table (`progress_bar_settings`, migration `00017`), set in
   Setup > Integrations > Progress on covers (`PUT /api/v1/admin/progress-bar`). Each person's choice is a row in
   `user_progress_bar` (no row: follow the default), set in Settings > Appearance > Progress on covers
   (`GET`/`PUT /api/v1/progress-bar`). The choice belongs to the account, unlike the other Appearance choices, so the
   Android app can use it too.
5. **Wire.** `TitleRow` (library lists) and `TitleDetail` (`GET /titles/{id}`) gain an optional `progress` object:
   `bars` (what to draw, in order) and the `ebook`, `audio` and `paper` fractions. It is left out when there is no bar.
   The server applies the mode, so every client draws the same bars.

## Alternatives

- **B, brass bar with a percent tag.** Shows the number on every tile, but adds a second tag to covers that already
  carry format tags.
- **C, dark band with words.** The most explicit, but covers the author line and is the loudest.
- **Deciding the mode in each client.** Would need every client to learn the setting and all three fractions; the
  server already has both.
- **A per-browser choice like the other Appearance settings.** The owner asked for a user setting; an account setting
  also reaches the phone.

## Consequences

- Additive `/api/v1` changes: the `progress` property on two responses and three operations; the OpenAPI baseline and
  `scripts/contracts/amendments.json` record them.
- Migration `00017_cover_progress.sql`: two new tables, working on databases with data.
- Library pages run one extra query for the titles on the page that are being read.
- Reading that only KOReader reports (no web or Android reading session) shows no ebook line, because KOReader's own
  percentage is kept apart. Reading done before reading sessions existed shows none until the next session.
- The Android app does not draw the line yet; the wire field and the account setting are ready for it.

## Verification

Completed on 2026-12-11:

- `TestCoverProgressBar`: no bar while unread; after a reading session and a saved place the title page and the library
  list both show one ebook bar at the session's fraction; another person sees none; the default starts `ahead`, only an
  administrator sets it, a person's choice wins, `off` hides the bar and `default` follows the administrator again.
- `TestCoverProgressBarAudio`: a saved place in the second file of a three-file recording gives the whole-recording fraction.
- `TestProgressFor`: each mode with both places, one place, paper versus ebook by recency, and finished titles.
- Web: `progress.test.tsx` (lines, labels, caption), theme and section tests; screenshots of the library, title page and
  both settings in the Reading Room and Clean themes.

## Open questions

- The owner asked for "whichever is further ahead" as the default and a user choice; the other choices (`recent`,
  `ebook`, `audio`, `both`, `off`) were proposed with the build and await his confirmation.
- Android: whether to draw the same line on its library list and title page (proposed as a follow-up).
