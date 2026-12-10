#!/bin/sh
# Container entrypoint (ADR-0159, supplementary groups ADR-0167). Started as root, it makes the folders Litara writes to belong to PUID:PGID, then runs
# the server (or the command given, such as ctl) as that user and group. Started as any other user (docker run --user,
# compose user:), it changes nothing and runs the command directly.
set -eu

# A first argument that is not a command, such as a flag, is passed to the server, as before this entrypoint existed.
if [ "$#" -eq 0 ]; then
  set -- server
elif ! command -v "$1" >/dev/null 2>&1; then
  set -- server "$@"
fi

if [ "$(id -u)" != "0" ]; then
  exec "$@"
fi

PUID="${PUID:-10001}"
PGID="${PGID:-10001}"
case "$PUID$PGID" in
  ''|*[!0-9]*) echo "litara: PUID and PGID must be numbers (got PUID=$PUID PGID=$PGID)" >&2; exit 64 ;;
esac

if [ -n "${UMASK:-}" ]; then
  case "$UMASK" in
    *[!0-7]*) echo "litara: UMASK must be octal, such as 022 or 002 (got $UMASK)" >&2; exit 64 ;;
  esac
  umask "$UMASK"
fi

# Supplementary groups given to the container (compose group_add, docker run --group-add), as the kernel reports them
# for this root process. They are kept when root is dropped, so a NAS or NFS share writable by a group works. Group 0
# is never kept: root's own group would give the server root's group access.
GROUPS_KEPT="$(awk '/^Groups:/ { n = 0; for (i = 2; i <= NF; i++) if ($i != "0") { printf "%s%s", (n++ ? "," : ""), $i } }' /proc/self/status)"
if [ -n "$GROUPS_KEPT" ]; then
  as_user() { setpriv --reuid="$PUID" --regid="$PGID" --groups="$GROUPS_KEPT" --inh-caps=-all -- "$@"; }
else
  as_user() { setpriv --reuid="$PUID" --regid="$PGID" --clear-groups --inh-caps=-all -- "$@"; }
fi

# Writable folders: the managed-library root, the book drop, the cache, the temporary folder, and any listed in
# LITARA_CHOWN_DIRS (space-separated). Folders that are absent or mounted read-only are left alone.
if [ -n "${TMPDIR:-}" ] && [ "$TMPDIR" != "/tmp" ]; then
  mkdir -p "$TMPDIR" 2>/dev/null || true
fi
if [ -n "${LITARA_CACHE_DIR:-}" ]; then
  mkdir -p "$LITARA_CACHE_DIR" 2>/dev/null || true
fi
for dir in /library ${LITARA_BOOK_DROP_PATH:-} ${LITARA_CACHE_DIR:-} ${TMPDIR:-} ${LITARA_CHOWN_DIRS:-}; do
  [ "$dir" = "/tmp" ] && continue
  [ -d "$dir" ] && [ -w "$dir" ] || continue
  owner="$(stat -c '%u:%g' "$dir")"
  [ "$owner" = "$PUID:$PGID" ] && continue
  # A folder PUID:PGID can already write, through its group or a supplementary group, is left as it is: a NAS share
  # keeps its own owner. Otherwise the whole folder goes to PUID:PGID, so earlier files (an image that ran as 10001,
  # or a change of PUID) stay writable. A restart with the same PUID/PGID does no work.
  if [ "$PUID" != "0" ] && as_user test -w "$dir"; then
    continue
  fi
  echo "litara: giving $dir to $PUID:$PGID (was $owner)" >&2
  if ! chown -R "$PUID:$PGID" "$dir"; then
    # NFS with root squashing refuses chown from the container's root. Start anyway; Setup reports the folder.
    echo "litara: could not change the owner of $dir; give $PUID:$PGID (or a group_add group) write access on the host" >&2
  fi
done

if [ "$PUID" = "0" ]; then
  echo "litara: PUID=0, running as root" >&2
  exec "$@"
fi
# No account is needed for a numeric user, so this works on the read-only root the compose file uses.
export HOME="${LITARA_CACHE_DIR:-/tmp}"
if [ -n "$GROUPS_KEPT" ]; then
  echo "litara: running as $PUID:$PGID with supplementary groups $GROUPS_KEPT" >&2
fi
if [ -n "$GROUPS_KEPT" ]; then
  exec setpriv --reuid="$PUID" --regid="$PGID" --groups="$GROUPS_KEPT" --inh-caps=-all -- "$@"
fi
exec setpriv --reuid="$PUID" --regid="$PGID" --clear-groups --inh-caps=-all -- "$@"
