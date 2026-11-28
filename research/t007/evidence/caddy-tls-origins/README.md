# Secure connections through Caddy

2026-11-28, Caddy v2.11.9 (official `caddy:2-alpine` image, Docker Desktop on Windows 11), running
`deploy/caddy/Caddyfile` unchanged with Caddy's local certificate authority, in front of a local server with synthetic
data.

- `python scripts/t007/tls_rehearsal.py --caddy`: 35 of 35 checks passed (`run.json`). The same 35 passed with the
  rehearsal's own proxy that day.
- A separate, one-time browser check with `app.localhost` and `reader.localhost` in Playwright's Chromium, Firefox and
  WebKit: sign-in over HTTPS, an EPUB and a PDF drawn in the reader on the second hostname, and a comic page. No page
  errors. The test browsers were told to accept Caddy's certificate, so certificate checking is covered only by the
  35 checks above.

Before this run, the hostile-metadata check failed through both proxies: the script rescanned for about 28 seconds,
and the server adds a new file only after two scans at least 30 seconds apart. The script now waits longer.

Not covered: public certificates and renewal, HSTS, a phone installing Caddy's root certificate, the full Compose
stack with Caddy (only the Caddyfile ran; `docker compose config` accepted the override), and other proxies.
