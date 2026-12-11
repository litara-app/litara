# ADR-0123: The Android app takes BookOrbit's layout

Status: Accepted
Date: 2026-11-29
Decision owner: Repository owner
Amended by: [ADR-0124](0124-yearly-reading-goals.md) (Home's "last 7 days" card gives way to the yearly goal); [ADR-0174](0174-android-themes-and-book-pages.md) (themes and the title, Library and Series layouts)

## Context

The signed-in Android app had five tabs: Library (a list of audiobooks only), Books (ebooks), Browse, Downloads and
Account. The owner signed in to an install that held only ebooks and found the first tab empty. Renaming it was
proposed and rejected: in the web app, libraries are the containers that hold everything, so a tab for one kind of file
must not be called a library.

## Decision

On 2026-11-29 the owner wrote:

> Pull that tab completely, taht will be the dashboard tab, The middle one will be search where you can search across
> everything. Look at bookorbit-android and essentially copy that layout to start with, then we can discuss tweaks

- **The audiobook list tab is removed.** A dashboard takes its place.
- **The middle tab is search, across everything.**
- **The rest follows BookOrbit's layout as a starting point.** Its default bar was Home, Library, Search, Notes and You,
  with the mini-player above it. Tweaks are to be discussed afterwards.

The sign-in screen is unaffected. License and provenance stay as [ADR-0017](0017-separate-android-agpl-license.md)
requires, and [ADR-0112](0112-remove-the-bookorbit-client.md) still stands: the layout returns, the BookOrbit client
and its server do not.

The owner did not decide the following. They are choices made while building, for the owner to check:

- **Home** has a greeting, the reading streak and this week's time, one book to continue, then rows of other books in
  progress and recently added ones. BookOrbit's yearly goal is left out because Litara has no goals, and the continue
  card has no progress bar because the lists do not carry a percentage.
- **Library** holds what Browse held: books of every kind, series, authors and shelves, switched with buttons in that
  order, with a choice of one library or all of them above the books.
- **Search** shows books, authors, series, shelves, and highlights and notes, a few of each.
- **Notes** lists highlights and notes from all books, newest change first. Opening one opens its book's page.
- **You** leads to reading stats, downloads, settings and sign-out. Downloads shows audiobooks and ebooks.
- The Books tab is gone. Downloading an ebook and marking it finished moved to the book's page; an ebook sync decision
  is asked for on Home and in Downloads; downloaded ebooks open from Downloads, also without a connection.
- On wide screens the bar becomes a side rail, as BookOrbit did. BookOrbit's two-pane view and its setting for
  arranging the bar are not copied.

## Alternatives

- Keep the audiobook list and rename it to Audiobooks (proposed, rejected by the owner).

## Consequences

The app uses requests the server already has; the API and database do not change. Without a connection, Home, Library,
Search and Notes cannot load, and Downloads is the way to saved books, as the Books and Library tabs partly were before.

## Verification

Done on 2026-11-29: both Android flavors build, their 342 unit tests pass (2 skipped), lint reports no errors and the
on-device tests compile. In an emulator against a test server with nine ebooks: each tab; a search that found books and
an author; downloading an ebook from its page, seeing it in Downloads and deleting it; Home and Downloads after a start
without a connection; and the side rail in landscape.

Not verified: the on-device tests were not run (they remove the installed app and its data). Not seen: audiobooks, the
mini-player, a list of notes with anything in it, an ebook sync decision, opening a downloaded book without a
connection, the choice between several libraries, a tablet, dark mode on these screens, a screen reader and large text.

## Open questions

None within this record's scope. The owner expects to adjust the layout after seeing it.
