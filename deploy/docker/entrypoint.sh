#!/bin/sh
# Container entrypoint (ADR-0159). Started as root, it makes the folders Litara writes to belong to PUID:PGID, then runs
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
  # Only a folder whose top belongs to someone else is changed, so a restart with the same PUID/PGID does no work.
  # The first start with a new PUID/PGID gives the whole folder to that user, so earlier files stay writable.
  owner="$(stat -c '%u:%g' "$dir")"
  if [ "$owner" != "$PUID:$PGID" ]; then
    echo "litara: giving $dir to $PUID:$PGID (was $owner)" >&2
    chown -R "$PUID:$PGID" "$dir"
  fi
done

if [ "$PUID" = "0" ]; then
  echo "litara: PUID=0, running as root" >&2
  exec "$@"
fi
# No account is needed for a numeric user, so this works on the read-only root the compose file uses.
export HOME="${LITARA_CACHE_DIR:-/tmp}"
exec setpriv --reuid="$PUID" --regid="$PGID" --clear-groups --inh-caps=-all -- "$@"
