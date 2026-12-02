# ADR-0124: Yearly reading goals

Status: Accepted
Date: 2026-11-29
Decision owner: Repository owner

## Context

The Android app took BookOrbit's layout ([ADR-0123](0123-android-app-layout.md)), whose home screen showed a yearly
reading goal. Litara had no goals; [ADR-0098](0098-reading-stats-and-heatmap.md) left them to a later increment. Litara
already keeps a dated history of finishes for ebook editions, audiobook recordings and paper copies
([ADR-0022](0022-edition-recording-completion.md), [ADR-0116](0116-physical-copy-records.md)).

## Decision

On 2026-11-29 the owner wrote "Lets also add reading goal support for litara", and then chose from presented options:

- **A goal is a number of books for a year.**
- **Ebooks and comics, audiobooks, and paper books all count**, including imported paper reading dated in that year.
- **A book counts once in a year**, however often and in whatever form it is finished. Reading it again in a later year
  counts again.
- **A goal can be set and seen on the web and on Android**, and is saved to the account.

The owner did not decide the following. They are choices made while building, for the owner to check:

- A goal is private to its account, like the other reading statistics. It is from 1 to 10,000 books and can be removed.
- A year is the calendar year in the reader's time zone, sent by the app as for the stats
  ([ADR-0098](0098-reading-stats-and-heatmap.md)). A finish belongs to the year of the time it happened.
- A finish is taken back when the next change to that same edition, recording or copy marks it unfinished **in the same
  year**, which covers a finish marked by mistake. Marking a book unfinished in a later year, for instance to read it
  again, leaves the earlier year's count alone. The paper-books-finished figure on the Stats page is unchanged and still
  takes a finish back whenever it is marked unfinished ([ADR-0116](0116-physical-copy-records.md)).
- All of the account's own finishes count, also in a library it can no longer open. Only a number is shown.
- An audiobook played to its end counts, as it already marks the recording finished.
- A change is checked against the revision it was made from, so one device cannot silently replace another's change;
  a replay of the same change does nothing more ([ADR-0015](0015-reading-state-and-sync.md)). A refused change is not
  kept as a conflict to decide later: the app shows the current goal and the person enters theirs again.
- The apps show the current year. The API takes any year from 1970 to 2100.
- On Android, Home shows the goal beside the streak, as BookOrbit did, in place of the "last 7 days" card; tapping it
  sets, changes or removes the goal. On the web, the Stats page has the same. A goal cannot be set without a
  connection.

## Alternatives

- A daily minutes goal as well as, or instead of, a yearly book goal. Not chosen.
- Leaving audiobooks out, or letting each person choose what counts. Not chosen.
- Counting every finish. Not chosen.
- Android only for now. Not chosen.

## Consequences

The API gains `GET` and `PUT /api/v1/reading-goals/{year}`, an additive change
([ADR-0082](0082-api-compatibility-policy-and-enforcement.md)). The database gains one table, added to the single
initial migration ([ADR-0030](0030-consolidate-preproduction-migrations.md)). A development database made before this
change does not get the table by upgrading: it is reset, or the table is created by hand.

## Verification

Done on 2026-11-29:

- A server test of what counts, a title once a year, the year's edges in a time zone, a finish taken back in the same
  year and kept across years, privacy, setting and removing, a stale change, a replay and refused values. Every server
  test passed with a real PostgreSQL, and `go vet` passed.
- Web: the typecheck, 193 unit tests (the goal card's among them) and the browser end-to-end tests (214 passed,
  17 skipped).
- Android: both flavors build, 345 unit tests pass (2 skipped) and lint reports no errors.
- The API compatibility baseline records two added operations, and the contract comparison passes.
- On a test server made before this change, with the table created by hand: a goal set and removed from Android Home in
  an emulator.

Not verified: the web goal card has not been looked at in a browser, and no end-to-end test sets a goal there. The
count was not seen to change in either app after finishing a book; the server test covers counting.

## Open questions

None within this record's scope.
