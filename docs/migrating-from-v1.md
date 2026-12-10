# Moving from Litara v1 to Litara 2.0

Litara 2.0 is a new server (Go, a new database and a new API) and a new Android app. It does not upgrade a v1 installation. You install 2.0 next to v1, point it at the same book folders, and move your clients over.

> **v1 is no longer supported.** There is no automatic importer for v1 data, and 2.0.0 ships without one ([ADR-0128](../ADR/0128-meeting-the-2-0-migration-requirement.md)). The path is a fresh 2.0 install that rescans your files, with your v1 install kept as a read-only record you can go back to. An importer may come in a later 2.x release.

## What carries over

| Data | Carries over? | How |
| --- | --- | --- |
| Book, comic and audiobook files | Yes | 2.0 indexes the same folders, read-only. Files are never moved or rewritten unless you turn on a metadata writer. |
| Metadata embedded in files (EPUB/OPF, ID3, M4B tags, comic info) and cover images inside files | Yes | Read again during the first scan. |
| `.opf` sidecars and `.cue` files next to books | Yes | Associated during the scan. |
| v1 `<book>.metadata.json` sidecars | **No** | 2.0 reads only `litara.json` / `*.litara.json`, with a different set of fields. A v1 sidecar is ignored. |
| Metadata you edited in the v1 web app (title, authors, series, tags, locked fields) | **No** | Stored only in the v1 database. Re-edit in 2.0 or use a metadata provider. |
| Users and passwords | **No** | Create accounts again in 2.0. Passwords are never transferred. |
| Reading progress (web reader and KOReader) | **No** | v1 positions use v1's reader locations. Reopen the book and go to your place. |
| Audiobook progress and completion | **No** | 2.0 positions are per recording file and version. |
| Read status, ratings and reviews | **No** | Re-enter them. |
| Annotations and highlights | **No** | Keep v1 running to look them up, or save them with the query below. |
| Shelves, smart-shelf rules and the reading queue | **No** | Recreate them. |
| Podcast subscriptions and episode progress | **No** | Subscribe again. |
| OPDS users, KOReader credentials, SMTP settings, send-to-device addresses | **No** | 2.0 uses new per-device credentials. Set them up again (see "Clients"). |
| Book-drop folder | **No** | Files waiting in v1's drop folder are not carried over. 2.0 has its own book drop (`/bookdrop`, see [setup](operations/setup.md)): move them there and import them into a managed library. |

## Before you start

1. **Back up v1.** Stop nothing yet. Save a database dump and your compose file:

   ```sh
   docker exec litara-postgres pg_dump -U postgres -Fc litara > litara-v1.dump
   cp docker-compose.yml docker-compose.v1.yml
   ```

   2.0 does not change your book folders, but back them up anyway.

2. **Save the personal data you care about.** v1 has no export for progress, shelves or annotations. These read-only queries copy them to CSV files. They were written against the last archived v1 schema, so a very old v1 may differ.

   ```sh
   q() { docker exec -i litara-postgres psql -U postgres -d litara -c "\copy ($1) to stdout with csv header"; }
   q 'select u.email, b.title, r."readStatus", r.rating, r."reviewText" from "UserReview" r join "User" u on u.id=r."userId" join "Book" b on b.id=r."bookId"' > v1-reviews.csv
   q 'select u.email, b.title, p.source, p.percentage, p."lastSyncedAt" from "ReadingProgress" p join "User" u on u.id=p."userId" join "Book" b on b.id=p."bookId"' > v1-progress.csv
   q 'select u.email, b.title, a."currentFileIndex", a."currentTime", a."completedAt" from "AudiobookProgress" a join "User" u on u.id=a."userId" join "Book" b on b.id=a."bookId"' > v1-audio-progress.csv
   q 'select u.email, b.title, a.type, a.text, a.note, a.color, a."createdAt" from "Annotation" a join "User" u on u.id=a."userId" join "Book" b on b.id=a."bookId"' > v1-annotations.csv
   q 'select u.email, s.name as shelf, s."isSmart", b.title from "Shelf" s join "User" u on u.id=s."userId" left join "BookShelf" bs on bs."shelfId"=s.id left join "Book" b on b.id=bs."bookId"' > v1-shelves.csv
   ```

3. **Pick a hostname.** 2.0 serves the app and its book reader from one hostname behind HTTPS, for example `books.example.com` (the reader is under `/reader/`, [ADR-0131](../ADR/0131-same-origin-web-reader-with-neutralized-books.md)). See [TLS and origins](operations/tls-and-origins.md) and the [Caddy setup](operations/caddy.md). Read [Web reader security](../README.md#web-reader-security) to decide whether to keep reading in the browser on.

4. **Check your hardware.** The 2.0 image is built for linux/amd64 (x86-64) and linux/arm64. Both pass the same smoke test in CI. The amd64 build has had far more real use.

## Option 1: run 2.0 next to v1 (recommended)

Nothing about v1 changes, so you can go back at any time.

1. **Get the image.** Use `ghcr.io/litara-app/litara-server:2.0.0` for a release, or `:edge` to follow `main`. The compose file reads the image name from `LITARA_IMAGE`, so set `LITARA_IMAGE=ghcr.io/litara-app/litara-server:2.0.0` and run `docker compose pull`. You can also build the image yourself from a checkout of this repository:

   ```sh
   docker build -f deploy/Dockerfile -t litara-backend:dev .
   ```

2. **Configure.** Use [deploy/compose.yaml](../deploy/compose.yaml) as the starting point, in its own folder and with its own Compose project name so it cannot touch v1's containers or volumes. Set:

   | Setting | Value |
   | --- | --- |
   | `LITARA_MEDIA_DIR` | The same host folder v1 mounts as `/books`. 2.0 mounts it read-only at `/media`. |
   | `LITARA_DB_PASSWORD` | A new password. 2.0 has its own PostgreSQL container and volume; it never connects to v1's database. |
   | `LITARA_SECRET_KEY` | Generate with `docker run --rm --entrypoint ctl ghcr.io/litara-app/litara-server:2.0.0 gen-key`. Keep it out of Git and with your backups. |
   | `LITARA_SETUP_PASSWORD` | 12 or more characters, for the first-run setup screen. Remove it after setup. |
   | `LITARA_PUBLIC_ORIGIN` | Your HTTPS hostname, for example `https://books.example.com`. |
   | `PUID`, `PGID` | The owner of your host folders (`id -u`, `id -g`); default `1000`. The server runs as this user ([ADR-0159](../ADR/0159-puid-and-pgid.md)). |
   | `LITARA_HTTP_PORT` | Default 8080, which does not clash with v1's 3000. |
   | `LITARA_WEB_READER` | `on` (default) or `off`. See [Web reader security](../README.md#web-reader-security). |

   The shipped compose file publishes ports on `127.0.0.1` only. Put your reverse proxy in front, or change the bindings if the proxy runs on another host.

3. **Start it.** `docker compose up -d` starts PostgreSQL and the server, which applies the database schema itself when it starts. See [setup](operations/setup.md) for details.

4. **First run.** Open the app hostname, enter the setup password, create the administrator, and add a library pointing at `/media` (or a subfolder of it). The first scan reads every file; a large library takes a while, and books appear as they are found.

5. **Recreate people and state.** Under Admin > Setup, create the other accounts and give each access to the right libraries. Then rebuild shelves, ratings and read status, using the CSV files from "Before you start" as your list.

When you no longer need v1, stop it. Keep `litara-v1.dump` until you are sure.

## Option 2: replace v1 in place

Same as option 1, but on the same host and hostname, after stopping v1:

1. Take the backups above.
2. `docker compose -f docker-compose.v1.yml down` (without `-v`, so v1's database volume is kept).
3. Start 2.0 as in option 1. Point your reverse proxy at 2.0's port instead of v1's port 3000.

**To go back:** stop 2.0 and run `docker compose -f docker-compose.v1.yml up -d`. The v1 database volume was not touched.

## Automatic updates

v1 is published as `ghcr.io/litara-app/litara`, and 2.0 as `ghcr.io/litara-app/litara-server` ([ADR-0129](../ADR/0129-publishing-the-2-0-container-image.md)). No 2.0 image is ever pushed under the v1 name, so Watchtower, Diun and similar tools keep a v1 install on v1. Switching is always a deliberate edit to your compose file, following this guide. Do not point a v1 compose file at the 2.0 image and restart it: 2.0 cannot read the v1 database.

The v1 web app shows "update available" based on the repository's latest GitHub Release. 2.x releases are published without being marked latest, so v1 will not offer 2.0 as a routine update.

## Clients

**Web.** Open the new app hostname and sign in with the account created in 2.0. v1 bookmarks and saved logins do not apply.

**Android.** The 2.0 app is a new app (`com.litara`) and installs alongside the v1 app (`com.litara.mobile`); keep the old one until you have moved. Two builds exist: *full*, with Chromecast support, and *fdroid*, without any Google components. Until signed builds are published, install a debug APK from the `android-debug-apks` artifact of the **Android** workflow (pick `full` or `fdroid`). Debug builds install as `com.litara.debug` and are signed with a throwaway key, so a later signed release will not install over them; uninstall the debug build first. On first start, enter the **Server address** (your app hostname, for example `https://books.example.com`) and sign in. Downloads made in the v1 app are not transferred; download books again.

**KOReader.** In Litara, create a KOReader device credential for your account. In KOReader, set **Progress sync → Custom sync server** to your app hostname followed by `/1` (for example `https://books.example.com/1`) and log in with that credential. v1 KOReader credentials do not work. Progress synced from KOReader starts fresh.

**OPDS readers.** Create an OPDS credential in Litara and use `https://books.example.com/opds/v1` (OPDS 1.2) or `/opds/v2`.

**Send to e-reader.** Enter your SMTP server and recipient addresses again in Settings.

## If something goes wrong

- Books missing after the scan: the library folder must be inside `/media` (or a folder listed in `LITARA_EXTRA_MEDIA_ROOTS`). See [troubleshooting](operations/troubleshooting.md).
- Sign-in fails in the browser: check that `LITARA_PUBLIC_ORIGIN` matches exactly what you type in the address bar, including `https://`.
- An earlier 2.0 install with a separate reader hostname: that hostname and its proxy route are no longer used and can be removed, along with `LITARA_READER_ADDR`, `LITARA_READER_ORIGIN` and `LITARA_READER_PORT`. The server logs a warning while the old settings are still set, and starts normally.
- Anything else: v1 is still there. Go back as described above and open an issue.
