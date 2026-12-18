# ADR-0184: Android catches up with the web's reader features

Status: Accepted
Date: 2026-12-14
Decision owner: Repository owner

## Context

An audit of Android against the web on 14 December 2026 (main at 1e96ea2) found six reader features the web has and the Android app lacks, all served by the existing `/api/v1` API:

1. Picking a reading status (ADR-0163). Android filtered by status but could not set one, and its model dropped `data.readingStatus`.
2. The Coming soon countdown and timeline (ADR-0175). Android still showed the older grouped list.
3. Previous and next arrows on a title page, stepping through the list it was opened from.
4. "In this series" and "More by" cover rows under a title page (ADR-0100).
5. A title's page count, ISBN and other readers' rating (ADR-0168), from `GET /editions/{id}/details`, which Android never called.
6. Leather placeholders with gold initials for authors without a photo (ADR-0179).

On 14 December 2026 the owner asked for all six to be built.

## Decision

The Android app adds all six, matching the web's behaviour:

- The title page has a status menu under the stars with the seven statuses and "Use automatic status", and says whether the status is the reader's pick or from their reading. A pick is sent only when it changes (`readingStatus` is left out of every other personal write), because sending it picks it again now, as the web's `usePersonal` does.
- Coming soon leads with Next to arrive (cover, day countdown, months-ahead bars, "N announced · then …") and then a timeline by month: months of books already out first, a Today line, coming months, years known only by year, undated books. Covers are in full colour. Every author marks followed books with Following. What you follow is split into Authors and Series.
- Title lists (Library, series, author, shelf and the related rows) remember their titles' order in memory for the app process; a title page opened from one shows Previous and Next, which replace the page so Back still returns to the list.
- The title page ends with "In this series" (numbered) and "More by" rows for up to two authors, 12 covers each, without the current title; a row with nothing else is left out, and its heading opens the series or author page.
- The title page asks up to five ebooks for their details and shows the first page count, ISBN and others' rating any of them has, crediting the rating to Hardcover when its edition is linked there; audiobooks are asked only when no ebook has an ISBN.
- An author portrait without a photo uses the web's eight leather colours, chosen by the same FNV-1a hash of the lower-cased name, so an author has the same colour in both apps.

## Alternatives

- Leave these web-only. Rejected by the owner.
- One PR per feature with its own ADR. Simpler to review singly, but six ADR numbers and stacked branches touching the same title page; one ADR and one PR with a commit per feature was chosen instead.
- Keep the neighbours list on disk. Not needed: the web also forgets it with the session.

## Consequences

No server, API or schema change. The title page makes a few more requests (details per ebook, two or three title searches), each optional: a failure leaves that part out instead of showing an error.

## Verification

- Unit tests: the status write sends `readingStatus` only when picking and omits it on rating; book facts take the first value and the rating from a rated edition, with three-decimal averages; the leather index matches the web's values for sample names; the timeline grouping, countdown, next book, following book and months-ahead counts; previous and next from a remembered list.
- CI's Android lint, unit tests and assemble for both flavours. Not run on a device or emulator in this change.

## Open questions

None within this record's scope.
