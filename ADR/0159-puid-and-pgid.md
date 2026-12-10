# ADR-0159: Run the container as PUID:PGID, with writable cache and temporary folders

Status: Accepted
Date: 2026-12-10
Decision owner: Repository owner

## Context

The image ran as a fixed `litara` user (uid 10001, `USER litara` in `deploy/Dockerfile`), and the shipped compose file
runs it with `read_only: true`. Host folders mounted for libraries or the book drop are usually owned by the operator's
own account (often 1000:1000), so the server could not write to them, and the operator had no setting to fix it. On
2026-12-10 the owner reported recurring read/write errors on mounts. The read-only root also left the server with no
writable temporary folder (book drop uploads failed with `open /tmp/multipart-…: read-only file system`) and no writable
cache: `os.UserCacheDir` pointed into the litara user's home, which does not exist on a read-only root, so web reader
copies and comic pages had nowhere to go.

## Decision

On 2026-12-10 the owner asked to support `PUID: "1000"` and `PGID: "1000"` in the compose file, as BookOrbit (and the
linuxserver.io images) do. This record implements that request:

- The image starts as root with `ENTRYPOINT ["litara-entrypoint"]` and `CMD ["server"]`. The entrypoint
  (`deploy/docker/entrypoint.sh`) gives `/library`, `LITARA_BOOK_DROP_PATH`, `LITARA_CACHE_DIR`, `TMPDIR` and any folder
  in `LITARA_CHOWN_DIRS` to `PUID:PGID`, then runs the command with `setpriv` as that numeric user and group, with no
  supplementary groups and no inheritable capabilities. No account is created, so it works on the read-only root.
- A folder is changed (recursively) only when its top folder's owner differs from `PUID:PGID`, so later starts do no
  work. Absent folders and read-only mounts are left alone; `/media` is never changed.
- Image defaults are `PUID=10001`, `PGID=10001` (the existing litara user and a new matching group), so an image run
  without the variables behaves as before. The compose file defaults both to `1000`. `UMASK` is optional.
- A container started as a non-root user (`docker run --user`, compose `user:`) skips the entrypoint's work. A first
  argument that is not a command is passed to `server`, as the old `ENTRYPOINT ["server"]` did. `PUID=0` runs as root.
- The compose file adds a `cache` volume at `/cache` with `LITARA_CACHE_DIR=/cache` and `TMPDIR=/cache/tmp`, so uploads
  are read to disk rather than memory, and a 64 MiB `tmpfs` at `/tmp` for anything that ignores `TMPDIR`. The root stays
  read-only.

## Alternatives

- Keep the fixed user and document `user: "1000:1000"`. That already works for host folders, but not for named volumes
  that hold 10001-owned files, and the owner asked for PUID/PGID.
- Change `/etc/passwd` at start, as linuxserver images do. Impossible on the read-only root the compose file uses.
- `gosu` or `su-exec`. `setpriv` is part of Debian's essential `util-linux`, so nothing is added to the image.
- A `tmpfs` for all temporary files. Uploads can be audiobooks of several gigabytes, which would sit in memory.

## Consequences

- Operators set two numbers instead of changing folder ownership by hand. The first start after a change of
  `PUID`/`PGID` rewrites ownership of the managed libraries and book drop, which takes time on a large library and changes
  ownership on the host for bind mounts.
- `docker compose exec server …` runs as root, because exec bypasses the entrypoint; `docker compose run server ctl …`
  goes through it and drops to `PUID:PGID`.
- With the compose file's writable `TMPDIR`, the `.litara-uploads` fallback of PR #222 is not used; it still covers
  installs that keep an older compose file.

## Verification

- Completed: a test image with this entrypoint and a stand-in server, run read-only with the compose file's mounts and
  variables, ran as 1000:1000, wrote to `/library`, `/bookdrop`, `/cache`, `/cache/tmp` and `/tmp`, changed a volume
  holding 10001-owned files once and did nothing on the next start, respected `UMASK`, skipped its work under `--user`,
  passed a flag through to the server, rejected a non-numeric `PUID`, and left a `:ro` mount alone.
- CI's container workflow builds the real image and runs the compose smoke test on amd64 and arm64.

## Open questions

None within this record's scope.
