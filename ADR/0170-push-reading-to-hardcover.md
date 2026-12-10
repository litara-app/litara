# ADR-0170: Push each person's reading to their own Hardcover account

Status: Proposed
Date: 2026-12-10
Decision owner: Repository owner

## Context

[ADR-0169](0169-connect-hardcover-per-person.md) lets each person connect their own Hardcover account and choose, per kind and direction, what syncs. Everything starts off. On 2026-12-10 the owner asked to carry on with the sync after the connection: step 2 of the research plan is pushing status, progress, dates and rating from Litara to Hardcover.

Hardcover's API (documented in hardcoverapp/hardcover-docs, schema and guide "Updating a Book's Progress and Dates Read"): a library entry is `user_books` (`status_id` 1 Want to read, 2 Currently reading, 3 Read, 4 Paused, 5 Did not finish; `rating` 0.5 to 5). Each read is a `user_book_reads` row with `started_at`, `finished_at`, `progress_pages` or `progress_seconds`. Setting status 2 starts a read (a new one on a re-read) and 3 finishes it; progress at the end of the edition finishes the read. Mutations: `insert_user_book`, `update_user_book`, `insert_user_book_read`, `update_user_book_read`. Limits: 60 requests a minute.

## Decision

The owner chose per-person, per-kind opt-in in ADR-0169 and, on 2026-12-10, started the research plan whose step 2 is this push. This record proposes how the push works; the matching rule and the 15-minute schedule are recommendations awaiting the owner's choice:

- **What is sent.** For each kind the person turned on: reading status (Litara's picked or automatic status; Unread is never sent; Re-reading is sent as Currently reading), rating (half stars), started and finished dates (as days, UTC) on the latest read, and progress as pages or seconds of Hardcover's edition length while the book is being read, capped below 100% so finishing stays the status's job. Review, owned books and every pull direction remain saved choices only.
- **Matching.** A title matches the Hardcover book named by its edition's Hardcover id, else the first Hardcover edition with one of its ISBNs (editions and paper copies). Nothing else is guessed: no title or author search. A title with no match is listed on Settings > Hardcover and looked up again after a week.
- **Only changes, never removals.** Litara keeps what it last sent per title and kind (`hardcover_links`, migration `00014_hardcover_push.sql`) and sends a kind only when its value changed. It never clears a value, deletes an entry or read, or sends the status Hardcover already has (which would start another read). A new library entry starts on Want to read when status is not being sent.
- **When.** A scheduled job (`hardcover_push`, every 15 minutes, listed on Upkeep > Schedule) runs each connected person with a push kind on, at most 100 titles a person a run, one request about every 1.1 seconds. Settings > Hardcover has Sync now, which starts the same push for the caller in the background, and shows the last run's outcome.
- **Failures.** A refused sign-in moves the account to "needs signing in again" and stops. Rate limiting or an unreachable Hardcover stops the run; the rest goes on the next run. A change Hardcover refuses for one title is recorded on that title and retried on the next run.
- **Isolation.** Only the person's own entries are read (`user_books` filtered by their Hardcover user id). Disconnecting or signing in again forgets the matches.
- **API (additive):** `POST /hardcover/push`, `GET /hardcover/unmatched`, and `lastSync` on the account.

## Alternatives

- Push on every change, from the write paths. Faster, but touches every place status, rating, dates and positions are written, and needs its own retry queue; the 15-minute job with change tracking is simpler and survives restarts.
- Match by title and author search as a fallback. More books matched, but wrong matches would write to the wrong book on the person's account. Left out; the unmatched list says how to fix a match.
- Last writer wins in both directions. Needs the pull side; deferred with the pulls.

## Consequences

- Hardcover receives changes up to 15 minutes late unless the person presses Sync now.
- A change made on Hardcover is not overwritten unless the same kind later changes in Litara.
- A first push for a large history spreads over several runs (100 titles a run).
- Progress uses Hardcover's edition length, which can differ from Litara's file; it is approximate.

## Verification

Completed: `TestHardcoverPushSendsOnlyChosenChanges` (fake Hardcover following the documented status/read rules): nothing sent while every choice is off; match by Hardcover id and by a paper copy's ISBN; a new entry finished with the read's dates; an existing Want to read entry moved to Currently reading with progress in pages; unchanged titles not sent again; turning rating on sends only the rating; unknown titles listed and not looked up again within a week; another person sees nothing; disconnect forgets matches. Web settings tests for Sync now and the unmatched list. Not yet verified: a push against the real Hardcover service.

## Open questions

- Matching: only by Hardcover id or ISBN (recommended), or also by a confident title and author search.
- Schedule: every 15 minutes plus Sync now (recommended), or right after each change.
- Pull directions (Hardcover to Litara) and how they resolve conflicts with pushes.
- Pushing reviews and owned books.
- A way to pick the Hardcover book by hand for an unmatched title.
