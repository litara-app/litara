# ADR-0167: Keep the container's supplementary groups when dropping root

Status: Accepted
Date: 2026-12-10
Decision owner: Repository owner
Amends: [ADR-0159](0159-puid-and-pgid.md) (how the entrypoint drops root, and when it changes a folder's owner)

## Context

[ADR-0159](0159-puid-and-pgid.md) runs the server as `PUID:PGID` with no supplementary groups (`setpriv --clear-groups`),
and gives every writable folder whose top belongs to someone else to `PUID:PGID`. On 2026-12-10 the owner still had
permission errors on a NAS/NFS share that is writable through a group (GID 65536), not by uid 1000. Docker's
`group_add` gives the container's root process that group, but the entrypoint threw it away when it dropped root, and
it tried to change the owner of a share that 1000 could already write through the group. Under NFS root squashing that
`chown` also fails, and with `set -e` the container stopped.

## Decision

On 2026-12-10 the owner proposed supporting Docker's `group_add` instead of another variable: keep supplementary groups
when dropping root, but never privileged ones such as GID 0, with compose `group_add: ["65536"]` and `UMASK: "002"`, a
documented NAS/NFS setup and an entrypoint regression test. This record implements that proposal:

- The entrypoint reads the root process's supplementary groups from `/proc/self/status` (`Groups:`), drops `0`, and
  passes the rest to `setpriv --groups`. With none left it keeps `--clear-groups`. A bare `--keep-groups` is not used,
  because it would also keep root's own groups.
- A writable folder whose owner is not `PUID:PGID` is left alone when `PUID:PGID` with those groups can already write to
  it (checked by running `test -w` as that user). Only a folder the user cannot write is given to `PUID:PGID`.
- A failed `chown` is logged and the container starts anyway; Setup reports the folder ([ADR-0166](0166-storage-checks-and-a-cache-that-falls-back.md)).
- At start the entrypoint logs the supplementary groups it kept.
- `deploy/compose.yaml` shows a commented `group_add` example; setup and troubleshooting describe NAS/NFS shares.
- The container smoke test checks that `--group-add 65536 --group-add 0` with `PUID=1000 PGID=1000` runs as uid 1000
  with groups `1000 65536`, and that without `group_add` only group 1000 is kept.

## Alternatives

- A `PGIDS`-style variable listing extra groups. Docker already has `group_add`; a second way to say it adds nothing.
- `setpriv --keep-groups`. Keeps GID 0 and any other group of the container's root.
- Keep changing the owner of every folder that is not `PUID:PGID`'s. That rewrites ownership on a NAS share that works,
  and fails under root squashing.

## Consequences

- NAS/NFS shares that grant access through a group work without changing the NAS or running as root.
- Each start runs one `test -w` as the target user per writable folder that is not already `PUID:PGID`'s.
- A folder writable only by its group keeps files owned by other users; files the server creates follow `UMASK`.

## Verification

- Completed: with a test image using this entrypoint, `--group-add 65536` ran as `1000` with groups `1000 65536`;
  `--group-add 0 --group-add 65536` gave the same (0 dropped); without `group_add` only `1000`. A share owned by
  `2000:65536` with mode 2775 was written through the group and kept its owner; without `group_add` it was given to
  1000:1000 as before. A volume holding 10001-owned files was still given to 1000:1000 once. With `chown` refused
  (`--cap-drop CHOWN`) the container logged it and started.
- The container workflow runs the new smoke check on amd64 and arm64.
- Not tested on a real NFS share.

## Open questions

None within this record's scope.
