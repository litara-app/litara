# ADR-0129: Publishing the 2.0 container image

Status: Proposed
Date: 2026-12-03
Decision owner: Repository owner

## Context

[ADR-0127](0127-re-enable-github-actions-for-validation-and-builds.md) turned CI back on and builds the linux/amd64 image from `deploy/Dockerfile` on every pull request, but keeps it as a short-lived workflow artifact. To deploy from CI rather than from a local `docker build`, the image has to be pushed to a registry.

v1 was published as `ghcr.io/litara-app/litara:latest` (see the archived `docker-compose.example.yml`). Its installs often update automatically. If 2.0 is pushed to the same name and tag, those installs would pull a server with a different database, different ports (8080 and 8081 instead of 3000), two required hostnames and none of their v1 data. [ADR-0063](0063-optional-legacy-data-import.md) lists protecting automatic container updates as an open question.

The image is built and tested for linux/amd64 only. Many home NAS units are amd64; some are arm64.

## Decision

Proposed only; nothing is selected. Recommendation, for the user to accept or change:

- Push to GitHub Container Registry under a new name, `ghcr.io/litara-app/litara-server`, so no v1 tag can ever resolve to 2.0.
- Push `edge` and `sha-<commit>` tags on every push to `main`; push `2.0.0` (and `2`) only from a release tag the user creates.
- Never move v1's `ghcr.io/litara-app/litara:latest`.
- Use the workflow's own `GITHUB_TOKEN` with `packages: write` on the publishing job only. No other secret.
- Keep linux/amd64 only until an arm64 build is tested.

## Alternatives

- Same image name with a `2` or `v2` tag only: shorter, but anyone on `latest` is one mistaken tag move away from an incompatible upgrade.
- Docker Hub: wider reach, but needs a separate account and token stored as a secret.
- No registry; build locally on the NAS: no publishing decision needed, but every deploy rebuilds FFmpeg and the web app on the NAS.

## Consequences

A new image name means v1 users must edit their compose file to move to 2.0. That is wanted, since the move needs a fresh database anyway. Packages created under the organization are private by default and must be made public to be pulled without signing in.

## Verification

After a choice: the publishing job runs only on `main` and on user-created tags, pushes only the chosen names, and has `packages: write` and nothing else; `ghcr.io/litara-app/litara:latest` still points at the last v1 digest.

## Open questions

- Which registry and image name?
- Which tags, and should `main` pushes publish `edge` at all?
- Is arm64 needed for the user's NAS?
- Should the package be public?
