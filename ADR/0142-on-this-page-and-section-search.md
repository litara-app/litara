# ADR-0142: Show what is on long settings pages and let search find their sections

Status: Accepted
Date: 2026-12-08
Decision owner: Repository owner

## Context

On 2026-12-07 the owner asked how people are meant to know everything on long settings and tools pages, and pointed
out that searching "scan" in "Search everything" finds the Metadata page but does not say what matched or take you to
it ("Full metadata scan").

Code observations on 2026-12-08, not runtime tests:

- Search (`apps/web/src/ui/Spotlight.tsx`) lists whole pages only, each with a hand-written keyword list. "scan" is a
  keyword of Metadata, Scans and Libraries, so the hit carries no section, no reason, and opens the top of the page.
- Settings › Devices, Settings › Notifications and each library's administration page cannot be found by search.
- The longest pages are Tools › Metadata (Sources, Libraries allowed to look up online, Field rules, Full metadata
  scan), each book library's administration page, Administration › Integrations and Settings › Email.

Three mockups were shown (https://claude.ai/artifact/VCDHiCnLdfDRw2VrbGZkDq): A, a sticky "On this page" contents
margin; B, folded sections with summaries; C, a contents plate at the top of the page. All three shared one search
design: section and setting results with a breadcrumb, the matched line and a deep link that rings the section.

## Decision

On 2026-12-07 (America/New_York) the owner chose option A:

- **Contents margin.** A long page wraps its content in `Contents` and each part in `ContentsSection` (`src/ui/contents.tsx`).
  Beside the page, a sticky "On this page" list names the sections in page order, each with a one-line summary of what
  is set inside ("2 on · Google Books first", "Last run … · 4 waiting"). A brass bar marks the section being read.
  Below 1100px wide the list sits above the page and wraps. A page with one section shows no list.
- **Section search.** `src/sections.ts` lists each long page's sections with an id, title, description and the labels
  of its settings. Search matches on those, lists the section under "Pages and settings" with its breadcrumb (Tools ›
  Metadata) and the line that matched with the query's words marked, and opens `<page>#<id>`. Library pages are
  listed per book library.
- **Arrival.** Opening `#<id>` scrolls to the section, focuses it and rings it in gold (the focus ring colour in Clean)
  for four seconds. A click in the contents margin scrolls without the ring.
- First pages: Tools › Metadata, each book library's administration page, Administration › Integrations and Settings ›
  Email, with Settings › Appearance's sections searchable. Devices and Notifications join search as pages.

## Alternatives

- **B, folded sections.** Most compact, but every setting is a click further away and the browser's find cannot see
  inside a closed card.
- **C, contents plate at the top.** Closest to a book's contents page, but it scrolls out of view.
- **Search by scanning the rendered page.** Not possible for pages that are not open, and would index data, not settings.

## Consequences

- Section titles and setting labels live in `sections.ts` as well as on the page. Page headings read their titles from
  it, and the Metadata page test checks every id and title; other setting labels can drift and need review.
- The margin takes 236px of width on wide screens.
- A section that a page does not show (the book drop on an index library) is left out of search.

## Verification

Completed 2026-12-08 in a cloud session: `npm run build` and `npm test` in `apps/web`; new tests in
`src/ui/contents.test.tsx`, `src/ui/spotlight.test.tsx` and `src/admin/metadataPage.test.tsx` cover the margin order
and summaries, the quiet contents click, section results with breadcrumb and marked snippet, the per-library entries,
and arrival at `#full-scan`. The margin, search results, arrival ring (light and dark) and the narrow layout were checked
in Chromium against the end-to-end server. Keyboard and screen reader use in a real
browser have not been checked.

## Open questions

None within this record's scope. Which further pages get a contents margin is a per-page choice under this decision.
