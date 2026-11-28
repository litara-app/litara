# ADR-0118: Android filter rules and shared editing, with background sending of annotations

Status: Accepted
Date: 2026-11-28
Decision owner: Repository owner
Amends: [ADR-0113](0113-android-pdf-highlighting.md)

## Context

On 2026-11-28 the owner was given a list of open work that included these gaps:

- Compared with the web, Android lacked OR filters, smart shelf editing, shelf reordering, and author or series editing.
  The list said these had not been approved.
- An annotation made on Android without a network was sent only when its book was opened again.
  [ADR-0113](0113-android-pdf-highlighting.md) recorded that as a consequence.

The server already offered everything these need: the filter tree of [ADR-0085](0085-stackable-filter-groups.md) and
[ADR-0107](0107-one-filter-format-for-search-and-smart-shelves.md), shelf ordering
([ADR-0066](0066-private-annotations-and-shelves.md)), and shared author and series details with revisions and locks
([ADR-0102](0102-editable-lockable-author-data.md) to [ADR-0105](0105-author-photos-and-concurrent-edits.md)).

## Decision

On 2026-11-28 the owner quoted those items and answered "Do this work."

- Android gets nested "all of" and "any of" rules in library search, creating and editing smart shelves, reordering of
  manual shelves, and editing of shared author and series details.
- Waiting highlights, notes and bookmarks are sent in the background once there is a network, without opening the book.
  This replaces ADR-0113's statement that annotations have no background retry. Everything else in ADR-0113 stands.

The rules of the records above apply unchanged. No server API was added.

The owner did not decide the following. They are choices made while building, for the owner to check:

- **Online lookups stay on the web.** Android edits author and series details and photos and can remove a series match,
  but does not search providers for them.
- **Rules the phone cannot keep are left alone.** A stored filter with several values in one rule, or with a field or
  operator the app does not know, is not opened in the editor, so saving cannot change it. The web editor treats a rule
  with several values the same way.
- **Single filters and rules.** The phone's single filters and its rules must all match, joined as the server joins the
  single filters of the plain title list. When that would pass the limit of three levels or 30 rules, Android says so
  and does not apply them.
- **Reordering** uses up and down buttons and needs every title loaded, as on the web.
- **A refused annotation** (for example for a book that no longer exists) stays on the device and is not retried in the
  background. Opening the book tries it once more.

## Alternatives

- Leave editing on the web. No new Android screens, but a phone user needs the web app for these tasks.
- Offer only a flat "any of" switch for the single filters. Simpler, but it could not show or edit the nested smart
  shelf filters the web creates.
- Keep sending annotations only when a book is opened. No background work, but a note can stay unsent for as long as
  the book stays closed.

## Consequences

Android has a second rule editor that must follow the server's field catalogue; a unit test compares its fields with
the server's and the web's. A pending annotation can now be sent while its book is open, so all senders of one file share
one lock. Background work follows Android's scheduling, so sending is not immediate.

While building this, a server fault was found: `POST /api/v1/titles/search` added a group around the caller's filter, so
a filter three groups deep, the limit of ADR-0085, was refused. It now accepts that filter.

## Verification

Done on 2026-11-28:

- Unit tests per Android version: filter rules (including the field list compared with the server's and the web's),
  loading a whole shelf before reordering, and background sending: a retry asks for another attempt, reuses the same
  operation, is not repeated after a refusal, and is sent once when the open book and the background sender run together.
- On an Android 16 emulator with a local server, `LitaraEditingTest`: search with two "any of" rules; creating, editing
  and deleting a smart shelf; moving titles in a manual shelf; editing, locking, resetting and conflicting author
  details; series details; a photo upload through the client; and a waiting note sent by the background worker without
  opening its book. The editing screens were also looked at with a phone-sized screen.
- `ReaderThemeNamesTest`: each reader theme has a screen reader name and reports whether it is chosen.
- All emulator tests passed for both Android versions.
- Server test `TestTitleSearchFilterTree` failed on a three-group filter before the fix and passes after it.

Not verified: a physical phone, older Android versions, the system's photo picker (the upload was tested with an image
made in the test), setting a photo from a web address on Android, reordering a shelf too long for one request, and
background sending after the phone restarts.

## Open questions

None within this record's scope.
