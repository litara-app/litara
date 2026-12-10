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

Syncing itself arrives in a later update. The choices you save now take effect then.
