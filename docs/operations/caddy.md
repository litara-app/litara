# HTTPS with Caddy

[Caddy](https://caddyserver.com/) can sit in front of Litara, get certificates and provide HTTPS. Read
[tls-and-origins.md](tls-and-origins.md) for what Litara needs from any proxy.

Files:

- [`deploy/caddy/Caddyfile`](../../deploy/caddy/Caddyfile): one site for the app, which includes the web reader.
- [`deploy/compose.caddy.yaml`](../../deploy/compose.caddy.yaml): adds Caddy to the stack in `deploy/compose.yaml`.

## One hostname

The app and its web reader share one hostname, for example `books.example.com`; the reader is served under `/reader/`
([ADR-0131](../../ADR/0131-same-origin-web-reader-with-neutralized-books.md)). The name must resolve to the machine
that runs Caddy.

An earlier setup with a second reader hostname (`LITARA_READER_HOST`) no longer needs it: remove its site block from
your Caddyfile and the variable from your environment.

## Start it

Set up Litara as in [setup.md](setup.md), including `LITARA_SECRET_KEY` and `LITARA_DB_PASSWORD`, then from the
repository root:

```bash
LITARA_APP_HOST=books.example.com \
  docker compose -f deploy/compose.yaml -f deploy/compose.caddy.yaml up -d --build
```

The override sets the origin to an `https://` address and leaves development-only plain HTTP off. The Litara port
from `compose.yaml` stays bound to this machine only; other machines reach Litara through Caddy on ports 80 and 443.

**Public names:** leave `LITARA_CADDY_TLS` unset. Caddy then gets certificates from a public authority, which needs
ports 80 and 443 reachable from the internet.

**Names only on your network:** set `LITARA_CADDY_TLS="tls internal"`. Caddy makes its own certificates. Every
browser and phone must then trust Caddy's root certificate, found in the Caddy container at
`/data/caddy/pki/authorities/local/root.crt`. The Android app accepts a certificate authority you have installed on
the phone.

## Using your own Caddy

Copy the site block into your Caddyfile and point it at Litara's `LITARA_HTTP_ADDR` (8080). Set
`LITARA_PUBLIC_ORIGIN` and `LITARA_ALLOWED_ORIGINS` to match, with `https://`. Keep the `Host` header and
`X-Forwarded-Proto`, as Caddy does by default.

## What was tested

On 2026-11-28 the earlier two-hostname Caddyfile ran with Caddy 2.11.9 and its own certificates in front of a local
server: 35 secure-connection checks passed, and books opened over HTTPS in Chromium, Firefox and WebKit test browsers
([record](../../research/t007/evidence/caddy-tls-origins/README.md)).

The single-hostname Caddyfile has not been run behind Caddy yet. `python scripts/t007/tls_rehearsal.py --caddy` still
checks the old two-hostname layout.

Not covered: the full Compose stack with Caddy, public certificates and their renewal, HSTS (the Caddyfile does not
set it), a phone installing Caddy's root certificate, and other proxies.
