# ADR-0165: Check every folder the server writes to, and fall back to a writable cache

Status: Accepted
Date: 2026-12-10
Decision owner: Repository owner

## Context

On 2026-12-10 reading a book in the browser answered 503 on the owner's server, and the log said
`reader copy ... error: mkdir /.cache: read-only file system`. Without `LITARA_CACHE_DIR` the server put its cache in
`os.UserCacheDir()`, which is `$HOME/.cache`; in a container with a read-only root and no home folder (`HOME=/`) that is
`/.cache`, which cannot be created. Nothing said so until a reader request failed, and the same kind of failure had
already hit book drop uploads (the temporary folder, PR #222) and mounts the server's user could not write
([ADR-0159](0159-puid-and-pgid.md)). The owner asked: "I guess we really need to surface when there is a RO filesystem?"

## Decision

On 2026-12-10 the owner asked for read-only folders to be surfaced. This record implements that request:

- At startup the cache folder is chosen by `storage.ResolveCache`: `LITARA_CACHE_DIR` when set, otherwise
  `$HOME/.cache/litara`. The server creates the folder and writes, then removes, a hidden test file there. When that
  fails it uses `litara-cache` in the temporary folder instead, and logs a warning that names the folder it could not
  write and why. When no folder works, it logs an error, and web reader copies and comic pages stay off, as before.
- At startup the server also tests the temporary folder and logs an error when uploads would fail there.
- `GET /admin/storage` (administrators only) checks, on each read, the cache in use, the temporary folder, the book
  drop while it is set, and the root of every managed or podcast library. Each check reports `ok`, `fallback`,
  `not_writable`, `missing` or `unavailable`, and a message that says what fails and what to change (for example a
  read-only file system, or a user that cannot write, with a pointer to `PUID`/`PGID`). It never repeats system error
  text. It answers `problems`, the count of checks that are not `ok`.
- Web: at the top of Setup and of Upkeep, a warning lists every check that is not `ok`, with its folder, state and
  message, and a Check again action. It shows nothing while every folder is writable.

## Alternatives

- Only log a clearer error. The owner reads the web app, not the log, and the failure showed up as a 503 there.
- Fail startup when a folder is not writable. The server is useful without a cache or book drop, and a library on a
  disconnected share must not stop the server.
- Put the warnings in Upkeep's Needs attention list. That list holds per-title work; these are server settings.
- Send a notification at startup. Every restart would repeat it.

## Consequences

- A container started from an older compose file reads books in the browser again; its cache lives in the temporary
  folder and is rebuilt after a restart. The warning tells the administrator how to keep it.
- Each read of `/admin/storage` creates and removes one hidden `.litara-write-check-*` file in each folder checked.
- Index libraries are not checked: they are read-only by design.

## Verification

- Completed: unit tests for the probe, the read-only message and every cache choice (configured, home folder, fallback,
  none), and an integration test of `GET /admin/storage` (administrators only, all writable, then a missing library
  folder and an unwritable cache counted as two problems, no files left behind). Web tests for the warning.
- Not tested in a real read-only container.

## Open questions

None within this record's scope.
