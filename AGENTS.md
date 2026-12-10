# Litara rebuild instructions

## Sources of truth

- The active project is a fresh Litara rebuild with a Go backend.
- Read `TASKS.md` for external-agent assignments, write scopes, and handoff requirements. Only the coordination owner updates that register. Workers write their own `handoffs/Tnnn.md`, stay within the assigned package, and do not accept ADRs or claim another agent's work. A separate clone/worktree must start from a committed rebuild checkpoint; uncommitted root decisions are not available through Git pull.
- T003 assignment source is `handoffs/T003-assignment.md`; its shared wire contract/model/fixtures live in `contracts/t003/`. Read both before implementation. The register identifies the committed start point and exclusive ownership.
- Architectural decisions live directly in `ADR/`. Read `ADR/README.md` and relevant accepted ADRs before designing or changing behavior.
- `archive/litara-v1/` is historical reference, not the active application. Do not modify, build, format, or include it in active dependency discovery unless the user explicitly requests archive work. Archived agent instructions apply only to historical reference work.
- The Android starting point is `deranjer/bookorbit-android`, not the archived Expo application. Preserve its Chromecast and Android Auto work; see ADR-0005.

## ADR enforcement

- Before implementing an architectural choice, find an accepted ADR that authorizes it. If none exists, write a proposed ADR and ask the user for the actual decision. Continue independent work while awaiting the answer.
- Only explicit user choices may move an ADR to Accepted. Recommendations, elapsed time, and proposals are not approval.
- Record the user's decision promptly, including context, alternatives, consequences, and concrete verification requirements. Do not turn unresolved subquestions into accepted decisions.
- A change that conflicts with an accepted ADR requires a new proposed superseding ADR and user acceptance before implementation. Preserve the old decision, mark it Superseded, and link both directions when the replacement is accepted.
- Use sequential four-digit IDs and the template in `ADR/TEMPLATE.md`. Keep the index synchronized. Proposed ADRs must identify their open questions.
- Each architectural change must identify its governing ADR in its PR description (or handoff when no PR is requested). Review must check actual behavior against that ADR; the structural checker cannot infer architectural compliance.
- Run `pwsh -NoProfile -File scripts/Validate-Adrs.ps1` after ADR edits. CI validates structure and the decision index; it does not approve decisions.
- React/TypeScript with UI SDK only (ADR-0079 supersedes ADR-0010; Mantine is removed), the first-release scope, local login with library access, an open versioned API, revision-aware resume conflicts, and a modular Go application with durable PostgreSQL-backed jobs are accepted. Android belongs in `apps/android/`. ADR-0024 selects net/http + Huma, sqlc/pgx, Goose, and River core. ADR-0027 selects pristine Foliate plus direct PDF.js for web while preserving Android's reader initially. ADR-0028 selects bundled native ffprobe/FFmpeg executables. ADRs 0031–0043 now select the T003 account/auth/API/offline/progress/readiness policies. Implement their concrete contract under `contracts/t003/`; do not silently choose unresolved ingestion, binary/platform, conversion or production policies.

## Release and CI

- GitHub Actions is on (ADR-0127, superseding ADR-0064). Every PR must pass the `adr`, `contracts`, `backend`, `web`, `android` (full + fdroid) and `container` (amd64 + arm64 smoke) workflows. Workflows keep `contents: read`; only the container `publish` job has `packages: write`, only `release.yml` (release-please, ADR-0147) has `contents: write` and `pull-requests: write`, `android-release.yml` (ADR-0153) has `contents: write` to attach signed APKs to an existing Release, and only the `docs` workflow's `publish` job (ADR-0135) has `pages: write` and `id-token: write` to deploy the docs site to GitHub Pages.
- User documentation lives in `docs/` as plain Markdown (one `# Title` per file); `apps/docs/` renders it as the Fumadocs site (ADR-0135) and its build fails on a broken link. Every route in `apps/web/src/ui/guides.ts` needs a `docs/guides/<slug>.md`: add or update the guide when you add or change a page.
- Merges to `main` publish `ghcr.io/litara-app/litara-server:edge` and `:sha-<commit>`; a release publishes `X.Y.Z`, `X.Y`, `X` and `latest` (ADR-0129). Never push to v1's `ghcr.io/litara-app/litara` or move its tags.
- Releases come from release-please (ADR-0147): it keeps a release PR open, and merging it creates the tag, the GitHub Release and the images. Only the user merges a release PR. Do not edit `CHANGELOG.md`, `.release-please-manifest.json`, `version.txt`, the `x-release-please-version` lines or Android `versionCode` by hand.
- Write every commit subject as a Conventional Commit (`feat(web): …`, `fix(server): …`, `docs: …`, `ci: …`, `chore: …`); `feat` and `fix` appear in the changelog and set the version bump, and `!` or a `BREAKING CHANGE:` footer makes a major release. Merge commits are ignored.
- 2.x GitHub Releases are never the repository's latest Release unless the repository variable `LITARA_RELEASE_IS_LATEST` is `true`: v1 servers offer the latest Release as an update.
- 2.0.0 ships with the manual migration path in `docs/migrating-from-v1.md` (ADR-0128, superseding ADR-0063's gate). Do not promise data import that does not exist.
- Ask the user before signing anything, creating release tags or GitHub Releases (including merging a release PR), or publishing Android builds. Do not restore archived release workflows.
- The FFmpeg pins in `deploy/Dockerfile` and `.github/workflows/backend.yml` point at upstream autobuilds, which upstream deletes after a few weeks; a 404 there means moving both pins together.

## Research and implementation

- Use the existing Litara implementation and pinned BookOrbit/Android references in `ADR/RESEARCH.md` to compare concrete behavior. Distinguish code observations from advertised features and recommendations.
- Use Context7 MCP for current library, framework, SDK, API, CLI, and cloud documentation. Start with `resolve-library-id` unless an exact `/org/project` ID was supplied, then `query-docs` for each distinct concept. Do not use it for general programming questions or code review unrelated to platform APIs.
- Backend/web first-party work remains MIT; Android retains AGPL under ADR-0017, which supersedes ADR-0012. Preserve third-party licenses, notices, and provenance. MIT relicensing is no longer a prerequisite to Android reuse under AGPL. Restore missing reader/vendor notices at import. Do not copy AGPL Android/BookOrbit reader modifications into MIT web/backend source without compatible rights.
- Android plays specific recordings using stable opaque file/recording IDs and content versions. Audio positions are file/version plus millisecond offset with layout-change detection and revision-aware conflicts. Use bearer-authenticated app-to-server media and the preserved phone Cast proxy; rotating native refresh tokens have per-device revocable sessions. Completion belongs to editions/recordings with title history. Preserve full and Cast-free F-Droid build paths. Read ADR-0018 through ADR-0023 for boundaries and unresolved protocol details.
- Target the broad format matrix in ADR-0025; recognition is not full support. Keep explicit incomplete/unsupported capability states. ADR-0028 supersedes ADR-0026: use bundled native ffprobe for inspection and bundle FFmpeg for explicitly designed media operations. Automatic transcoding is not selected. Preserve original files. WASM testing is deferred research, not a production dependency or implementation blocker; keep its module/results separate from the application.
- ADR-0029 selects file/version-relative chapter starts with server-derived whole-recording times. Protect user edits, then prefer valid associated CUE over embedded chapters; generate clearly identified file-boundary markers when chapters are absent. ADRs 0039/0042 select incomplete-recording readiness and whole-source validation; T003 wire fields are specified in `contracts/t003/`. Real CUE association and ingestion policies remain T004 decisions.
- Never edit a released migration in `apps/server/migrations/`, including `00001_init.sql` (frozen baseline, ADR-0148). Every schema change is a new numbered migration (`00002_...` onward) that works on a database already holding data; check `main` and open PRs for the next free number. `migrations/frozen_test.go` fails on an edit.
- The `/api/v1` API must never break a third-party client (ADR-0082). `go test ./...` fails on a breaking change to the generated OpenAPI; read `apps/server/internal/apicompat/README.md` before changing an endpoint, never edit the snapshots by hand, and use `ctl api-baseline update` for an additive change.
- Avoid running old release workflows or hooks as part of the rebuild. Old deployment configuration is archived.
- Preserve secrets, signing keys, local books, and user data without adding them to Git. Do not restore pre-existing deletions unless requested.
- Verify changes with checks appropriate to their impact. State explicitly when runtime behavior or hardware behavior has not been tested.

## UI SDK

- Web UI is built with UI SDK only (ADR-0079). Do not add Mantine or another component library. Follow `design/DESIGN-LANGUAGE.md` and reuse `apps/web/src/ui/` components; the starting visual is `design/mockups/a3-ledger-collapsible.html`.
- Buttons and links that perform an action carry an icon beside the visible label (design/DESIGN-LANGUAGE.md section 5, "Icons on actions"). Never ship a bare-word action button.
- Before using UI SDK, follow the `ui-sdk` skill if it is installed and read `apps/web/node_modules/@ui-sdk/react/docs/llms.txt`.
- When building a new UI SDK component, also search `apps/web/node_modules/@ui-sdk/react/docs/core.md` by heading and read `apps/web/node_modules/@ui-sdk/react/docs/rendering.md`.

## T005 implementation checkpoint

- T001–T004 are integrated into main. T005 preparation is governed by accepted ADR-0065–0070, contracts/t005/ and handoffs/T005-assignment.md. Use the exact committed checkpoint supplied by the coordinator; do not reassign T003/T004 or start from their historical snapshots.
- T005 includes server/edition/reading/annotation/shelf work, shared and smart shelves, the new web app and reviewed recording repair. One owner holds the explicit brief scope; T006/server changes must wait or receive a written nonoverlapping scope. Android reader adaptation is separate.
- Historical note: GitHub Actions was disabled under ADR-0064 during T005. ADR-0127 has since re-enabled it, and ADR-0128 has removed ADR-0063's migration gate; see "Release and CI" below.

## T006 implementation checkpoint

- T005 merged in PR #85 at c65738a. T006 is governed by accepted ADR-0073-0076, contracts/t006/ (management and root-mounted protocol contracts), and handoffs/T006-assignment.md. Use the coordinator's immutable preparation checkpoint in TASKS.md. No worker is assigned by these instructions.
- One T006 owner holds the named backend/schema/contracts/web settings scope; T007 may not overlap. OPDS credentials and KOReader wire keys do not gain general API authority. Preserve library/account isolation on all acquisition/sync/delivery paths.
- Mail acceptance uses local test infrastructure and synthetic recipients only. Ambiguous SMTP submission never retries automatically. KOReader state remains separate from web/Android and completion, with conservative per-device baselines and retained candidates; never infer a revision from GET alone or silently replace it with last-write-wins.
- The release/CI/migration holds of ADR-0063/0064 were later superseded; see "Release and CI" below. Read the actual brief and scenario matrix before implementation; static preparation is not runtime/client success.

## T007 implementation checkpoint

- T001–T006 are integrated into main through PR #86 at `8de06b96c704bbf2a6067dc4df61a25401390393`. The T007 assignment supersedes earlier scope scheduling: use the exact coordinator-supplied committed `codex/t007-readiness` tip, `handoffs/T007-assignment.md`, `contracts/t007/` and `research/t007/`. No worker is launched by these files.
- User-selected T007 scope includes preserved Android ebook/PDF/comic reader adaptation, integration fixes, qualified metadata writers and release evidence. One owner has the brief's explicit Android/server/web/contracts/local packaging write scope. Existing T003–T006 policies/wire contracts remain authoritative; preserve AGPL Android versus MIT web/server, Cast proxy, both Android flavors and the same-origin web reader with neutralized books (ADR-0131, superseding ADR-0071's separate reader origin).
- Android uses emulators first; user-assisted NAS/KOReader/accessibility checks follow local work; actual Chromecast/network debugging is last. Physical phone/head-unit resources are not confirmed, and emulator/fake results cannot close physical gates. Actual renderer evidence is required for locator compatibility; do not relabel incompatible native locators with a web profile.
- Migration is separately reserved as T008, unassigned and not implementation-ready; ADR-0128 made it optional and removed it as a release gate. Production support, signing and Android distribution need explicit user decisions; T007 is not release authorization. Do not silently widen scope or overlap another runtime/schema owner. Historical root work and archive remain untouched.
