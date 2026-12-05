# ADR-0132: Store online metadata provider keys in Litara, write-only and masked

Status: Accepted
Date: 2026-12-04
Decision owner: Repository owner
Amends: [ADR-0087](0087-hardcover-provider-search-cache-and-reviewed-autofill.md) (where the Hardcover token is kept) and [ADR-0115](0115-goodreads-through-its-graphql-endpoint.md) (where the Goodreads key override is kept)

## Context

[ADR-0087](0087-hardcover-provider-search-cache-and-reviewed-autofill.md) requires the Hardcover token to come from
server configuration (`LITARA_HARDCOVER_TOKEN`) and says it is "never logged, returned by the API or stored in the
database". The Google Books key (`LITARA_GOOGLE_BOOKS_API_KEY`) and the Goodreads key override
(`LITARA_GOODREADS_API_KEY`, [ADR-0115](0115-goodreads-through-its-graphql-endpoint.md)) follow the same pattern. Setting
any of them means editing `.env` or the container environment and restarting the server, while the switches that turn
these sources on for a library are already in the web interface.

## Decision

On 2026-12-04 the owner chose:

- The Hardcover token, the Google Books API key and the Goodreads API key are entered by an administrator in the web
  interface and stored by Litara in its database. They are server-wide, not per library.
- They are write-only. After saving, the API never returns a key; it returns only whether a key is set and a hint made of
  the key's first and last few characters joined by `...`. A short key shows less (see Consequences). An administrator
  can replace or clear a key but cannot read it back.
- Keys are encrypted at rest with AES-256-GCM under a subkey derived from the already required `LITARA_SECRET_KEY`, bound
  to the provider name. Nothing new needs configuring.
- The `LITARA_HARDCOVER_TOKEN`, `LITARA_GOOGLE_BOOKS_API_KEY` and `LITARA_GOODREADS_API_KEY` environment variables are
  removed. The server logs a warning at startup when one is still set, naming the variable (never its value), so the
  operator knows to enter it in the interface. They are not imported.
- A saved or cleared key takes effect for the next provider request without a restart.

`LITARA_GOODREADS_ENDPOINT` is an address, not a secret, and stays in server configuration. The rest of ADR-0087 (the
Hardcover provider, its request budget, search cache and reviewed auto-fill) and ADR-0115 are unchanged.

## Alternatives

- Encrypt with the SMTP key ring ([ADR-0074](0074-t006-smtp-ownership-and-delivery-recovery.md)): versioned and
  rotatable, but most installations have no ring, so keys could not be saved at all. Not chosen.
- Store keys in plain text: simplest, but any database dump or backup reveals them. Not chosen.
- Keep the environment variables as a fallback or import them once: smoother upgrade, but two sources for one value.
  Not chosen.
- Never show any part of a saved key (as ADR-0074 does for SMTP passwords): safest, but an administrator cannot tell
  which key is in place. Not chosen.

## Consequences

- An administrator can set up Hardcover and Google Books without shell access or a restart.
- A database dump alone does not reveal the keys. A dump together with `LITARA_SECRET_KEY` does.
- Changing or losing `LITARA_SECRET_KEY` makes stored keys unreadable. The server keeps running, treats each such key as
  not set (Hardcover reports `unconfigured`, Google Books searches without a key, Goodreads uses the built-in key) and
  reports it as `unreadable` so the administrator can enter it again. Stored data is not deleted automatically.
- The hint shows the first 4 and last 4 characters of a key of 16 or more characters, only the last 4 for keys of 8–15
  characters, and nothing for shorter keys. Hardcover tokens and Google keys are long, so the hint reveals a small share.
- Upgrading installations that used the environment variables must re-enter their keys once.
- Unlike ADR-0087, the token is now stored in the database (encrypted) and a hint of it is returned to administrators.
  It is still never logged.

## Verification

- A key saved through the API is stored only as ciphertext; the API, logs and errors never contain the full key; reads
  return `set`, `hint` and `updatedAt` only.
- A ciphertext copied to another provider's row, or read with a different `LITARA_SECRET_KEY`, fails to open and is
  reported as `unreadable` while the server keeps serving.
- Saving a Hardcover token makes Hardcover searches stop reporting `unconfigured` without a restart; clearing it restores
  `unconfigured`. Saving a Google Books key adds it to the next request.
- Only administrators can read or change keys.
- A server started with an old variable set logs a warning naming it and does not use its value.

## Open questions

None within this record's scope. Rotation of `LITARA_SECRET_KEY` without re-entering keys is not provided.
