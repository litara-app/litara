# ADR-0119: First-run setup in the web app, protected by an operator-set setup password

Status: Accepted
Date: 2026-11-28
Decision owner: Repository owner
Amends: [ADR-0031](0031-admin-provisioned-accounts-and-library-grants.md)
Amended by: [ADR-0121](0121-scans-fill-a-library-as-they-go.md) (what setup does while the first scan runs)

## Context

The first administrator could only be created with `ctl bootstrap-admin` on the server. The web app showed a sign-in
screen that nobody could pass on a new install. [ADR-0031](0031-admin-provisioned-accounts-and-library-grants.md) says
first-administrator setup is local and that any remote public setup flow needs a new decision.

## Decision

On 2026-11-28 the owner chose, from presented options:

- **Protection: a setup password set by the operator.** The operator sets it in the server settings before starting.
  Web setup stays off when none is set.
- **Steps: administrator and library.** The web screens create the first administrator, then optionally add a first
  library (folder, mode, metadata sources), give the administrator access to it and start the first scan. The library
  step can be skipped.

`ctl bootstrap-admin` stays. The rest of ADR-0031 stands: no public registration, new users have no library access, and
an administrator reads a library only with an explicit grant. The library step makes that grant as a stated part of the
step, for the account doing the setup.

Later the same day, while trying the new install, the owner added: "I need to be able to Browse for folders on the
server, I don't want to manually put in a path (or just need the option to browse, manual input is still okay)".

- **Library folders can be picked by browsing the server**, in setup and in Administration. Typing a path still works.

Also on 2026-11-28: "The first setup stepper will allow you to set the theme and the rest of the setup will keep that
theme. The default litara reading room theme font can be a bit difficult to read, give a few font options if they chose
reading room."

- **Setup starts by choosing the theme**, and the rest of setup keeps it.
- **The Reading Room offers a choice of lettering**, in setup and under Settings, Appearance.
- Shown the markup of a faded line, the owner added that "Text like this specifically when rendered can be a bit
  difficult to read". Faded text is now plain upright text in every lettering, Classic included. This also covers the
  line under a page title and the detail line under a series.

Also on 2026-11-28: "In the setup can we add a button that will test server write ability if the user selected managed?"

- **A managed library's folder can be tested for writing** during setup.

The owner did not decide the following. They are choices made while building, for the owner to check:

- The setting is `LITARA_SETUP_PASSWORD`. It must be 12 to 1024 characters, like account passwords; otherwise the
  server refuses to start.
- Setup works only while no account exists. Afterwards the setting has no effect and can be removed.
- Without sign-in, anyone who can reach the server can learn whether it has no account and whether web setup is on.
- Ten wrong setup passwords within five minutes pause further attempts. The count is per server and is reset by a
  restart.
- The setup request needs an allowed browser origin, like browser sign-in.
- The library step suggests the server's media folder (`LITARA_MEDIA_ROOT`) with the index mode. It names every folder the
  server may serve from ([ADR-0120](0120-folders-the-server-may-serve-from.md)) and warns about any other.
- When a scan finds new or changed files that are still settling, the server asks for one follow-up scan just after the
  library's stability time. A scan only notes a new file; a later one adds it once it has stayed unchanged
  ([ADR-0050](0050-mounted-nas-reconciliation-and-stability.md), unchanged), and the next scheduled scan is 15 minutes
  away. This applies to every scan, not only setup's. A follow-up never asks for another, so a file that keeps changing
  cannot cause a scan every half minute; files pending for other reasons, such as an unclear move, ask for none. The scan
  history lists a follow-up with the trigger `event`. Setup starts no scan of its own, and since
  [ADR-0121](0121-scans-fill-a-library-as-they-go.md) does not make anyone wait for either scan.
  The first version had the setup page start the second scan itself; the owner then found a new library empty after
  setup until they rescanned. The scan history showed that the page's scan never ran, which is what leaving the page
  before the wait ended does.
- Browsing lists folder names only, and only inside the folders the server may serve from (`LITARA_MEDIA_ROOT` and
  `LITARA_EXTRA_MEDIA_ROOTS`, [ADR-0120](0120-folders-the-server-may-serve-from.md)).
  Hidden folders and links are not listed, a path that leads outside through a link is refused, and one listing returns
  at most 1000 folders. A server without a media folder offers no browsing.
- Any administrator may browse, without a library grant, because choosing the folder of a new library comes before the
  grant. Folder names can reveal book titles. An administrator can already create a library on such a folder and grant
  themselves access ([ADR-0056](0056-shared-catalog-administrator-library-permissions.md)).
- Setup has three steps: look, administrator, library.
- Four lettering choices: Classic (the default, unchanged), Clearer labels, Book serif (Literata) and High legibility
  (Atkinson Hyperlegible). The last two families were already bundled for the reader
  ([ADR-0091](0091-bundle-open-licensed-reading-fonts.md)); OpenDyslexic, also bundled, is not offered here. The
  reader's own font setting is separate and unchanged.
- The theme and lettering are saved in the browser, like the theme before, not in the account. Another device starts
  with the defaults.
- The write test creates a new, uniquely named hidden file, writes a line to it and removes it. It never replaces a file,
  works only inside the folders the server may serve from, and is for administrators. It does not stop the library from
  being added. The button was first in setup only. On 2026-11-29 the owner wrote "I don't see a test write button in
  administration -> libraries", so it was added to the new-library form (for a managed library) and to a managed
  library's page.

## Alternatives

- A one-time code printed in the server log (recommended when asked): nothing to configure, but the operator must read
  the log. Not chosen.
- The first visitor creates the administrator: simplest, but a stranger who reaches a new server first can claim it.
- Administrator only, or also adding other users, as the steps.

## Consequences

A new install needs one more setting to use web setup. The setup password protects only the creation of the first
account. It travels in the request body, so the connection needs the same protection as sign-in. This adds four
`/api/v1` endpoints (an additive change under [ADR-0082](0082-api-compatibility-policy-and-enforcement.md)); the
database does not change.

## Verification

Done on 2026-11-28:

- Server tests: status, setup off without a password, a wrong password and its limit, the origin check, creation,
  refusal once an account exists and concurrent attempts.
- Web tests: the redirect, both steps, the second scan, skipping, an unreadable folder, mismatched and wrong passwords,
  the setup-off screen and the redirect once an account exists.
- In the desktop app's built-in browser, on a new Docker Compose install: administrator, a mistyped folder, the
  corrected folder, both scans, and 25 books in the library.

- Browsing: server tests for what is listed, paths outside the media folder, several allowed folders, the limit and who
  may browse; the link test also ran on Linux (Windows skips it). A web test covers picking, going up, cancelling and a
  path that cannot be browsed.

In the built-in browser, browsing was also used in setup and in Administration (including at phone size).
With ADR-0120 merged in: every server test ran without cached results, and in the browser a managed library under
`/library` was chosen by browsing during setup, its book downloaded and opened in the web reader.
A run without cached results also showed that the server did not serve the `/setup` address, so reloading that page
answered "not found"; Go had reused an earlier result of the test that checks this. It is fixed.

The look step, the lettering choices and the faded text were then checked by web tests and in the built-in browser on a
new install: High legibility applied through setup and into the app, and under Classic faded text was upright sans. The
Clean choice during setup is covered by a web test only.

The follow-up scan: a job test with the real queue (a settling file is added by the one follow-up; a file still
changing asks for no second one), which failed before the change; and in the browser, setup was left four seconds into
the scan, the server's follow-up ran 32 seconds after the first scan, and the library showed its 25 books without a
rescan. The write test: server tests (also on Linux, including a link leading outside and a folder without write
permission), a web test, and in the browser "read-only" for `/media` and success for `/library`.

Not verified: HTTPS, other browsers and a phone-sized screen during the whole flow.

Found while checking: in that install a `managed` library under `/library` was scanned, but downloading its book
failed. [ADR-0120](0120-folders-the-server-may-serve-from.md) records the owner's choice and the fix.

## Open questions

None within this record's scope.
