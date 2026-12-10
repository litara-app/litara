# Metadata sources

Setup › Metadata chooses where Litara looks up book details such as descriptions, covers, series and genres. It is off until you turn a source on. Litara sends only a book's title, authors, ISBN and an audiobook's ASIN, and only for the libraries you allow.

## Sources

Hardcover is recommended and comes first in the recommended order: it has series lists, release dates and covers, and [Coming soon](coming-soon.md) needs it. It needs an API key from your Hardcover account, which is stored in Litara. The other sources are Open Library, Google Books, Audnexus for audiobooks, and Goodreads, which comes last. Sources are tried from the top; field rules can set a different order per field.

**Use the best title-and-author match** is for books with no ISBN: it takes the best-ranked result with exactly the same title and every listed author.

## Scans and review

**Start full scan** looks up every ebook and audiobook with your sources and applies the field rules. ISBN and ASIN matches, and title-and-author matches when that is on, are applied without asking; the rest waits under **Books waiting for you**. On a single title, **Search online** and **Auto-fill** on the Edit metadata tab do the same for one book, and Auto-fill always shows its result for review. When a Search online result has a cover, it is shown beside the fields with Keep and Use, so the cover can be replaced together with the details. **Search online for covers**, under Sources, lets the server fetch covers for these results and for the cover's own Search online. It is on by default; turn it off to stop all online cover lookups.

Fields someone edited by hand are locked and are never overwritten by a lookup.
