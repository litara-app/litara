# ADR-0147: Make semver releases with release-please

Status: Accepted
Date: 2026-12-08
Decision owner: Repository owner
Amends: [ADR-0129](0129-publishing-the-2-0-container-image.md)

## Context

[ADR-0129](0129-publishing-the-2-0-container-image.md) already publishes `edge` and `sha-<commit>` from `main`, and
`X.Y.Z`, `X.Y`, `X` and `latest` from a `vX.Y.Z` tag. On 2026-12-08 no 2.x tag existed (the newest tag was v1's
`v1.41.1`), so `ghcr.io/litara-app/litara-server:latest` did not exist yet, and nothing decided how version numbers or
release notes are made.

Code observations on 2026-12-08:

- The server reported a hardcoded `0.1.0-t003` (`apps/server/cmd/server/main.go`), on every build.
- Android had `versionCode = 1` and `versionName = "0.1.0"` as literals, and CI builds only debug APKs.
- A tag pushed with the workflow's `GITHUB_TOKEN` does not start other workflows, so a tag created by a bot would not
  run `container.yml`.
- `main` is merged with merge commits, and its commit subjects mix Conventional Commits with plain sentences.
- The `v1.41.1` tag is an ancestor of `main`.

## Decision

On 2026-12-08 the user chose release-please (a bot PR that proposes the next version and `CHANGELOG.md` from
Conventional Commits) over pushing tags by hand with generated notes. Implemented as:

- **Release PR:** `.github/workflows/release.yml` runs release-please on every push to `main`. It keeps one PR open that
  bumps the version and updates `CHANGELOG.md`, `version.txt`, `.release-please-manifest.json`, the server's
  `version` and Android's `versionName`. Tags are `vX.Y.Z` (no component prefix). Nothing is released until the owner
  merges that PR.
- **First version:** the manifest starts at `1.41.1`, the last v1 release, so the first changelog covers everything
  since v1. The commit that adds this setup carries a `Release-As: 2.0.0` footer, so the first release PR is 2.0.0;
  later bumps follow the commits.
- **GitHub Release:** created as a draft with its tag, then published with "latest" off, unless the repository
  variable `LITARA_RELEASE_IS_LATEST` is `true`. This keeps ADR-0129's rule that a 2.x Release must not become the
  latest while v1 servers that offer it as an update are still running.
- **Images:** `release.yml` calls `container.yml` with the new tag, which builds, smoke-tests and publishes `X.Y.Z`,
  `X.Y`, `X` and `latest`. A release build uses `X.Y.Z` as its base tag instead of `sha-<commit>`, so it cannot race
  the edge build of the same commit. A `v*` tag pushed by hand still publishes through the tag trigger.
- **Reported version:** release builds report `X.Y.Z`. Other builds report `X.Y.Z+edge.<commit>` (main) or
  `X.Y.Z+dev.<commit>`, from the `LITARA_BUILD` image build argument.
- **Android:** `versionName` follows the release. While a release PR is open, `release.yml` writes
  `versionCode = major*10000 + minor*100 + patch` (2.0.0 is 20000) on the PR branch, so both stay plain literals.
  Minor and patch must stay below 100.
- **Commits:** commit subjects follow Conventional Commits. `feat` and `fix` appear in the changelog and set the bump;
  `!` or a `BREAKING CHANGE:` footer makes a major release. Other subjects are left out of the changelog.

## Alternatives

- Manual `vX.Y.Z` tags with GitHub's generated notes from PR titles: no commit format to follow, but the owner picks
  every number and there is no `CHANGELOG.md`. Not chosen.
- A `release-as` entry in the config for 2.0.0: it would stay in force for every later release until removed by hand.
  The one-time commit footer is used instead.
- A personal access token so the release tag starts `container.yml` itself: one more secret to manage. Calling the
  workflow directly needs none.

## Consequences

Release PRs and the versionCode commit are made with `GITHUB_TOKEN`, so pull request checks do not run on them; they
only change version strings and `CHANGELOG.md`. The repository setting "Allow GitHub Actions to create and approve pull
requests" must be on. A merged release builds the image twice for the same commit (once as edge, once as the release).

The quality of the changelog depends on commit subjects. Commits that are not Conventional Commits are skipped, so
much of the rebuild history before this ADR will be missing from the 2.0.0 notes; the owner can edit the release PR's
`CHANGELOG.md` before merging.

Android APKs are versioned but still not built for release, signed or attached to Releases.

## Verification

Planned:

- After this merges, a release PR "chore(main): release 2.0.0" opens, with `versionName = "2.0.0"`,
  `versionCode = 20000` and the server version `2.0.0`.
- Merging it creates tag `v2.0.0` and a published GitHub Release that is not marked latest, and publishes
  `litara-server:2.0.0`, `2.0`, `2` and `latest` for amd64 and arm64.
- `GET /healthz` on an `edge` image reports `2.0.0+edge.<commit>`; from `2.0.0` it reports `2.0.0`.

## Open questions

- Should release APKs be built, signed and attached to each Release, and with which keystore? Undecided (ADR-0129).
- When should 2.x Releases become the repository's latest Release (`LITARA_RELEASE_IS_LATEST`)? Undecided (ADR-0129).
