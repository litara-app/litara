# ADR-0131: Serve the web reader from the application origin, neutralize book scripts, and allow turning it off

Status: Accepted
Date: 2026-12-04
Decision owner: Repository owner
Supersedes: [ADR-0071](0071-separate-reader-origin.md)

## Context

[ADR-0071](0071-separate-reader-origin.md) serves the reader document and engines from a second hostname so that code
running inside a book lands on an origin with no credentials, API or storage. It costs every installation a second
hostname, TLS certificate, proxy route and listener (`LITARA_READER_ADDR`, `LITARA_READER_ORIGIN`), and the web app
refuses to start without them. On 2026-12-04 the owner reviewed this cost against the alternatives: an opaque sandbox
(ruled out by measurement in ADR-0071), a same-origin reader with book scripts removed on the server, a Litara-owned
renderer, server-side page images, and no web reader.

The reader frame needs `allow-same-origin` because pristine Foliate reads its section frames' `contentDocument`
(ADR-0071). On the application origin that attribute makes the sandbox advisory: a script that runs in the frame can
reach the parent page, call the API with the user's session and read the CSRF token from the page. The protection then
rests on scripts in books never running.

Two kinds of book can run code:

- A valid book: EPUB 3 allows scripted content documents, and XHTML, SVG and FB2 can carry `<script>`, event-handler
  attributes and `javascript:` URLs. The reader CSP (`script-src 'self'`, no inline, no eval, no `blob:` scripts)
  already blocks these, and server neutralization adds a second layer.
- A crafted book that exploits a bug in Foliate, PDF.js or the browser (for example PDF.js CVE-2024-4367, a font that ran
  JavaScript inside PDF.js). Neither CSP nor neutralization reliably stops engine bugs. Under ADR-0071 such code ran
  without credentials; under this decision it runs with the reading user's session.

## Decision

On 2026-12-04 the owner chose the same-origin reader with server-side script stripping and accepted the remaining risk:
"We are going to accept the risk, note it in the readme, optionally allow disabling the web reader entirely (in admin
options and in server setup with a brief note about the potential issues)."

1. **Same origin.** The reader document and its pinned engines are served from the application origin under a fixed
   path. The separate reader listener and origin are removed. The frame keeps `sandbox="allow-scripts
   allow-same-origin"`, the response-header CSP on the reader document (no inline or eval script, no network origins),
   the credential-free MessageChannel bridge with origin, nonce, generation and byte-budget checks, and bundled engines
   with no CDN, all from [ADR-0067](0067-isolated-web-readers-and-bounded-comic-extraction.md).
2. **Scripts are neutralized on the server.** The web reader opens a server-made reader copy of an ebook instead of the
   original. The server removes the ability to run script from that copy. The original file is never changed and stays
   what downloads, OPDS, email delivery, KOReader and Android receive.
3. **The risk is accepted and documented.** The repository README and the operator documentation state plainly that
   code running inside a book can act as the reading user, and how to turn the web reader off.
4. **The web reader can be turned off** both by the operator in server setup and by an administrator in the web app,
   with a short note next to each control explaining the risk. When it is off, the web app offers no in-browser reading
   for the affected formats and the server does not serve the reader document or reader copies. Downloads and other
   clients are unaffected.

Later on 2026-12-04 the owner answered the follow-up questions, choosing from offered options:

5. **MOBI/AZW3 are read without neutralization** ("Read uncleaned"). Their HTML sits in compressed PalmDoc/KF8
   records the server does not rewrite, so the reader CSP is their only script protection. The README states this.
6. **The operator setting is a ceiling** ("Server is a ceiling"). `LITARA_WEB_READER=off` locks the web reader off and
   the administrator control shows it as locked. With `LITARA_WEB_READER=on`, the default, the administrator setting
   decides. New installs start with the web reader on.
7. **The comic reader is not covered by the switch** ("Leave comics on"). It shows server-extracted raster images and
   runs no book markup.
8. **Old reader settings are ignored with a warning** ("Ignore with warning"). When `LITARA_READER_ADDR` or
   `LITARA_READER_ORIGIN` is set, the server starts normally and logs one warning naming the unused variables. No
   separate-origin mode remains.
9. **PDF stays readable in the web reader** ("Keep PDF, scripting off"), with PDF.js scripting and eval turned off and
   PDF.js kept current. A PDF.js bug remains part of the accepted risk.

## Alternatives

- **Separate reader origin ([ADR-0071](0071-separate-reader-origin.md)).** Strongest available isolation for pristine
  Foliate; costs a second hostname, certificate, route and listener. Superseded by this decision.
- **Opaque sandbox.** Pristine Foliate cannot render in it (ADR-0071 measurement).
- **Litara-owned renderer or a Foliate fork.** Large ongoing work, and gives up the pristine engines of
  [ADR-0027](0027-web-reader-engines.md).
- **Server-rendered page images.** Strong isolation, but loses reflow, selection and accessibility.
- **No web reader.** Strongest and simplest, but drops the feature; kept available as the off switch.

## Consequences

- An installation needs one hostname. `LITARA_READER_ADDR` and `LITARA_READER_ORIGIN` stop being required.
- A book that gets code to run in the reader (an engine or browser bug, or a gap in neutralization) can act with the
  reading user's session: read their library and notes, and, for an administrator, change server settings or create
  accounts and credentials. This is the accepted risk. Instances with untrusted uploaders or untrusted book sources
  should turn the web reader off.
- MOBI/AZW3 in the web reader have one layer of script protection (CSP) instead of two.
- Neutralization must not move reading positions: EPUB CFIs count element children, so removing nodes would shift
  saved positions and annotations. Script-capable elements must be made inert in place rather than deleted.
- Reader copies are derived files: they live in the cache directory, are keyed by file version and neutralizer version,
  and can be regenerated.
- The Android reader host embeds the same `frame.html` and `bridge.js` ([ADR-0093](0093-android-reader-parity-with-the-web-reader.md)) with bytes it supplies itself. It does
  not use reader copies and its isolation is unchanged; changes to the shared engine files must keep its host working.
- Endpoints that serve bytes derived from books on the application origin (originals, comic pages, covers) become more
  sensitive, because the application origin now hosts reader content. They must never be renderable as active
  documents.
- [ADR-0067](0067-isolated-web-readers-and-bounded-comic-extraction.md)'s frame-isolation paragraph, which ADR-0071
  amended, is amended again by this record; its other controls stay in force.

## Verification

Planned:

- Real-browser tests in Chromium, Firefox and WebKit: EPUB, FB2, MOBI/AZW3 and PDF render from the application origin; a fixture
  book with `<script>`, event-handler attributes, `javascript:` links, SVG script and an `<iframe>` renders without
  running any of them, and a test hook proves no API request was made from the frame.
- Unit tests show neutralization keeps every element in place: CFIs taken on the original and on the reader copy match
  for a fixture with scripts in several positions, and saved positions and annotations from before the change still
  resolve.
- The original file's bytes and hash are unchanged after a reader copy is made; downloads and OPDS still return the
  original.
- PDF.js is configured with scripting and eval off; a test confirms a PDF with document JavaScript runs none of it.
- `LITARA_WEB_READER=off` cannot be overridden by the administrator setting, and the comic reader keeps working with
  the web reader off. Setting the old `READER_*` variables logs one warning and does not stop startup.
- With the reader turned off by either control, the reader document and reader copies return 404 or a problem
  response, the web app shows no read action for affected formats, and downloads still work.
- Original-file, comic-page and cover responses carry `X-Content-Type-Options: nosniff` and cannot be rendered as an
  active document on the application origin.
- The README and operator documentation describe the risk and the off switch.

Results on 2026-12-05, from the change that implemented this record (local machine, Windows; Playwright 1.65.1):

- Real browsers: `apps/web/tests/reader-isolation.spec.ts` passed 27/27 in Chromium, Firefox and WebKit. With the
  original bytes handed straight to the frame, a hostile EPUB (head and body scripts, an external script, `onload` and
  `onerror` handlers, a `javascript:` link, SVG script and `onload`, an `iframe srcdoc`, a meta refresh, an external
  image) rendered its text, ran none of it and made no `/api/` or outside request; the frame's own `fetch` to the API
  was blocked by its policy. The full end-to-end suite against the Go server (`scripts/web/e2e.sh`) passed 208 tests
  plus the 23-test administrator project on a rerun after one locator fix in a new test; the 17 skipped are
  Chromium-only tests. In all three browsers, EPUB opened from its reader copy with no request for the original and none
  from the frame to the API, the same hostile book opened through the server ran none of its code, and FB2, MOBI and
  AZW3 (made by Calibre) and PDF opened and kept saved places.
- Unit tests (`internal/readercopy`): EPUB CFIs taken on the original and on the reader copy of a hostile book match;
  the original's bytes and hash are unchanged; copies are deterministic; malformed or ambiguous documents (a CDATA
  section that HTML and XML read differently, unbalanced SVG, DTD entities) are refused rather than passed through; FB2
  in windows-1251 is transcoded. Existing e2e tests for saved positions, annotations and resume after a text-size change
  passed on the reader copy.
- PDF: `bridge.js` passes `isEvalSupported: false` and `enableScripting: false`; a PDF with an open action and a page
  action in JavaScript rendered with no dialog and no flag set, in all three browsers.
- The switch: Go integration tests show that `LITARA_WEB_READER=off` locks the setting (a PUT from an administrator
  leaves it off), that the reader document and reader copies return 404 when either control is off, and that the
  comic reader works with the reader off. The e2e administrator test turned the reader off in the web app and saw no
  Read action, the "turned off" page at `/read/...`, a working download, a 404 reader copy and a comic opening. Config
  tests show the old `READER_*` variables produce one warning and do not stop startup.
- Book-derived responses: a Go integration test checks originals (EPUB, PDF, CBZ), the reader copy and comic pages for
  `nosniff`, `Content-Security-Policy: sandbox; default-src 'none'` and a type that is not HTML, XML or script, and that
  comic pages are raster images; originals are also sent as attachments. Covers get the same header from the API
  middleware, which sets it on every `/api/v1` operation, and the existing cover tests reject SVG.
- Android: the shared `bridge.js` and `frame.html` are re-synced; `checkSharedReader` and the full and F-Droid debug
  builds passed. The Android reader was not run on a device or emulator for this change.
- Not tested: a TLS proxy or Caddy in front of the single hostname (the `scripts/t007` rehearsal still targets the old
  two-hostname layout), the container smoke script, real phones, and an instance upgraded from the two-hostname layout.

## Open questions

None within this record's scope. Names of the administrator setting, the reader-copy endpoint and the capability field
are implementation details for the change that builds them, within the API compatibility rules of ADR-0082.
