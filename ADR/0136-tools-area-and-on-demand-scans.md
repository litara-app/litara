# ADR-0136: Add a Tools area and on-demand scans for every library or one

Status: Accepted
Date: 2026-12-06
Decision owner: Repository owner
Amended by: [ADR-0146](0146-admin-links-together-at-the-sidebar-foot.md) (2026-12-08): Tools and Administration sit together at the sidebar foot under "Admin" as Upkeep and Setup; Metadata moves to Setup.

## Context

On 2026-12-06 the owner reviewed the Needs attention list from [ADR-0134](0134-needs-attention-list-for-scanner-questions.md)
and found it cramped: the answer buttons sit in different places, a "Same book" answer does not say what it does, and
the two files in a "same book" question could not be told apart (extension, path). The owner also asked whether fixing
work should live in its own top-level "Tools" area, as in BookOrbit, and whether scans can be triggered on demand, per
library.

Today Needs attention, Metadata and Recording repair are tabs inside Administration
(`apps/web/src/admin/AdminLayout.tsx`), which also holds users, libraries and integrations. A scan can be started only
from one library's own administration page (`POST /admin/libraries/{id}/scans`, with a `verify` option); there is no view
across libraries.

## Decision

On 2026-12-06 the owner chose the sidebar group for Tools and layout A (side by side) for the "same book" card, and asked that
values identical on both sides carry a green check as in option B. Decisions 1 to 3 below are accepted as written; 4 is
recorded as out of scope.


1. A **Tools** item in the main sidebar for administrators, with a count badge for waiting questions, replacing the badge
   on Administration. It holds Needs attention, Scans, Metadata and Recording repair, moved out of Administration.
   Administration keeps Users, Libraries and Integrations. The old `/admin/attention`, `/admin/metadata` and `/admin/repairs` addresses are removed without redirects, since nothing is in production (owner, 2026-12-06).
2. A **Scans** page lists each library with its last scan, its state, and "Scan" and "Full check" buttons, plus "Scan every
   library". It uses the existing scan endpoint; no new server behavior is required.
3. Every Needs attention card puts all answers bottom right, with one sentence per answer saying what it does, and shows
   both files for a "same book" question with their format and path. The layout is A in
   `design/mockups/needs-attention-and-tools.html`, with a green check and the word "same" on every value that is identical
   on both sides and "differs" on the others.
4. Duplicate books, Missing files and Chapter health (BookOrbit's other tools) are not part of this record; each needs its
   own backend query and a proposed ADR.

## Alternatives

- Keep everything under Administration and only fix the cards: least change, but fixing work stays buried beside user
  management, and there is still no cross-library scan view.
- A Tools tab bar at the top of the page instead of a sidebar group: closer to BookOrbit, but the sidebar already groups
  Libraries, Shelves and Sync, so a group is consistent with this app.
- Scheduled scans only: no new buttons, but waiting for a schedule is the problem being reported.

## Consequences

- Needs attention, Metadata and Recording repair move, so bookmarks and the web tests that use `/admin/attention` change.
- Non-administrators see no Tools item. The server still enforces library access on every route.
- Android is not changed. No `/api/v1` endpoint changes, so [ADR-0082](0082-api-compatibility-policy-and-enforcement.md)
  is unaffected.
- Scanning every library at once could load a small server; "Scan every library" should start them one after another.

## Verification

Planned, none done unless stated: a Tools item appears only for administrators and shows the waiting count; the moved pages open under `/tools`, and the old
`/admin/attention`, `/admin/metadata` and `/admin/repairs` addresses no longer exist; a scan can be started for one library and for all,
a library already scanning cannot be started twice; every Needs attention situation shows its answers bottom right with a
sentence each; a "same book" card shows both files' format and path.

## Open questions

- Should "Full check" be offered to every administrator or only behind a confirmation?
