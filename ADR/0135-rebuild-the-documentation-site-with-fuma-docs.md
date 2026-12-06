# ADR-0135: Rebuild the Litara documentation site with Fuma Docs

Status: Accepted
Date: 2026-12-05
Decision owner: Repository owner

## Context

Litara 1.x shipped a Docusaurus 3.9.2 documentation site (`apps/docs/`, now under `archive/litara-v1/`), built and pushed to a `gh-pages` branch and published to GitHub Pages at `litara-app.github.io/litara`. That branch no longer exists on `origin` (checked 2026-12-05), but the site still serves the last published v1 build: it describes the v1 stack (NestJS API, JWT auth, book drop, podcasts, the Expo mobile app) and presents it as current. The live site is therefore frozen v1 content with no build path left in this repository.

Litara 2.0 has no documentation site at all. The user-facing v2 material is plain markdown in the repository: `docs/migrating-from-v1.md` and the `docs/operations/` pages, which self-describe as T007 rehearsal notes and "not a supported-release runbook". There is no docs CI workflow (CI covers adr, contracts, backend, web, android and container), nothing in the 2.0 web app links to user documentation, and the operator documentation that [ADR-0131](0131-same-origin-web-reader-with-neutralized-books.md) requires (the web-reader script risk and its off switch) has no home yet.

2.0.0 is being prepared for release under [ADR-0128](0128-meeting-the-2-0-migration-requirement.md) and [ADR-0129](0129-publishing-the-2-0-container-image.md), so v1 users who land on the frozen GitHub Pages site need a working path to 2.0. On 2026-12-05 the owner asked whether the documentation should move to Fuma Docs. Verified so far: Fuma Docs is actively maintained (`@fumadocs/ui` 16.5.0 on npm), its core packages are MIT-licensed (compatible with [ADR-0017](0017-separate-android-agpl-license.md)), it runs on several React frameworks, it supports a static export with built-in search that requires no hosted service, and it is used in production by teams such as shadcn/ui, Better Auth and Prisma.

## Decision

On 2026-12-05 the user accepted the proposed record, choosing each offered option: GitHub Pages for hosting, Next.js as the framework adapter, porting the existing 2.0 pages first, and replacing the frozen v1 pages with the 2.0 pointer.

1. **Site.** The user-facing documentation is rebuilt as a new first-party Fuma Docs application on Next.js in this repository (location `apps/docs/`), built as a static export. No hosted Fuma service is a dependency of the site; search works from the static build.
2. **Hosting.** The static export is served from GitHub Pages, replacing the frozen v1 build in place at `litara-app.github.io/litara`, so the existing URL keeps working and v1 readers arrive at 2.0 content instead of the frozen v1 stack description. Fuma Cloud and other static hosts were offered and declined.
3. **V1 pages.** The frozen v1 pages are replaced by 2.0 content. An end-of-support notice and the migration guide sit at the top of the site. Keeping the v1 pages under a `/v1/` path or side by side were offered and declined.
4. **Content.** The site is a view of the canonical markdown in the repository, not a second copy. The initial site ports `docs/migrating-from-v1.md` and the `docs/operations/` pages as the 2.0 core. The missing 2.0 user pages (setup, library management, reader, shelves, OPDS, KOReader, email delivery, mobile app, and an API reference from the server's OpenAPI document) are written as their scope is accepted. The archived v1 pages are not ported as content. Developer-facing material (README, ADRs, contracts, research, handoffs) stays in the repository and is not part of the public site.
5. **CI.** A `docs` workflow is added under [ADR-0127](0127-re-enable-github-actions-for-validation-and-builds.md) that builds the static export on every pull request and publishes it to GitHub Pages on pushes to `main`, keeping the `contents: read` permission convention of the other workflows.
6. **Theme.** The site follows `design/DESIGN-LANGUAGE.md` and the brand masters under `design/brand/`, including icons on action controls.
7. **Licensing.** Fuma Docs core is MIT; the implementation audits the finished dependency lockfile and keeps third-party licenses and notices visible per [ADR-0017](0017-separate-android-agpl-license.md).

## Alternatives

- **Keep Docusaurus.** The v1 Docusaurus app works, but it lives in the archive; reviving it means un-archiving a v1-era application and its toolchain. The owner asked for Fuma Docs instead.
- **MkDocs, VitePress or another static framework.** Equally capable static options with no specific advantage for this repository; not the framework the owner named.
- **Fuma Cloud or another SaaS host.** Offers managed hosting, but adds a third-party hosted dependency for public content when GitHub Pages already serves the docs today and needs no new secrets or accounts. Offered on 2026-12-05 and declined.
- **Serve the docs from the Go server or the web app.** Couples documentation to the application runtime; a static site keeps the runtime lean and the docs buildable without the server.
- **Status quo (repository markdown only).** Zero new infrastructure, but no searchable public site, and v1 readers have nowhere to land.

## Consequences

- A new Node/React application is added to the repository with its own dependencies and lockfile; every dependency is subject to the license audit above before merge.
- A new CI workflow joins the required pull-request gates under [ADR-0127](0127-re-enable-github-actions-for-validation-and-builds.md): every pull request builds the docs site.
- The GitHub Pages setting must be re-pointed to the new build output (branch or Actions deployment). The current site is an orphaned last-published build; re-pointing also removes that orphan.
- Documentation content must not fork: the site imports the canonical markdown from the repository, so one edit updates both the repository view and the published site.
- The operator pages on the site carry [ADR-0131](0131-same-origin-web-reader-with-neutralized-books.md)'s required notices: the web-reader script risk, who should turn the reader off, and how.
- The archived v1 Docusaurus app stays untouched in `archive/litara-v1/`, per the archive rules.

## Verification

Planned:

- The `docs` workflow builds the static export on a pull request and fails on broken links or an unresolvable content import.
- After publishing, `litara-app.github.io/litara` serves the new site; the introduction shows the end-of-support notice and links to the migration guide and the operations pages, and search returns results from the static build without any server.
- The dependency lockfile audit lists every first- and third-party package with its license, all compatible with ADR-0017, and the built site carries the required license and provenance notices.
- The repository README, the 2.0.0 release notes and the migration guide all point at the new documentation home.
- Porting adds no duplicate copies of `docs/migrating-from-v1.md` or `docs/operations/`: the site renders the repository files, and the repository files remain the only canonical source.

## Open questions

None within this record's scope. Which 2.0 user pages are written next, and when, is scoped separately as that work is planned. The Next.js version, the lockfile contents and the exact Pages deployment mechanism (branch or Actions) are implementation details of the change that builds the app, subject to this record's license audit.
