# ADR-0169: Each person connects their own Hardcover account, with a choice per kind and direction

Status: Accepted
Date: 2026-12-10
Decision owner: Repository owner

## Context

Litara talks to Hardcover today only with one server-wide API token saved by an administrator ([ADR-0132](0132-metadata-provider-keys-stored-in-litara.md), [ADR-0087](0087-hardcover-provider-search-cache-and-reviewed-autofill.md)). That token is fine for catalog lookups, but it belongs to one person, so it cannot read or write anyone's reading history. Hardcover users want their statuses, progress, dates, ratings and reviews to follow them between Litara and Hardcover.

Hardcover's API rules ask applications that people sign into to use OAuth rather than personal API tokens, and to read only the signed-in person's data. Hardcover offers the OAuth 2.0 Device Authorization Grant (RFC 8628) for public clients with no redirect address: `POST https://api.hardcover.app/oauth2/device`, then `POST /oauth2/token` with `grant_type=urn:ietf:params:oauth:grant-type:device_code` (answers `authorization_pending`, `slow_down`, `access_denied`, `expired_token`), refresh with `grant_type=refresh_token`, and `POST /oauth2/revoke`. That suits a self-hosted server whose address Hardcover cannot know in advance. Limits are 60 requests a minute and 5,000 a day per token.

The research plan ("Going deeper with Hardcover", 2026-12-10) ranked per-person connection first and syncing second.

## Decision

On 2026-12-10 the repository owner chose the OAuth route for Hardcover sign-in, and asked that each person choose what syncs between the services. Concretely:

- Each Litara account connects its own Hardcover account under Settings > Hardcover, through the device flow with Litara's public OAuth client (no client secret). Scopes: `read:catalog read:library write:library read:me:content`.
- The client ID comes from `LITARA_HARDCOVER_CLIENT_ID`; `off` turns the feature off. With no client ID the page shows Hardcover as not set up and the server answers 503 to a sign-in.
- The server keeps the device code and the tokens sealed with AES-GCM under a key derived from `LITARA_SECRET_KEY` (the same pattern as ADR-0132), bound to the person and the kind of secret. No API answer contains them, and they are never logged. Polling honours Hardcover's interval and `slow_down`; a refused refresh marks the connection "needs signing in again". Disconnecting deletes the row and revokes the refresh token.
- Every route under `/api/v1/hardcover` acts on the signed-in person only. No administrator view of other people's connections exists.
- Sync choices are stored per person, per kind and per direction: Litara to Hardcover (status, progress, dates, rating, review, owned) and Hardcover to Litara (status, dates, rating, review). Every choice starts off, so nothing is written to anyone's Hardcover account without that person turning it on. Choices survive a disconnect.
- Schema: migration `00013_hardcover_accounts.sql` (`hardcover_accounts`, `hardcover_sync_settings`).

This record covers connecting and storing the choices. The push and pull engines that act on those choices, and how books are matched to Hardcover editions, follow in later changes under this record's choices.

## Alternatives

- Each person pastes a personal Hardcover API token. Simpler, but Hardcover's rules ask apps to use OAuth, tokens are long-lived and cannot be revoked from Litara, and people would handle secrets by hand.
- Authorization-code OAuth with a redirect. Needs a fixed redirect address per server, which a self-hosted app cannot register in advance.
- One server-wide switch for what syncs. Rejected by the owner: people want different directions and kinds.

## Consequences

- Litara's OAuth client must be registered once with Hardcover by the project; servers then work without their own registration. Until the default client ID is filled in, operators set `LITARA_HARDCOVER_CLIENT_ID` themselves.
- Changing `LITARA_SECRET_KEY` makes stored connections unreadable; people must connect again.
- Hardcover's API is in beta and may reset tokens; the "needs signing in again" state covers that.
- Five new `/api/v1` operations (additive).

## Verification

Completed: `TestHardcoverDeviceSignInPerPerson` (fake Hardcover: interval throttle, connect, tokens absent from answers and stored row only as ciphertext, refresh after expiry, per-person isolation, per-direction choices, disconnect revokes, declined and expired codes) and `TestHardcoverUnavailableWithoutAClientID`; web settings tests for the Hardcover tab. Not yet verified: a sign-in against the real Hardcover service, which needs the registered client ID.

## Open questions

- The project's default public client ID (`DefaultHardcoverClientID`) is empty until the owner registers the application with Hardcover.
- Matching rules, conflict handling and scheduling for the sync engines.
