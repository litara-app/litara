# ADR-0160: Answer a missing cover with 204 when the client asks for it

Status: Accepted
Date: 2026-12-10
Decision owner: Repository owner

## Context

The web app draws a generated placeholder for every title and lays the real cover from `GET /titles/{titleId}/cover` ([ADR-0086](0086-cover-replacement.md)) over it once that has loaded. It asks for the cover of every title it shows, because title rows do not say whether a cover exists (the `coverVersion` that ADR-0086 planned for title lists was never added, and covers are extracted lazily on first request, so the server does not know either until it is asked).

A title with no cover of the requested medium (no art in the file, a paper-only title, an audiobook without embedded art) answers 404. The placeholder then stays, which is correct, but the browser logs `Failed to load resource: the server responded with a status of 404` for each one. On the owner's server a library page filled the console with these, hiding real errors. On 2026-12-10 the owner asked for the failing cover requests to stop.

A browser image that receives a 204 fires the same `error` event as a 404, so the placeholder stays, but Chrome logs nothing for a 2xx answer (checked in Chromium 1243 with Playwright: a 404 image logged an error, a 204 image did not).

## Decision

On 2026-12-10, at the owner's request to stop the 404s:

1. `GET /titles/{titleId}/cover` gains an optional query parameter `missing`, `error` (the default) or `empty`. With `missing=empty`, a title the caller may see that has no cover of that medium answers **204 No Content** with `Cache-Control: private, no-cache` and no body. Access is checked first exactly as before (401, 403 and 404 for an unknown or hidden title are unchanged), and an existing cover is served as before.
2. Without the parameter the route behaves as it did, so the Android app and third-party clients see no change. This is additive under [ADR-0082](0082-api-compatibility-policy-and-enforcement.md).
3. The web `Cover` component always asks with `missing=empty`.

## Alternatives

- Add a cover version or flag to every response that carries a title (lists, detail, author and series pages, shelves, player): lets clients skip the request entirely and cache by version, but touches many wire shapes, and lazily extracted covers would still need a first request. Worth doing later for caching; not needed to stop the noise.
- Change the default answer to 204 or 200: quieter for every client, but changes the behavior third-party clients rely on.
- Serve a server-drawn placeholder image with 200: hides the web app's own placeholder and spine shading, and every client would show it as a real cover.
- Remember misses in the browser: the first visit of each session would still log every miss.

## Consequences

Web pages with uncovered titles no longer log failed requests for them. The cover request is still made for each title, so this does not reduce traffic. Other clients may opt in to the quiet answer.

## Verification

- `TestTitleCovers` checks that `missing=empty` gives 204 with no body for an ebook without a cover and for a missing audio cover, still serves an existing cover with its ETag, still refuses a caller without access with 403, and rejects an unknown value with 422; the default 404 is unchanged.
- The web directories test checks that cover image addresses carry `missing=empty`.
- The OpenAPI baseline records the new parameter and 204 response as additive; the contracts amendment names this ADR.
- Not yet checked on the owner's server: that the console is quiet after the new image is deployed.

## Open questions

None.
