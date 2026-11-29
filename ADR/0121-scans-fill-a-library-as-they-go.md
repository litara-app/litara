# ADR-0121: A scan fills its library as it goes, and the app shows that it is scanning

Status: Accepted
Date: 2026-11-28
Decision owner: Repository owner
Amends: [ADR-0119](0119-web-first-run-setup.md) (what setup does while the first scan runs)

## Context

The owner asked how a first scan of about 5,000 files would feel. Reading the scanner showed three problems.

- It hashed every new file before adding the first one, and books were only made at the end of the run.
- Setup showed a scanning screen until the scan had finished.
- A scan job had no time limit of its own, so it got the one meant for inspecting a single file (90 seconds with the
  default settings). A test with a short limit and a slow inspector reproduced the result: the scan stopped partway and
  stayed marked as running. Only one scan per library may be active, so that library could not be scanned again.
  Removing the limit alone would not work: the job library never recovers a job without a limit after a crash.

## Decision

On 2026-11-28 the owner asked:

> We need to work out this scan a little better. What if we are scanning 5k files? I don't want them to wait on the setup
> screen for all of that. Also can we progressivly add in files as they are scanned? And show a scan icon in the left
> menu on a library that is being scanned? And maybe show the total number of books in a library?

- **Setup does not wait for the scan.** It can be left at once.
- **Books appear while a scan is running.**
- **The left menu marks a library that is being scanned.**
- **The left menu shows how many books a library holds.** The owner said "maybe"; it was built.

The identity, stability and absence rules are unchanged ([ADR-0044](0044-fingerprint-moves-and-content-replacements.md),
[ADR-0050](0050-mounted-nas-reconciliation-and-stability.md)).

The owner did not decide the following. They are choices made while building, for the owner to check:

- New files are shown after every 25 files, or after 5 seconds when files are slow to read. The files of one recording
  folder are always read together, so an audiobook is not shown with only some of the files found in that scan.
- All audiobooks are added before any ebook. Before, every audiobook title existed before an ebook looked for a title to
  join; this keeps that order.
- A folder holding a file whose bytes match a missing file waits until every new file has been read, because only then
  can a move be told from a copy.
- Sidecar details, associated files and resolved metadata are still applied once, at the end of the scan. Until then a
  book shows what its own file says.
- A scan job may run for 24 hours. Whoever runs a scan holds a database lock named after it. Once a minute, and when the
  server starts, a run that is marked running but whose lock is free is closed as failed ("interrupted") and started
  again. What it had added stays. After three interrupted runs in a row, the next one waits for the schedule.
- "Books" means titles, counted as the library page counts them, not files. A title held in two libraries counts in each.
- A library counts as scanning while a run is queued or running, and during the wait for the follow-up scan.
- The web app asks for the library list every 3 seconds while a library is scanning and every 20 seconds otherwise. When
  a count or a scanning state changes, it reloads the title list.
- An empty library that is being scanned says so instead of "No titles match".
- Setup shows the files found and the books added so far, with **Open Litara** as the main button from the start. The
  "Scan now" button that ADR-0119's version offered after 90 seconds is gone.

## Alternatives

- Add everything at the end, with a progress bar. Nobody could use a large library until the whole scan had finished.
- Remove the time limit for scan jobs. A crash would then leave the library blocked for good.
- Cut a scan into short jobs. A verification pass, which re-hashes every file, would start over in every piece unless it
  also stored its position.
- Push changes to the browser instead of asking for them. More machinery for the same result at this size.

## Consequences

`GET /api/v1/libraries` gains two optional fields, `titleCount` and `scanning` (an additive change under
[ADR-0082](0082-api-compatibility-policy-and-enforcement.md)). Other responses that carry a library leave them out. The
database does not change. The scanning state reads the job library's table, to see a follow-up that is waiting.

A long scan holds one of the two scan workers, so with two large scans running, other libraries wait. Each running scan
also uses one extra database connection. Reading a large library from slow storage still takes as long as reading its
files; it is now usable meanwhile.

## Verification

Done on 2026-11-28:

- A job test with a one-second default limit and a slow inspector. Before the change, one of four files was added and the
  scan stayed marked as running; after it, all four were added.
- Scanner tests: books can be seen while files are still being read, and no recording has only some of its two files; an
  interrupted run is closed, and the third in a row is not restarted at once; a scan that is still working is not taken
  for interrupted, and a second executor of the same run does nothing.
- A server test that the library list counts the same titles as the title list, and reports a queued scan.
- Web tests: setup can be left while the scan runs; how often the app asks, and when it reloads the title list.
- Every server test without cached results, the web typecheck and unit tests, the API compatibility and contract
  checks, and the browser end-to-end tests (214 passed, 17 skipped).
- In the desktop app's built-in browser, on a Docker Compose install with 5,000 generated EPUBs and 100 three-part
  audiobooks: setup was left at once; the menu count and library page grew without a reload; the first scan took 11
  seconds and the follow-up added all 5,300 files in 2 minutes 10 seconds. With 1,172 books in and the scan running, the
  library list answered in 4 ms and a page of titles in 15 ms.
- In the same install the server was killed while adding 1,500 more files. After restarting it closed that run as
  interrupted, ran a new one and reached 6,800 files, with no path listed twice.

The generated files were tiny and on a local disk, so those times say nothing about real books or network storage. Not
verified: a NAS, a slow or very large single folder, a verification pass seen through to its end on the large install,
two large scans at once, and a crash of the machine rather than of the server process.

The collapsed sidebar was found broken during this check: the title page used the same style name for its buttons, since
the first version of the web app, so the sidebar's icons ran off to the side. The title page's style was renamed.

## Open questions

None within this record's scope.
