# Litara

> **Litara v1 is no longer supported. Litara 2.0 is the way forward.** 2.0 is a rebuild with a Go server, a new web app and a new Android app. It is not an in-place upgrade: it uses a new database and does not read v1's. Your book files carry over; accounts, progress, shelves and annotations do not, and must be re-created. Read the [migration guide](docs/migrating-from-v1.md) before switching, and keep your v1 database backup.

**Documentation:** [litara-app.github.io/litara](https://litara-app.github.io/litara/), built from [`docs/`](docs/README.md) ([ADR-0135](ADR/0135-rebuild-the-documentation-site-with-fuma-docs.md)).

**Images.** 2.0 is published as `ghcr.io/litara-app/litara-server` for linux/amd64 and linux/arm64: `edge` follows `main`, version tags such as `2.0.0` come from releases. v1's `ghcr.io/litara-app/litara` is never updated to 2.0, so automatic updaters on v1 stay on v1 ([ADR-0129](ADR/0129-publishing-the-2-0-container-image.md)).

**Builds.** GitHub Actions validates and builds the server, web app, both Android flavors and the image on every pull request ([ADR-0127](ADR/0127-re-enable-github-actions-for-validation-and-builds.md)). Nothing is signed yet.

**Migration.** There is no automatic importer for v1 data. 2.0.0 ships with the manual path in the guide ([ADR-0128](ADR/0128-meeting-the-2-0-migration-requirement.md)); an importer may come later.

## Web reader security

Reading in the browser opens books inside the Litara web app. Books can contain code, and some are made to attack the
reader. Litara blocks it in layers ([ADR-0131](ADR/0131-same-origin-web-reader-with-neutralized-books.md)): the reader
runs in a sandboxed frame whose policy allows no network access and no script but Litara's own; the server removes
scripts, event handlers, `javascript:` links and embedded frames from EPUB, KEPUB and FB2 books before the reader
shows them (your original files are never changed); and PDF.js runs with document scripting off.

The remaining risk is accepted: the reader shares the app's hostname, so a flaw in the reader, PDF.js or the browser
could let a book act as the signed-in person reading it, with their access to this server. **MOBI and AZW3 books are
not cleaned on the server** and rely on the browser's script blocking alone; PDFs rely on PDF.js.

If people you don't fully trust can add books, turn reading in the browser off: set `LITARA_WEB_READER=off` for the
server (an administrator then cannot turn it back on), or turn it off under Admin > Setup > Integrations. Downloads,
comics, audiobooks, OPDS, KOReader and the Android app keep working.

- [Work register](TASKS.md): integrated packages, ownership and remaining acceptance work.
- [T005 readiness review](research/t005/readiness.md): decisions and contracts needed before web implementation can be assigned.
- [T003 API contract](contracts/t003/README.md) and [T004 ingestion contract](contracts/t004/README.md): versioned wire schemas, persistence models and verification coverage.
- [Backend setup and checks](research/backend/README.md).
- [Android build instructions](apps/android/BUILDING.md).
- [Architecture decisions](ADR/README.md): accepted decisions and proposals awaiting user input.
- [Research and comparison](ADR/RESEARCH.md): existing Litara, BookOrbit, and the Android starting point.
- [Archived Litara](archive/litara-v1/README.md): the previous stack, preserved for reference.
- [Contributor and agent rules](AGENTS.md): ADR acceptance and enforcement.

The rebuild starts with a fresh database and API. It will support existing book folders and optional managed imports, PostgreSQL, NAS book storage with local application state, and editions/recordings beneath a title. Android development starts from `deranjer/bookorbit-android`, preserving Chromecast and Android Auto.

First-party backend/web work remains MIT. The Android application retains AGPL so its existing media work and contributor code can be preserved under their current license. Third-party licenses and notices remain applicable. See [ADR-0017](ADR/0017-separate-android-agpl-license.md), which replaces the earlier all-MIT direction.

The seven [Android audit reports](research/android/README.md) are preserved from the separate audit workspace. Read the [reconciliation](research/android/adr-reconciliation.md) for decisions that supersede their recommendations.

The backend foundation is net/http + Huma, sqlc/pgx, Goose, and River. The web reader will use pristine Foliate and direct PDF.js. Media inspection will use bundled native ffprobe, with FFmpeg bundled for explicitly designed media operations under [ADR-0028](ADR/0028-bundle-native-ffmpeg-tools.md). The passing [Go/WASM prototype](research/media-inspection/README.md) remains available for deferred follow-up testing.

Validate decision records with:

```powershell
pwsh -NoProfile -File scripts/Validate-Adrs.ps1
```
