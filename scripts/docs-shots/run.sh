#!/usr/bin/env bash
# Seed a throwaway Litara server with the synthetic demo library and take the documentation screenshots.
#
#   scripts/docs-shots/run.sh [shoot.mjs arguments, e.g. --guide library --theme reading-room]
#
# Needs: PostgreSQL superuser URL in LITARA_TEST_DATABASE_URL (a database named litara_docs is recreated), Go, Node,
# Python 3 with Pillow, ffmpeg, and a Chromium (Playwright's, or CHROME_PATH=/usr/bin/google-chrome).
# Everything runs on 127.0.0.1:8095 with a temporary media folder; nothing is kept except the PNGs in docs/guides/images/.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
repo="$here/../.."
: "${LITARA_TEST_DATABASE_URL:?set LITARA_TEST_DATABASE_URL to a PostgreSQL superuser URL}"
. "$here/../web/ports.sh"
require_free_ports 8095

work="$(mktemp -d)"
trap 'kill "${server_pid:-0}" 2>/dev/null || true; rm -rf "$work"' EXIT
lib="$work/library"

python3 "$here/generate_library.py" "$lib"

# A fresh database each run, so the shots never depend on earlier state.
base="${LITARA_TEST_DATABASE_URL%%\?*}"; dbname=litara_docs
psql "$LITARA_TEST_DATABASE_URL" -v ON_ERROR_STOP=1 -q -c "drop database if exists $dbname" -c "create database $dbname"
export LITARA_DATABASE_URL="${base%/*}/$dbname${LITARA_TEST_DATABASE_URL:${#base}}"

(cd "$repo/apps/web" && npm install --no-audit --no-fund >/dev/null && git checkout -q package-lock.json && npm run build >/dev/null)
(cd "$repo/apps/server" && go build -o "$work/server" ./cmd/server && go build -o "$work/ctl" ./cmd/ctl)

export LITARA_SECRET_KEY="$("$work/ctl" gen-key)" LITARA_MEDIA_ROOT="$lib" LITARA_HTTP_ADDR=127.0.0.1:8095
export LITARA_DEV_INSECURE_HTTP=1 LITARA_WEB_DIR="$repo/apps/web/dist" LITARA_CACHE_DIR="$work/cache" LITARA_WATCH=off
mkdir -p "$work/cache"
"$work/server" >"$work/server.log" 2>&1 &
server_pid=$!
for _ in $(seq 60); do curl -fs http://127.0.0.1:8095/healthz >/dev/null && break; sleep 1; done
printf '%s\n' "demo-password-1234" | "$work/ctl" bootstrap-admin --username demo --display-name "Demo Reader" >/dev/null

cd "$repo/apps/web"
export DOCS_SHOTS_URL=http://127.0.0.1:8095 DOCS_SHOTS_LIBRARY="$lib" DOCS_SHOTS_USER=demo DOCS_SHOTS_PASSWORD=demo-password-1234
node "$here/setup.mjs"
if [ "${DOCS_SHOTS_SERVE:-}" = "1" ]; then # leave the seeded server running for exploring (open http://127.0.0.1:8095, user demo)
  echo "serving on $DOCS_SHOTS_URL; Ctrl-C to stop"; wait "$server_pid"; exit 0
fi
node "$here/shoot.mjs" "$@"
