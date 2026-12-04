# ADR-0127: Re-enable GitHub Actions for validation and unsigned builds

Status: Accepted
Date: 2026-12-03
Decision owner: Repository owner
Supersedes: [ADR-0064](0064-pause-github-actions-until-release-readiness.md)

## Context

[ADR-0064](0064-pause-github-actions-until-release-readiness.md) disabled GitHub Actions for `litara-app/litara` on 2026-11-14 and required the user's explicit release-readiness decision before turning it back on. Since then every pull request has merged with zero checks, and verification has been local only.

On 2026-12-03 the user wrote: "Okay lets get a migration guide up, I'm ready to turn on CI again and actually build so I can deploy." That is the explicit decision ADR-0064 asked for, for CI and builds. It does not say anything about signing, release tags, publishing images or packages, or the migration release gate in [ADR-0063](0063-optional-legacy-data-import.md).

Before re-enabling, the workflows on `main` were audited as ADR-0064 requires. All four (`adr.yml`, `backend.yml`, `contracts.yml`, `android.yml`) have `contents: read` permissions, use no repository secrets, and publish nothing. No archived v1 release workflow is present on `main`. There was no workflow for the web app and none that builds the deployable container image.

## Decision

On 2026-12-03 the user chose to turn GitHub Actions back on so that the project is validated and built in CI again. This supersedes ADR-0064's repository-wide pause.

- Enable Actions for `litara-app/litara` in the repository settings.
- Run these validation and build workflows on pull requests and on pushes: ADR structure and index, contract fixtures, the Go server (gofmt, `go vet`, `go build`, `sqlc diff`, `go test ./...` against PostgreSQL with the pinned ffmpeg/ffprobe, OpenAPI parity), the web app (lockfile install, `tsc`, Vite build, Vitest), both Android flavors (lint, JVM unit tests, debug assembly of `full` and the Cast-free `fdroid`, and the check that `fdroid` resolves no Google Play services or Cast components), and the linux/amd64 container image from `deploy/Dockerfile` with the Compose smoke test.
- Workflows keep `contents: read` and use no signing keys or publishing credentials. Build outputs (unsigned debug APKs, the container image as a `docker save` archive) are kept only as short-lived workflow artifacts.
- Still not authorized by this decision: signing anything, creating release tags or GitHub Releases, pushing images to any registry, publishing Android builds, and restoring archived release workflows. Each needs its own explicit user choice. [ADR-0129](0129-publishing-the-2-0-container-image.md) proposes how the container image would be published.

ADR-0063's migration gate is unchanged. Turning CI on does not declare 2.0.0 shippable; [ADR-0128](0128-meeting-the-2-0-migration-requirement.md) proposes how the gate is met.

## Alternatives

- Keep Actions off and keep verifying locally: no automated checks on PRs, and no reproducible build to deploy from. Rejected by the user's request.
- Re-enable Actions including image publishing and release automation in one step: faster to a deployable tag, but the user has not chosen a registry, tag scheme, signing or how v1 users on `ghcr.io/litara-app/litara:latest` are protected from an automatic major-version switch.
- Re-enable validation and unsigned builds only, as selected: CI and deployable artifacts come back now, and every outward publishing step stays a separate decision.

## Consequences

Pull requests get real checks again. The Android and backend jobs take several minutes and download the pinned FFmpeg build and Gradle dependencies on every run. Failures that local runs on Windows missed (line endings, case-sensitive paths, Linux-only tooling) will now surface in CI and need fixing.

Branch protection is not changed by this decision. GitHub Releases, tags and registry packages from v1 are preserved.

## Verification

Planned: read back the repository Actions permissions and require `enabled: true`; open a pull request and require every workflow in this decision to run and pass on it; confirm no workflow has write permissions or uses a secret; confirm no tag, release or package was created.

## Open questions

None within this record's scope. Publishing, signing, release tags and the migration gate are tracked in ADR-0128, ADR-0129 and ADR-0063.
