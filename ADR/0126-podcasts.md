# ADR-0126: Podcasts

Status: Accepted
Date: 2026-12-03
Decision owner: Repository owner

## Context

[ADR-0011](0011-first-usable-release.md) deferred podcasts from the first usable release. On 2026-12-03 the owner asked
to "look at the podcast implementation that was in old litara code and get it moved over to the new codebase".

Old Litara (code observation of `archive/litara-v1/apps/api/src/podcast/`, its Prisma schema and
`apps/docs/docs/podcasts.md`):

- **Purpose.** Its docs describe it as an archive for podcasts that may disappear, not a full podcast client.
- **Feature switch.** An administrator turns podcasts on (`podcasts_enabled` server setting); otherwise every endpoint
  answers 403 and the menu entry is hidden.
- **One shared catalog.** `Podcast` and `PodcastEpisode` rows have no owner. Every signed-in user sees and can subscribe,
  change settings, download and unsubscribe every podcast. Only playback position (`PodcastEpisodeProgress`) is per user.
- **Subscribing** by RSS URL (`rss-parser`), with no address guard on the fetch. Episodes are keyed by
  `(podcast, RSS guid)`. Duration comes from `<itunes:duration>`.
- **Refresh** every `refreshIntervalMinutes` (15 min to 1 week, default 60) from a per-minute cron, with a shorter retry
  after failure, plus a manual "Refresh feed".
- **Downloads** go through an in-memory queue (2 concurrent) to `PODCAST_STORAGE_PATH/<podcast>/<episode>.<ext>`,
  with statuses not downloaded / pending / downloading / downloaded / failed. Only downloaded episodes play.
- **Policies** per podcast: download `MANUAL | ALL | LATEST_N`; retention `KEEP_ALL | KEEP_LATEST_N |
  DELETE_AFTER_LISTENED` (deleted once any user passes 95%).
- **Playback** on web (floating player, ±30 s, 0.5–2×) and the archived Expo app, saving position every 10 s and marking
  an episode listened at 95%. Streams use a short-lived query-string token.
- **Unsubscribe** keeps the row (`subscribed = false`) and optionally deletes the files.
- **Storage scan/import** (admin): links or creates records from audio files already in the storage folder.

The new codebase has none of this. It does have pieces a port would reuse: River jobs (`internal/jobs`), the cover
fetcher's public-address guard ([ADR-0086](0086-cover-replacement.md)), bearer media routes and the Cast proxy
([ADR-0020](0020-bearer-media-and-cast-proxy.md)), the web audio player (`apps/web/src/audio`), library grants
([ADR-0122](0122-library-creator-gets-access.md)) and the served-folder limit ([ADR-0120](0120-folders-the-server-may-serve-from.md)).

## Decision

On 2026-12-03 the owner was offered the questions below and answered:

- **Ownership: a podcast library.** Chosen "Podcast library": podcasts live in a library marked as a podcast library,
  and the existing library grants ([ADR-0122](0122-library-creator-gets-access.md)) decide who sees them, as for books.
  Downloads are stored under that library's root. Progress stays per account.
- **Permissions: viewers subscribe, managers edit.** Anyone granted the library can subscribe and play; settings,
  unsubscribing and deleting files need library-management rights.
- **Android: included now.** Server, web and Android ship podcasts together.
- **Extras: storage scan/import and OPML import/export** both come over in this step.
- **Follow-up choices (2026-12-03).** Asked about the first Android limits, the owner chose: no podcast bookmarks for
  now; episodes can be downloaded to the Android phone, with automatic download on Wi-Fi; and the recommended speed per
  podcast, reopening the last episode at launch, and keeping unsent places through restarts with a guard so a late
  place cannot undo later listening.

The owner did not decide the following. They are choices made while building, for the owner to check:

- Library grants carry no role, so "library-management rights" means an administrator, as for every other library
  setting today.
- A podcast library is a new library kind. Book scanning, imports and write-back skip it. Its root must be writable and
  inside a served folder ([ADR-0120](0120-folders-the-server-may-serve-from.md)). Files keep old Litara's layout,
  `<root>/<slug of the podcast title>/<episode guid with unsafe characters replaced>.<ext>`, with artwork as
  `cover.jpg` beside them, so an old Litara podcast folder can be pointed at and linked by a storage scan.
- Feed, artwork and episode downloads use the public-address guard of [ADR-0086](0086-cover-replacement.md), re-checked
  on every redirect, with time and size limits. Feed refresh and downloads are durable River jobs, not an in-memory queue.
- Carried over from old Litara: RSS subscribe, episodes keyed by RSS guid, refresh interval (15 min to 1 week, default
  60) with a shorter retry after failure, manual refresh, download policies `manual | all | latest_n`, retention
  `keep_all | keep_latest_n | delete_after_listened`, download statuses, manual download and retry, listened at 95%,
  unsubscribe keeping or deleting files. Only downloaded episodes play. `delete_after_listened` deletes once every
  account granted the library that has started the episode has passed 95%, rather than the first one to do so.
- Episodes play through bearer-authenticated media routes ([ADR-0020](0020-bearer-media-and-cast-proxy.md)) in the
  existing web player and the Android player; no query-string stream token. Position is milliseconds per episode,
  last write wins: episodes are single files with no layout changes, so the recording conflict model of ADR-0021 is not
  applied.
- Storage scan/import links audio files under `<root>/<podcast-dir>/` to episodes, and creates podcast and episode records
  for files that match none, as old Litara did.
- OPML import subscribes to each feed it lists that the library does not have; OPML export lists the library's
  subscriptions.
- Show notes are shown as plain text; feed HTML is never rendered.
- The API gains additive `/api/v1/podcasts` routes ([ADR-0082](0082-api-compatibility-policy-and-enforcement.md)).
- Web: a Podcasts page (subscribed, all, subscribe with OPML import, OPML export), a podcast page with its episodes, and
  the existing mini player bar playing one episode at a time with ±30 s and 0.5–2× (remembered in the browser). A
  podcast library's admin page offers the storage scan in place of book scans.
- Android: a Podcasts section in the Library tab and a podcast page. A downloaded episode plays through the same Media3
  session as audiobooks, so the notification, headset buttons, Android Auto's transport controls and the Cast proxy
  apply to it. Episodes have no bookmarks and are not browsable in Android Auto. Both flavors build the same podcast
  code.
- Places: the player sends an episode's place every few seconds and on pause, stop and end. Unsent places are kept in
  the account's folder on the phone and sent when the app opens or a network returns. Each carries `recordedAt`; the
  server keeps the place with the latest recorded time (a time ahead of the server counts as the server's now), so a
  place sent late is ignored rather than undoing listening done since. A place without `recordedAt` (the web) uses the
  server's time. Device and server clocks are compared, so a phone clock far behind can lose a place.
- Phone copies: a server-downloaded episode can be saved to the phone, in the account's scope, with the same resumable
  range download as audiobooks; one asked for follows the existing Wi-Fi-only download setting. A copy plays without a
  network (offline, the Podcasts section lists the copies) and is preferred over streaming. Saved copies stay until
  removed.
- Automatic download is a per-podcast switch kept on the phone. About hourly, only on an unmetered network with the
  battery and storage not low, it asks the server to download the newest 3 unfinished episodes it lacks (any account
  with access may), copies those the server has, and removes automatic copies that are finished, or that have fallen
  out of the newest 3 and were never started. A copy asked for by hand is never removed automatically.
- Speed per podcast is kept on each device (Android settings, the browser's storage on the web), not on the server. On
  Android the speed sheet's "remember" switch applies to the podcast; on the web each podcast keeps the speed last
  chosen for it.
- At launch the app reopens, paused, the episode played last on this phone when it was played after the last
  audiobook; it is skipped when finished, or when it can be neither streamed nor played from a copy.

## Alternatives

- **A shared server-wide catalog with an administrator switch (old behavior).** Simplest port; but every user sees and
  can change every subscription, which does not fit the library-grant model the rest of the rebuild uses.
- **Per-account subscriptions.** Private to each user; duplicates downloads when two users follow the same show unless
  episodes are shared underneath.
- **Stream from the publisher without downloading.** Lighter on disk, but defeats the archive purpose and makes the
  server a proxy for arbitrary hosts.
- **Android in the same step.** One release brings podcasts everywhere; the Android player work (Media3 session, Auto,
  Cast) is large and would delay the server and web part.

## Consequences

New schema (podcasts, episodes, per-account episode progress), new River job kinds, a new library kind or storage
setting, new web pages (podcast list, podcast detail with episodes) and a player entry point. Retention deletes files the
server downloaded itself; it never deletes book originals. Feed content is untrusted: titles and descriptions are shown as
text, and show notes HTML is sanitized or dropped.

## Verification

Done: server integration tests with real PostgreSQL for subscribe, refresh idempotence by guid, grants and manage
rights, download and ranged playback, progress and the 95% rule, download and retention policies, feed failures, OPML
import/export and storage scan; feed and OPML parser unit tests; the full server suite; API baseline update (additive
only); web typecheck and unit tests for the podcast pages and the storage scan; Android compile of both flavors and JVM
tests of the podcast client calls.

The follow-up adds a server test of the `recordedAt` guard (late place ignored, clock ahead treated as now), JVM tests of
the phone store (places across a restart, copies and versions, file names from IDs, automatic plan, choices), a web
test of speed per podcast, and both Android debug builds.

Emulator run (2026-12-03, Pixel Tablet emulator, full debug build, a separate local test server, NPR's Up First feed):
subscribe and episode list with artwork, server download, streaming with the place saved, saving a copy to the phone,
offline play of the copy with its places sent once the server was back, launch restore of the last episode (paused, at
its place), speed per podcast kept apart from the default and across a restart, and automatic download (the newest
copied, the next asked of the server and copied on the retry about five minutes later). The emulator clock was a month
behind; places still applied for that single device.

Not done: a job test that a download survives a restart; fetch-guard tests against a private address through the real
guard (tests allow private addresses to reach their local feed server); a browser check; two devices on one episode
(including a skewed clock); a physical phone; and Android Auto or Cast with an episode. These are to be done with the
owner.

## Open questions

None within this record's scope.
