# Hardcover

Under **Settings > Hardcover** you can connect your own [Hardcover](https://hardcover.app) account to Litara. Each person connects their own account. Nobody else on the server can see or use your connection, and Litara never reads anyone else's Hardcover data.

## Connecting

1. Choose **Connect Hardcover**. Litara shows a short code.
2. Choose **Open Hardcover**, sign in there, and enter the code if Hardcover asks for it.
3. Approve Litara. The Settings page notices on its own and shows the account you signed in with.

The code stops working after a few minutes. If it runs out, or you decline on Hardcover, choose **Connect Hardcover** again.

Litara keeps the sign-in encrypted on the server and never shows it. **Disconnect** removes it and tells Hardcover to end it. If Hardcover stops accepting the connection, the page says **Needs signing in again**: choose **Sign in again**.

If the page says connecting is turned off, the server's administrator has set `LITARA_HARDCOVER_CLIENT_ID` to `off` (see [setup](../operations/setup.md)).

## What syncs

You choose each kind of information and each direction on its own. Everything starts off.

- **Litara to Hardcover:** reading status, progress, start and finish dates, rating, review and owned books.
- **Hardcover to Litara:** reading status, start and finish dates, rating and review.

Litara sends status, progress, dates and rating to Hardcover every 15 minutes, for the kinds you turned on. **Sync now** sends them straight away. Reviews, owned books and everything from Hardcover to Litara are saved choices for now; sending them arrives in a later update.

Litara only adds and updates. It never removes a book, a read or a value from Hardcover, and it sends a kind again only when it changes in Litara. Progress is sent as pages or listening time of Hardcover's edition, so it is approximate. Re-reading shows as Currently reading on Hardcover, and Unread is never sent.

## Matching books

Litara finds each book on Hardcover by its Hardcover id (set when its metadata came from Hardcover) or else by its ISBN. Books it cannot find are listed under **not found on Hardcover**; Litara looks for them again each week. Adding the Hardcover id or ISBN on the book's Metadata tab helps it match.
