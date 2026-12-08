# ADR-0146: Put every admin link together at the sidebar foot, as Upkeep and Setup

Status: Accepted
Date: 2026-12-08
Decision owner: Repository owner
Amends: [ADR-0136](0136-tools-area-and-on-demand-scans.md)

## Context

On 2026-12-08 the owner pointed out that the admin areas are split: Tools (and Sync) sit in the main sidebar list,
Administration sits at the foot beside the account row, and it is unclear what belongs in Tools and what in
Administration.

Code observations on 2026-12-08 (`apps/web/src/ui/Shell.tsx`, `src/admin/*Layout.tsx`), not runtime tests:

- **Tools** ([ADR-0136](0136-tools-area-and-on-demand-scans.md)) had eight tabs. Seven are work lists that fill up as
  files change: Needs attention, Scans, Duplicate books, Missing files, Details files, Chapter health, Recording repair.
  One, **Metadata** (online sources, API keys, field rules, full metadata scan), is configuration.
- **Sync** is not admin: its one page, Pending changes, is each person's own offline queue, and the top bar already
  shows a badge whenever something is waiting.
- **Administration** had Users, Libraries and Integrations, all set-once configuration.
- Nothing in the sidebar marked any of these as admin-only.

Three mockups were shown (https://claude.ai/artifact/P6vC8cfeMV4S7PVusmJXZy): A, an Admin block at the sidebar foot;
B, a headed "Admin only" section in the main list; C, a separate admin sidebar entered from one foot row.

## Decision

On 2026-12-08 the owner chose option A:

- **One Admin block at the foot.** For administrators, the sidebar foot shows a heading "Admin" with a brass key, then
  two rows: **Upkeep** (the Tools area, `/tools/*`, with the waiting-questions count as the brass pill) and **Setup**
  (formerly Administration, `/admin/*`). The main list above holds only reading pages. Members see no Admin block.
  There is still no divider between the Admin rows and the account row. In the collapsed rail the two icons sit under a
  small key, with the count on Upkeep's icon.
- **What goes where.** Upkeep holds the work lists. Setup holds what is set once: Users, Libraries, Integrations and
  Metadata, which moves from `/tools/metadata` to `/admin/metadata`. Each is one row; its parts are tabs on the page.
- **Admin pages say so.** Upkeep and Setup pages carry a small "Admin" line with the key above the page title, and
  search shows them as Admin › Upkeep and Admin › Setup (section crumbs read Admin › Setup › Metadata and so on).
- **Sync leaves the sidebar.** Pending changes stay in the top bar badge and are also reachable from the account menu.
- The page addresses `/tools/*` and `/admin/*` stay as they are; only `/tools/metadata` moves, and it redirects to
  `/admin/metadata` with its section anchor.

## Alternatives

- **B, a labelled "Admin only" section in the main list.** Closest to the old Tools group and one click to every admin
  page, but the sidebar grows long and the account row sits alone at the foot.
- **C, a separate admin sidebar.** Strongest separation, but a click to get in and out and two sidebars to maintain.
- **Keep the names Tools and Administration.** Least change, but the names did not say which was which.

## Consequences

- The reading sidebar is shorter, and admin links are in one predictable place beside "Administrator".
- Upkeep's sub-pages are a tab away rather than a sidebar row away.
- The page addresses still say `tools` and `admin` while the labels say Upkeep and Setup.
- Help text that said "Tools, Metadata" or "Administration" now says "Admin, Setup, Metadata" or "Admin > Setup".

## Verification

Completed 2026-12-08 in a cloud session: `npm run typecheck` and `npm test` in `apps/web`. New tests in
`src/App.test.tsx` cover the Admin group with Upkeep's count and Setup, its absence for members, and the old Metadata
address opening Setup › Metadata. The browser tests in `e2e/admin.spec.ts` and `e2e/integrations.spec.ts` now open
Setup from the sidebar; they were not run here.

## Open questions

None within this record's scope.
