# HTTPS with Caddy

[Caddy](https://caddyserver.com/) can sit in front of Litara, get certificates and provide HTTPS. Read
[tls-and-origins.md](tls-and-origins.md) for what Litara needs from any proxy.

Files:

- [`deploy/caddy/Caddyfile`](../../deploy/caddy/Caddyfile): one site for the app and one for the web reader.
- [`deploy/compose.caddy.yaml`](../../deploy/compose.caddy.yaml): adds Caddy to the stack in `deploy/compose.yaml`.

## You need two hostnames

The app and the web reader must use **different hostnames**, for example `books.example.com` and
`reader.example.com` ([ADR-0071](../../ADR/0071-separate-reader-origin.md)). Two ports on one name are not enough.
Both names must resolve to the machine that runs Caddy.

## Start it

Set up Litara as in [setup.md](setup.md), including `LITARA_SECRET_KEY` and `LITARA_DB_PASSWORD`, then from the
repository root:

```bash
LITARA_APP_HOST=books.example.com LITARA_READER_HOST=reader.example.com \
  docker compose -f deploy/compose.yaml -f deploy/compose.caddy.yaml up -d --build
```

The override sets the two origins to `https://` addresses and leaves development-only plain HTTP off. The Litara
ports from `compose.yaml` stay bound to this machine only; other machines reach Litara through Caddy on ports 80
and 443.

**Public names:** leave `LITARA_CADDY_TLS` unset. Caddy then gets certificates from a public authority, which needs
ports 80 and 443 reachable from the internet.

**Names only on your network:** set `LITARA_CADDY_TLS="tls internal"`. Caddy makes its own certificates. Every
browser and phone must then trust Caddy's root certificate, found in the Caddy container at
`/data/caddy/pki/authorities/local/root.crt`. The Android app accepts a certificate authority you have installed on
the phone.

## Using your own Caddy

Copy the two site blocks into your Caddyfile and point each at the matching Litara listener:

| Hostname | Litara listener |
| --- | --- |
| App | `LITARA_HTTP_ADDR` (8080) |
| Reader | `LITARA_READER_ADDR` (8081) |

Set `LITARA_PUBLIC_ORIGIN`, `LITARA_READER_ORIGIN` and `LITARA_ALLOWED_ORIGINS` to match, with `https://`. Keep the
`Host` header and `X-Forwarded-Proto`, as Caddy does by default.

## What was tested

On 2026-11-28 the Caddyfile, unchanged, ran with Caddy 2.11.9 and its own certificates in front of a local server:
35 secure-connection checks passed, and books opened over HTTPS in Chromium, Firefox and WebKit test browsers
([record](../../research/t007/evidence/caddy-tls-origins/README.md)).

`python scripts/t007/tls_rehearsal.py --caddy` repeats the 35 checks. The Caddy image must already be on the machine.

Not covered: the full Compose stack with Caddy, public certificates and their renewal, HSTS (the Caddyfile does not
set it), a phone installing Caddy's root certificate, and other proxies.
