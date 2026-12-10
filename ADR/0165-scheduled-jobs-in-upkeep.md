# ADR-0165: Show every scheduled job, its runs and failures in Upkeep

Status: Accepted
Date: 2026-12-10
Decision owner: Repository owner
Amends: [ADR-0136](0136-tools-area-and-on-demand-scans.md) (a new Upkeep section)

## Context

The server runs several jobs on its own: River periodic jobs (the library scan tick, KOReader matching, series checks,
podcast feed checks, email recovery, paper import expiry) and two plain loops in the server process (sign-in refresh
cleanup every 10 seconds, agent activity cleanup daily). None of them is visible anywhere. River keeps finished job rows
for 24 hours only, and the loops keep nothing, so an administrator cannot tell whether a job ran, failed, or when it runs
next. On 2026-12-10 the owner asked: "In Upkeep maybe? I want to be able to see every scheduled job that is run, and
when, and if it failed, last success run, when it runs next, etc."

## Decision

The owner chose layout A (the ledger table) from the mockups on 2026-12-10.

- **Recording.** A River worker middleware records each run of a registered periodic job kind; the two loops run through
  `schedule.Loop`, which records the same way. Each job has one row in `scheduled_jobs` (running since, last start,
  last scheduled start, duration, result and error, last success, failing since, failures in a row) and its newest 48
  runs in `scheduled_job_runs` (migration 00012). A run cut off by shutdown is not counted as a failure; a timeout is.
  Running marks are cleared at start.
- **Library scans and full checks** are reported from `scan_runs`, one schedule per library: each library's last scan
  (a failed scan, or one that found the folder unreadable, is a failure) and its next turn by the same rules as
  `ListDueLibraries` / `ListDueVerification`. **Podcast feeds** list each subscribed feed's last refresh, error and next
  refresh; the row's runs are feed refresh jobs.
- **Next run** is one interval after the last scheduled start (Run now does not move it), shown as "now" when overdue.
- **API** (admin): `GET /admin/schedule` lists every job (`ScheduledJob`: key, name, description, group, interval,
  running, last run, last success, failing since, failures in a row, next run, Run now offered, 24 newest runs,
  per-library or per-feed targets). `POST /admin/schedule/{key}/run` starts a job out of turn (202), tagged so the
  schedule is unchanged. Run now is offered for KOReader matching, series checks, email recovery, paper import expiry
  and agent activity cleanup; not for the scan tick and feed tick (they only start what is due; the Scans and Podcasts
  pages start those by hand) nor for the 10-second sign-in cleanup.
- **Web.** A Schedule tab in Upkeep (`/tools/schedule`): one framed table grouped by kind (layout A), with a red line
  under a failing row and per-library and per-feed rows folded under their job.

## Alternatives

- Read River's `river_job` table: it keeps finished rows 24 hours, has nothing for the in-process loops, and its
  periodic jobs' next run is not stored with the default (non-durable) periodic jobs.
- Log-only: needs shell access, which is what this page is meant to replace.
- Layouts B (a plate per job) and C (coming up beside a run log) were mocked up and not chosen.

## Consequences

- Each run of a job costs four small writes; the 10-second sign-in cleanup is about 35,000 a day, trimmed to 48 rows.
- Metadata scans (on demand), library folder watching (event-driven) and on-demand jobs (inspection, extraction,
  downloads, deliveries) are not listed: they are not scheduled.
- A health check that wants a warning in Upkeep can register its own job with `schedule.Loop`.

## Verification

- `internal/schedule` integration tests: failures in a row, last success, failing since, next run unaffected by Run
  now, history trimmed to 48, per-library scan targets and next turns, an unreadable folder counted as a failure, feed
  targets, Loop and Run now.
- `GET /admin/schedule` and the run endpoint are in the API baseline; web unit test for the Schedule tab.
- Not verified on a running server with real libraries.

## Open questions

None within this record's scope.
