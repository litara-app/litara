# ADR-0172: Offer each Search online result's cover beside its fields

Status: Proposed
Date: 2026-12-10
Decision owner: Repository owner

## Context

On 2026-12-10 the owner expected the metadata **Search online** (Edit metadata tab) to also find a cover, and it did not. [ADR-0095](0095-field-level-metadata-editing-and-provider-review.md) lists "selection from a provider candidate" as a first-release cover source, and [ADR-0096](0096-reconcile-metadata-editing-with-provider-and-cover-decisions.md) keeps "choosing a candidate cover in the metadata tab" allowed within [ADR-0086](0086-cover-replacement.md)'s rules. It was never built.

Code observations on `main` (f95e67e), not runtime tests:

- Every provider's response holds a cover (Open Library `cover_i`, Google Books `imageLinks`, Audnexus `image`, Hardcover `cached_image` and the search document's `image`, Goodreads `imageUrl`), but `metadata.Match` has no place for it, so it is dropped. `ProviderCandidate` on the wire has only fields.
- Covers come only from the separate Search online under the cover (`GET /titles/{titleId}/cover-search`), which is off until an administrator turns on online cover search (ADR-0086) and searches Open Library, iTunes and Goodreads only, not Hardcover or Google Books.

## Decision

Choosing a result's cover in the metadata tab is already authorized by ADR-0095 as amended by ADR-0096. This record states how it is built and is Proposed only for the open question below, which is the owner's; the build follows the recommended answer until the owner chooses.

- **Server.** Each provider keeps the cover address of every result it returns, https only and at most 2048 characters (`Match.CoverURL`). Google's address is moved to https and its page-curl effect removed; Hardcover prefers the edition's cover over the book's; Goodreads' "nophoto" placeholder is dropped. `ProviderCandidate` gains an optional `coverUrl` (additive, [ADR-0082](0082-api-compatibility-policy-and-enforcement.md)), in every response that carries candidates.
- **Web.** The review panel of Search online shows a **Cover** row first when the chosen result has a cover: the title's cover now beside the offered one, with Keep and Use. It is preselected only when the title has no cover of its own for that medium, as an empty field is. Apply saves the chosen fields first, in their one save, then replaces the cover through `POST /titles/{titleId}/cover/from-url` with source `search`, using ADR-0086's guarded fetch and stored JPEG. An edition or paper book uses the ebook cover slot, a recording the audiobook slot.
- **Privacy (recommended answer to the open question).** The offered cover is shown, through the server's `cover-preview`, and applied only when online cover search is on. While it is off, the row says the result has a cover and offers the same switch the cover's Search online offers. The browser never contacts a provider.

## Alternatives

- **Show provider covers whatever the switch says.** The library already chose these providers, so their images could be fetched without the switch. This would need `cover-preview` to accept addresses while search is off, which loosens ADR-0086's rule that the server fetches cover images only after an administrator allows it.
- **Add Hardcover and Google Books to the cover's own Search online instead.** Helps the cover tool, but still leaves Search online without covers, which is what the owner expected.

## Consequences

- One switch governs every online cover fetch. Turning it on also enables Open Library and iTunes in the cover's own Search online.
- The search cache keeps cover addresses with the rest of a result; no schema change.
- Book drop and paper-book lookups receive `coverUrl` too but do not show it yet.

## Verification

- Go tests: each provider maps its cover address (Open Library, Google Books, Audnexus, Hardcover ISBN and text search, Goodreads).
- Web tests: a result's cover is shown with Use preselected when the title has none, and Apply saves the fields and then posts the cover address; with online cover search off nothing is fetched and the switch is offered.
- `ctl api-baseline update` records `coverUrl` as additive; `scripts/contracts/compare.py` passes.
- Not run: a live search against the real providers.

## Open questions

- Should covers in Search online results need online cover search to be on (recommended), or be shown whenever the library's metadata lookups are on?
