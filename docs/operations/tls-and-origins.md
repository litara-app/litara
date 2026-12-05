# TLS and the application origin

Since [ADR-0131](../../ADR/0131-same-origin-web-reader-with-neutralized-books.md) the app and its web reader share one hostname. The reader document is served under `/reader/` with its own Content-Security-Policy and may only be framed by the app.

Requirements:

* One hostname routed to the server's `LITARA_HTTP_ADDR` (8080). Set `LITARA_WEB_DIR`, `LITARA_PUBLIC_ORIGIN` (a bare `https://host[:port]` origin) and `LITARA_ALLOWED_ORIGINS` (the same origin).
* The proxy must preserve the `Host` header and send `X-Forwarded-Proto: https` (the server marks cookies Secure from it), and must present a certificate clients can validate.
* Do not set `LITARA_DEV_INSECURE_HTTP`. The server has no HTTP fallback; clients must not add one either.
* Do not rewrite paths under `/reader/` or the `Content-Security-Policy` headers Litara sends.

An install that used a separate reader hostname under [ADR-0071](../../ADR/0071-separate-reader-origin.md) can remove that hostname, its certificate and its proxy route, and the `LITARA_READER_ADDR` and `LITARA_READER_ORIGIN` settings. The server logs a warning while they are still set and otherwise ignores them.

Behavior covered by tests: the app pages carry a CSP that allows framing only `'self'`, nosniff and frame denial; `/reader/` carries the reader CSP (`sandbox allow-scripts allow-same-origin`, no network origins, `frame-ancestors 'self'`) and returns 404 for anything that is not a reader file, and for everything when the web reader is turned off; the API grants no CORS to any origin; session cookies are HttpOnly, Secure with SameSite; cookie writes need the CSRF token and an allowed Origin.

History: on 2026-11-28 the two-hostname layout passed 35 checks behind a throwaway-CA TLS terminator and Caddy (`scripts/t007/tls_rehearsal.py`, evidence in `research/t007/evidence/`). Those scripts test the old layout and were not rerun for the single hostname.

Not exercised for the single hostname: a TLS proxy, public certificates, nginx or Traefik, HSTS, certificate rotation, HTTP/2 specifics, WebSockets.
