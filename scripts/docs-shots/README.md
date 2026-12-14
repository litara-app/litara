# Documentation screenshots

Repeatable screenshots of the real web app for the user guides in `docs/guides/`. Nothing is hand-captured: a script
builds a throwaway server, fills it with an invented library and drives a browser.

```sh
export LITARA_TEST_DATABASE_URL='postgres://USER:PASS@127.0.0.1:5432/postgres?sslmode=disable'   # superuser; database litara_docs is recreated
CHROME_PATH=/usr/bin/google-chrome \   # only when Playwright's own Chromium is not installed
  scripts/docs-shots/run.sh                       # every guide
  scripts/docs-shots/run.sh --guide library       # one guide
  scripts/docs-shots/run.sh --themes reading-room-light,clean-dark --out /tmp/options   # compare looks
```

Needs Go, Node, Python 3 with Pillow, ffmpeg and PostgreSQL. It takes about a minute (files must sit unchanged for
the 30 s stability window before a scan reads them) and uses port 8095.

## Pieces

| File | What it does |
| --- | --- |
| `generate_library.py` | Writes the demo library: ~99 titles by 22 invented authors (EPUB with series metadata, plus audiobook folders), covers drawn with Pillow. Everything is made up and deterministic. |
| `setup.mjs` | Signs in, creates and scans the library, then sets ratings, reading statuses and audio covers through the API. |
| `shoot.mjs` | Opens each shot in Chromium (1440×900, one theme per run) and writes PNGs. |
| `shots/<guide>.mjs` | The shots of one guide: file name, address, what to wait for, what to click first. |

## Adding screenshots to another guide

1. Add `shots/<guide>.mjs` exporting `shots` (copy `shots/library.mjs`). Files are written flat to
   `docs/guides/images/<guide>-<name>.png`. Keep shots sparse and frame a feature, not the whole window: `around` (a
   locator, or several framed together) or `clip` (a rectangle) crop the picture; see `shots/appearance.mjs`.
2. Reference them in `docs/guides/<guide>.md` with a relative path and real alt text:
   `![What the shot shows](images/<guide>-<name>.png)`.
3. If a page needs data the demo library lacks, add it to `generate_library.py` or `setup.mjs` rather than editing
   the screenshot. Keep it invented: no real titles, authors or covers.
4. Run `scripts/docs-shots/run.sh --guide <guide>` and commit the PNGs with the Markdown.

The docs build (`apps/docs/scripts/sync-content.mjs`) copies referenced images into the site and fails on a missing one.

Re-run after a visible UI change, since the pictures are of the app as it was. Pass `--themes` to change the look
(`reading-room-light` is the default; others: `reading-room-dark`, `clean-light`, `clean-dark`) and `--scale 2` for
sharper retina images (about three times the file size).
