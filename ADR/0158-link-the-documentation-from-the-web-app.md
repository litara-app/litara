# ADR-0158: Link the documentation and the source from the web app, with a guide mark on each page

Status: Accepted
Date: 2026-12-10
Decision owner: Repository owner
Relates to: [ADR-0135](0135-rebuild-the-documentation-site-with-fuma-docs.md) (the documentation site)

## Context

Nothing in the 2.x web app links to documentation or to the project's source ([ADR-0135](0135-rebuild-the-documentation-site-with-fuma-docs.md)
noted this). On 2026-12-10 the owner asked for a link to the main documentation page in the top bar, left of the
light/dark setting, a link to the GitHub repository there too, and links to the documentation for almost every feature,
on by default and switchable off in the administrator's settings, perhaps as an icon near each page title.

Three top-bar placements (two icon buttons; labelled "Docs" and "GitHub" links; one Help menu) and three per-page
styles (a brass "?" mark after the title; a "Guide" tag at the right of the header; a footnote line under the
description) were mocked up on the real app in the Reading Room and Clean themes, with the administrator's switch.

## Decision

On 2026-12-10 the owner chose the recommended pair: two icon buttons in the top bar and a brass mark after each page title.

1. **Top bar.** Left of the light/dark toggle, two icon buttons in the same style as the toggle and the notification
   bell: an open book that opens the documentation home (`https://litara-app.github.io/litara/`, ADR-0135's address)
   and the GitHub mark that opens `https://github.com/litara-app/litara`. Each has a tooltip and opens in a new tab.
   They always show.
2. **Guide mark.** A small outlined "?" directly after the title of every page that has a guide, muted brass in the
   Reading Room and the dim text colour in Clean. Its tooltip names the guide ("Guide: Reading stats") and it opens
   `<docs home>guides/<slug>` in a new tab. One map in the web app (`apps/web/src/ui/guides.ts`) gives each route's
   guide; a page that is not in the map shows no mark. `PageHeader` renders the mark, so tabbed areas (Settings, Setup,
   Upkeep) show the guide of the open tab.
3. **Switch.** A server-wide setting, on by default, stored in its own single-row table (migration `00008`). Any
   signed-in user reads it (`GET /api/v1/guide-links`); an administrator sets it (`PUT /api/v1/admin/guide-links`) in
   Setup > Integrations > Guide links. Off hides the guide marks for everyone; the top-bar links stay. The web app shows
   no marks until it knows the setting.

## Alternatives

- **Labelled "Docs" and "GitHub" links.** Easiest to notice, but take the most room and would have to collapse on phones.
- **One Help menu.** A single button, but the documentation is a click further away.
- **A "Guide" tag at the right of the header, or a footnote line under the description.** Clearer that they leave the
  app, but the tag sits away from the title and competes with page actions, and the footnote adds a line to every
  header and needs per-page wording.
- **A per-person setting instead of a server-wide one.** Not asked for; the owner asked for an administrator's switch.

## Consequences

- Two additive `/api/v1` operations; the OpenAPI baseline and `scripts/contracts/amendments.json` record them.
- A new table `guide_link_settings` (migration `00008_guide_link_settings.sql`), working on databases with data.
- The guide map is the list of feature guides the documentation site has to provide: ADR-0135's site must serve each
  slug under `guides/`. Until that site is published, the links reach the frozen v1 site, where the guide pages do not exist.
- Pages outside `PageHeader` (the title page, the reader, the player) have no guide mark.
- On screens 760px wide or less the GitHub button is hidden so the search box keeps its room; the documentation button stays.
- The Android app is unchanged.

## Verification

Completed on 2026-12-10:

- `TestGuideLinksSwitch`: the switch starts on, a member can read it but not set it, signed-out reads are refused, and
  an administrator's change reaches members.
- `apps/web/src/ui/guides.test.tsx`: the route map (including nested and parameterised routes), no mark for an unmapped
  page, the mark follows the switch, and `PageHeader` still renders outside the shell.
- Screenshots of the top bar, the guide mark and the Setup card in both themes.

## Open questions

- Whether a page's guide mark should wait until its guide is published on the documentation site (a per-guide
  "published" flag in the map), or show now as built. As built, every mapped page shows its mark.
