# ADR-0163: A reading status the person can pick, beside the automatic one

Status: Accepted
Date: 2026-12-10
Decision owner: Repository owner

## Context

Every title already had a reading status for each person, worked out from reading: finished when any edition,
recording or paper copy is finished, reading when any has a saved place, otherwise unread (`title_rows`, ADR-0085).
Smart shelves could filter on it ("Status is Finished"). There was no way to record what reading cannot show: a book
the person wants to read next, one put aside, one given up, or a second read.

On 2026-12-10 the owner asked: "For smart shelf can we add the "read" status? So maybe someone might have a smart shelf
where all of their read books are on the shelf? Actually maybe we should have a built in status?", pointing at
BookOrbit's menu (Unread, Want to read, Reading, On hold, Re-reading, Read, Skimmed, Abandoned), and added "Not sure
skimmed is a status I care about though". Three options were mocked up: (A) only rename Finished to Read and add a
title-level Mark read, (B) the automatic status plus a status the person picks, which wins, (C) a hand-kept status that
reading never changes. The owner chose B, and asked for the picker "in the details tab direction, up in the top near the
stars".

## Decision

- A title has one of seven reading statuses per person: `unread`, `want_to_read`, `reading`, `on_hold`, `rereading`,
  `finished` and `abandoned`. `finished` keeps its wire name, so saved shelves and clients keep working, and is shown as
  **Read**. Skimmed is not offered.
- The person may pick one. It is stored on `title_personal` (`reading_status`, `reading_status_at`; migration
  `00010_reading_status.sql`) and is private, as the rest of that row (ADR-0081).
- Without a pick the status is worked out from reading exactly as before. A pick wins, with two exceptions that follow
  reading done after the pick: reading after picking Unread or Want to read makes it Reading (Read, if that reading
  finished it), and finishing after picking Reading or Re-reading makes it Read. On hold, Read and Abandoned stay until
  the person changes them. The rule lives in one SQL function, `title_reading_status`, which `title_rows` now uses, so
  lists, sorting, smart shelves and filters all see the same value.
- API (additive, ADR-0082): `TitlePersonal.readingStatus` is the effective status; `data.readingStatus` is the pick,
  absent when there is none. In `PUT /titles/{id}/personal`, an absent `data.readingStatus` keeps the stored pick (so a
  client that predates it never clears one), `automatic` clears it, and any status picks it again now. The title list's
  `status` and the `status` filter and query values take all seven.
- Web: a status button beside the stars at the top of the title page opens the seven statuses, each with a small icon
  (brass in Reading Room, no colour per status), and "Use automatic status". A note beside it says whether the status is
  "from your reading" or "set by you". The shelf builder, library table and directory pages show all seven, with Read
  for `finished`.
- Android: the filter and rule editor offer all seven, rows name them, and the home "Reading" row includes Re-reading.
  Picking a status on Android is not part of this decision.
- Agents: `set_title_personal` takes `status`.
- An author's or series' "continue" suggestion skips Abandoned titles and treats Re-reading as in progress.

## Alternatives

- (A) Rename Finished to Read and add one Mark read button. No new data, but no Want to read, On hold or Abandoned.
- (C) A hand-kept status only. Books already finished would start as Unread, and two "status" ideas would sit side by
  side in filters.
- A separate endpoint for the status. It would need its own revision and offline handling; the personal row already has
  both.

## Consequences

`title_rows` calls one more function per title; it reads the pick first and only looks at reading times when there is
one. A picked status never marks an edition, recording or paper copy finished, and never changes reading dates, series
completion counts or reading goals, which still follow actual reading. Clients must leave the pick out of a write that
does not change it; the web app and the agent tool do. Comparing a pick with later reading uses server receipt times
for positions and the stored change times for finishes.

## Verification

Completed: an HTTP integration test picks Want to read, keeps it through a write that leaves the field out, moves to
Reading on a saved position, keeps On hold through reading, moves Re-reading to Read on a finish, lets Abandoned beat a
finish, goes back with `automatic`, keeps another account's status apart, refuses unknown values and checks each status
through the smart-shelf filter. Web tests cover the menu, its labels and that a rating write leaves the pick out. API
baseline and contract parity updated. Not checked: Android build and tests (no SDK in the sandbox; CI runs them).

## Open questions

None within this record's scope. Possible follow-ups: a small status mark on library covers, picking a status on
Android, and mapping Goodreads' to-read shelf to Want to read in the paper import.
