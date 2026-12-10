# ADR-0171: Show the running version and check GitHub for newer releases

Status: Accepted
Date: 2026-12-10
Decision owner: Repository owner

## Context

On 2026-12-10 the owner asked: "I need to show version and show updates in litara as well. Using semver versioning."
The server already knows its version: release-please writes it into `cmd/server/main.go` for each release
([ADR-0147](0147-semver-releases-with-release-please.md)), and builds that are not a release append build metadata, `+edge.<commit>` for
images built from main and `+dev.<commit>` otherwise ([ADR-0129](0129-publishing-the-2-0-container-image.md)). Only `/healthz` and the
OpenAPI document reported it; no page did, and nothing told an administrator that a newer release existed.

The repository's latest GitHub Release is still v1 (v1 servers offer the latest Release as an update), so 2.x
releases are never marked latest. A check cannot use GitHub's "latest release" endpoint.

## Decision

The owner asked for the feature on 2026-12-10 and, shown a sidebar pill on Setup, a banner atop admin pages and a dot
on the account row, chose on 2026-12-10 "a banner above user (below setup) showing current version and if there is an
update. clicking on that banner/button go to Setup -> About":

- `GET /server-version` (any signed-in user) answers the running version and its channel: `release`, `edge` or `dev`,
  read from the version's build metadata.
- The update check is a scheduled job, **Update check**, under Upkeep > Schedule ([ADR-0165](0165-scheduled-jobs-in-upkeep.md)):
  at start and every 24 hours the server reads `GET https://api.github.com/repos/litara-app/litara/releases` with no
  credentials and nothing about the server, through the public-address-only client (netguard). It takes the newest
  release by semantic version precedence; drafts, tags that are not semantic versions, and pre-releases (unless the
  running version is a pre-release) are skipped. The result and any error are stored in `update_check` (migration
  00015), so a failed check keeps the last release found. Release links outside `https://github.com/` are replaced
  with the release's tag page.
- An update is available when the newest release is newer than the running version, ignoring build metadata. So an
  edge build reporting `2.6.0+edge.<commit>` is offered 2.7.0 but not 2.6.0.
- `GET /admin/updates`, `PUT /admin/updates` (switch) and `POST /admin/updates/check` (check now) are for
  administrators. The switch starts on; while off, the server never contacts GitHub for this.
- Web: Setup > About shows the version, build kind, newest release, last check, Check now, release notes link and the
  switch, and says how to update for the channel. At the foot of the sidebar, below the Admin block and above the
  account row, a version strip shows "Litara <version>" (plus "edge" for edge builds). For administrators it opens
  About and shows a brass "<version> available" mark when an update is out, or "Up to date"; collapsed, it is an icon
  with a brass dot. Members see the version without a link.

## Alternatives

- GitHub's "latest release" endpoint: wrong for 2.x while v1 stays latest.
- Checking the container registry for new tags: needs registry auth handling and does not give release notes.
- Checking in the browser instead of the server: every administrator's browser would contact GitHub, and the result
  could not feed the schedule or other clients.
- A brass "Update" pill on the Setup entry, a notice banner at the top of Setup and Upkeep, or a dot on the account
  avatar (shown to the owner as options; not chosen).
- Comparing an edge build's commit with main to offer newer edge builds: needs the commit history, and edge users
  pull on their own schedule; left out.

## Consequences

- PR #252 merged migration 00016 to main before this record's 00015 (migrations must be numbered without gaps). A
  database that ran an edge image built in between has 00016 without 00015, so the migration runner now allows
  out-of-order migrations (Goose `WithAllowOutofOrder`): such a database applies 00015 on its next start instead of
  refusing to start. Numbering stays gapless and every migration must still work on a database with data (ADR-0148).

- One unauthenticated GitHub API request per day per server (well inside the 60 per hour limit), plus one per Check now.
- Android does not show the version or the notice yet.
- An edge build is offered a release whose changes it may already hold; the About page says so.

## Verification

- `internal/updates` unit tests: semver parsing and precedence (the semver.org example order), channels, newest
  release selection (drafts, pre-releases, non-semver tags, foreign links) and HTTP errors.
- API baseline updated and contract amendments listed under this ADR; `compare.py` passes.
- Web: About page and sidebar pill checked in screenshots with mocked responses. A real check against GitHub from a
  running server has not been run in the sandbox.

## Open questions

- Whether members should see the version (they do, in the sidebar strip without a link).
