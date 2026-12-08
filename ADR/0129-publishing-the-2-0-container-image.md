# ADR-0129: Publish the 2.0 image under a new name and keep v1 users from being prompted

Status: Accepted
Date: 2026-12-03
Decision owner: Repository owner
Amended by: [ADR-0147](0147-semver-releases-with-release-please.md) (2026-12-08): release-please makes the version tags and Releases; release builds no longer push `sha-<commit>`.

## Context

[ADR-0127](0127-re-enable-github-actions-for-validation-and-builds.md) turned CI back on and builds the image from `deploy/Dockerfile` on every pull request, but kept it as a short-lived workflow artifact. To deploy from CI, the image has to be pushed to a registry.

v1 was published as `ghcr.io/litara-app/litara:latest` (see the archived `docker-compose.example.yml`), and its installs often update automatically. A 2.0 image under the same name would let those installs pull a server with a different database, different ports (8080 and 8081 instead of 3000), two required hostnames and none of their v1 data. [ADR-0128](0128-meeting-the-2-0-migration-requirement.md) chose a manual migration, so nothing may switch a v1 install to 2.0 on its own.

v1 servers also check `https://api.github.com/repos/litara-app/litara/releases/latest` (archived `apps/api/src/server/server.service.ts`) and show "update available", with that release's notes, whenever its tag is a newer version. On 2026-12-03 the latest release was `v1.41.1`. A GitHub Release `v2.0.0` marked as latest would therefore prompt every running v1 server to upgrade.

Until now the image was built and tested for linux/amd64 only.

## Decision

On 2026-12-03 the user chose:

- **Name:** publish 2.0 as `ghcr.io/litara-app/litara-server`. Never push a 2.0 image to `ghcr.io/litara-app/litara`, and never move its tags.
- **Tags:** a version tag the user creates (`v2.0.0`) publishes `2.0.0`, `2.0`, `2` and `latest`. Every push to `main` publishes `edge` and `sha-<commit>`. Pull requests build but never push.
- **Platforms:** build linux/amd64 (the default) and linux/arm64, each built and smoke-tested natively in CI, and published as one multi-platform image.
- **Credentials:** the publishing job uses the workflow's own `GITHUB_TOKEN` with `packages: write` on that job only. No other secret.
- **v1 notice:** tell v1 users that v1 is no longer supported and 2.0 is the way forward, through the 2.0.0 and last v1 GitHub release notes, the repository README, the v1 package page, and a final v1 release that shows an in-app notice. The final v1 release is archive work, done separately from the rebuild. It is explicitly requested by the user and does not change the rule that the rebuild never depends on the archive.

## Alternatives

- Same image name with new tags only: shorter, but tools that track version tags (Diun, Unraid, Portainer) could offer 2.0.0 to v1 users. Rejected.
- Release tags only, no `edge`: less noise, but no way for testers to run `main`. Rejected; the user wants `edge`.
- amd64 only: simpler, but excludes ARM NAS users. Rejected.

## Consequences

v1 users must edit their compose file to move to 2.0. That is wanted, since the move needs a fresh database anyway. GHCR packages are created private and must be made public once, by an organization owner, in the package settings.

Any GitHub Release named `v2.*` must not become the repository's "latest" release while v1 servers that do not know about 2.0 are still running, or they will show an upgrade prompt for an incompatible version. Create it with "Set as the latest release" turned off (`gh release create --latest=false`). The final v1 release is published as the latest release instead, and its in-app notice points to the migration guide.

The arm64 image runs FFmpeg's `linuxarm64` static build, which has had less testing here than the amd64 one.

## Verification

Planned:

- A pull request builds both platforms and passes the Compose smoke test on each, with no push.
- A push to `main` publishes `edge` and `sha-<commit>` as a two-platform manifest.
- A `v2.0.0` tag publishes `2.0.0`, `2.0`, `2` and `latest`.
- `ghcr.io/litara-app/litara:latest` still resolves to the last v1 digest.
- The repository's latest GitHub Release is not a 2.x release until the v1 notice release has shipped.

## Open questions

- Should the 2.0 image and the Android APKs be signed (for example with cosign or a release keystore)? Undecided; nothing is signed now.
- Should the GitHub Release for 2.0.0 ever become "latest", and when? Undecided. Until it is decided, keep `--latest=false`.
