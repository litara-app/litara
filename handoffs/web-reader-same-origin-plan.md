# Plan: same-origin web reader, neutralized books, and an off switch

Governing decision: [ADR-0131](../ADR/0131-same-origin-web-reader-with-neutralized-books.md) (supersedes ADR-0071;
ADR-0067's other controls stay in force). Read ADR-0131, ADR-0067, ADR-0027, ADR-0093 and ADR-0082 before starting.
This plan is not registered in `TASKS.md`; the coordination owner decides whether it gets a T number.

## Decisions already made (ADR-0131, items 5-9)

| Topic | Decision |
|---|---|
| MOBI/AZW3 | Read in the web reader **without** neutralization; the original bytes go to the frame and CSP is their only script protection |
| Off switches | `LITARA_WEB_READER=on\|off`, default `on`. `off` is a ceiling: the admin toggle is shown locked. With `on`, the admin setting decides |
| Comic reader | Not covered by the switch; keeps working when the web reader is off |
| Old `READER_ADDR`/`READER_ORIGIN` | Start normally, log one warning naming the unused variables; no separate-origin mode |
| PDF | Stays in the web reader with PDF.js scripting and eval off; verify both settings in code |

ADR-0131 has no open questions. Endpoint, setting and field names are yours to choose within ADR-0082.

## Step 1: Serve the reader from the application origin

Files: `apps/server/internal/webui/webui.go` and its tests (`webui_test.go`, `routes_test.go`),
`apps/server/internal/config/config.go` and `config_test.go`, `apps/server/cmd/server/main.go` (`readerServer`),
`apps/server/cmd/webserve/main.go`, and `apps/web/src/reader/host.ts`, `ReaderPage.tsx` and `ProofPage.tsx`.

- Serve `dist/reader` under `/reader/` from the `App` handler. Today that path returns 404 on purpose; change that.
  Keep `readerCSP` on every reader response, and change `frame-ancestors` to `'self'`. Keep the CSP `sandbox` header.
  Keep the existing reader rules: GET/HEAD only, `nosniff`, exact files only and never an HTML fallback.
- In `appCSP`, change `frame-src` to `'self'`. The SPA pages keep `frame-ancestors 'none'` and `X-Frame-Options: DENY`.
  Only reader documents may be framed, and only by the same origin.
- Remove the reader listener and `validateReaderOrigins`. If `READER_ADDR` or `READER_ORIGIN` is still set, start normally
  and log one warning naming them. `PUBLIC_ORIGIN` stays, because OPDS needs it, but is no longer tied to the reader.
- `/app-config.json` no longer returns `readerOrigin`. The host loads `/reader/frame.html` from its own origin and
  checks the handshake against `location.origin`.
- Keep `bridge.js` and `frame.html` working for the Android host (`apps/android/app/src/main/assets/reader-shared-host/`).
  Android copies them byte-for-byte, so build the Android app or run its tests after any change to them.

## Step 2: Server-side neutralizer (new package, e.g. `apps/server/internal/readercopy`)

- Input: an original file at a specific version. Output: a reader copy written to `CacheDir`, keyed by
  (file ID, content version, neutralizer version). Generate it on demand under a per-key lock; it can always be made
  again. Respect the ADR-0067 archive limits on entry count, expanded size and ratio.
- EPUB: rewrite only the XHTML, HTML and SVG entries; copy everything else unchanged (`mimetype` stays first and
  stored). **Never remove or add elements**, because CFIs count element children. Instead, make things inert in place:
  - `<script>` (HTML and SVG): set `type="text/x-litara-inert"` and empty the content, or keep it; the element stays.
  - Delete `on*` attributes; attributes do not count in CFIs.
  - Replace `href`, `src`, `xlink:href`, `action`, `formaction` and `data` values that use the `javascript:`, `vbscript:`
    or `data:text/html` schemes with `#`.
  - `<iframe>`, `<object>`, `<embed>`, `<frame>`, `<base>`, and `<meta http-equiv="refresh">`: remove the attributes
    that load or point anywhere, and keep the element.
  - Leave the OPF `scripted` property alone; it is information only.
- FB2: apply the same rules to its XML. FB2 has no scripts in normal use, so just make anything script-capable inert.
- PDF and MOBI/AZW3 get no reader copy: the frame keeps reading their originals. For PDF, confirm PDF.js runs
  with scripting off (`enableScripting: false`) and `isEvalSupported: false` in `bridge.js`, and fix it if not.
- Parse with a real XML/HTML tokenizer (`encoding/xml`, or `golang.org/x/net/html` for HTML), not regular expressions.
  Write back byte-preserving where you can. If an entry cannot be parsed, fail the whole reader copy (the reader shows
  an error and the download still works). Never pass the entry through unchanged.
- Tests: a fixture EPUB with scripts in the head, the body, between siblings, inside SVG and as handler attributes.
  Show that the element sequence is the same before and after, and that CFIs match. Show that the original's bytes and
  hash are unchanged. Cover an over-large archive and a malformed entry.

## Step 3: Reader-copy endpoint and web wiring

- Add an additive `/api/v1` endpoint that serves a reader copy by file ID and exact version, with range support, the
  same library-access checks as the original-file endpoint, `nosniff`, and
  `Content-Security-Policy: sandbox; default-src 'none'`. Read `apps/server/internal/apicompat/README.md` first and
  update the snapshot with `ctl api-baseline update`; never edit it by hand.
- Change `apps/web/src/reader/fileSource.ts` and `ReaderPage.tsx` so EPUB and FB2
  read from the reader-copy endpoint. MOBI/AZW3 and PDF keep reading the original. Saved positions and annotations keep using the original file's version.
- Check `reading`, `progress` and annotation code for anything that compares byte sizes or hashes with the file being
  read. The reader copy has a different size from the original.

## Step 4: The off switch

- Operator: `LITARA_WEB_READER` (`on` or `off`, default `on`; any other value is a startup error), parsed in `config.go`.
  `off` is a ceiling the admin setting cannot override.
- Administrator: a stored setting, following the pattern of `/admin/cover-settings` (`internal/covers`,
  `db/queries/covers.sql`, `httpapi/covers.go`): a Goose migration, sqlc queries, and an admin GET/PUT. The response
  says whether the operator has locked the setting.
- Capability: users who are not administrators need to know whether the reader is on. Add a field to an existing
  per-user or server-info response, or add a small read endpoint. Either way it is an additive API change.
- When the reader is off, `/reader/*` and the reader-copy endpoint answer 404 or a documented problem response. The
  web app hides the in-browser read action for EPUB, FB2, MOBI/AZW3 and PDF and keeps download. The comic reader is
  not affected. If someone opens
  `/read/...` directly, show a clear "turned off by the administrator" page.
- Admin UI: a toggle on the existing admin settings page using `apps/web/src/ui/` components, with an icon on the
  action (design/DESIGN-LANGUAGE.md section 5). Put a short risk note next to it, for example: "Books can contain
  code. The reader blocks it, but a flaw in the reader or browser could let a book act as the person reading it. Turn
  this off if people you don't fully trust can add books." When the operator has locked the setting, show that and
  disable the toggle.
- Setup: give the same note in `docs/operations/setup.md` next to the new variable, and as a comment next to it in
  `deploy/compose.yaml`.

## Step 5: Harden other book-derived responses on the app origin

Audit every handler that returns bytes from a book or a user upload: original files, comic pages, covers (including
covers extracted from ebooks), podcast artwork, paper-import templates, and anything else you find. Each must send
`nosniff`, a fixed safe `Content-Type`, and either `Content-Disposition: attachment` (for originals) or
`Content-Security-Policy: sandbox; default-src 'none'`. Covers already reject SVG (`covers_test.go`); confirm that comic
pages are only ever raster images. Add a table-driven test over these routes.

## Step 6: Tests

- Rewrite `apps/web/tests/reader-isolation.spec.ts` for ADR-0131. Run it in Chromium, Firefox and WebKit:
  - EPUB, FB2, MOBI/AZW3 and PDF render.
  - A PDF with document JavaScript runs none of it.
  - The hostile fixture runs nothing. Use a page-level flag the script would set, plus a network check that the frame
    made no `/api/` requests.
  - Forged bridge messages are rejected.
  - With the reader off, nothing renders, download still works and comics still open.
  - `LITARA_WEB_READER=off` cannot be overridden from the admin UI.
- Update `apps/web/e2e/http.spec.ts`, `devproxy.spec.ts` and `playwright.e2e.config.ts` to drop the second origin.
- Go: config parsing and errors, webui routes and headers, the neutralizer, the reader-copy endpoint's access control,
  and the switch combined from both sources.
- Run `go test ./...` (it includes the API compatibility check), the web unit and e2e suites, and an Android build.

## Step 7: Documentation and deployment

- `README.md`: add a short "Web reader security" section. Explain the accepted risk in plain words, say that MOBI/AZW3
  are not cleaned and rely on the browser's script blocking alone, link ADR-0131, and say how to turn the reader off.
- `deploy/compose.yaml`, `deploy/compose.caddy.yaml`, `deploy/Dockerfile`: remove `LITARA_READER_ADDR`,
  `LITARA_READER_ORIGIN`, port 8081 and the second Caddy route; add the off-switch variable with its comment.
- `docs/operations/setup.md`, `caddy.md`, `tls-and-origins.md`, `troubleshooting.md` and `docs/migrating-from-v1.md`:
  move to one hostname. Tell existing installs that they can remove the reader hostname and its proxy route.
- `AGENTS.md`: replace the remaining references to a separate reader origin with ADR-0131.
- Leave `scripts/t007/` and `research/` alone; they are historical evidence.

## Done means

- All the ADR-0131 verification items pass, and their results are written into the ADR's Verification section.
- CI passes: `adr`, `contracts`, `backend`, `web`, `android` (full and fdroid) and `container`.
- The PR description names ADR-0131 and says what was not tested. Production
  proxy and TLS behavior, and real devices, are probably not tested.
