# ADR-0172: Offer each Search online result's cover, and search online for covers by default

Status: Accepted
Date: 2026-12-10
Decision owner: Repository owner
Amends: [ADR-0086](0086-cover-replacement.md) (online cover search was off until an administrator turned it on)

## Context

On 2026-12-10 the owner expected the metadata **Search online** (Edit metadata tab) to also find a cover, and it did not. [ADR-0095](0095-field-level-metadata-editing-and-provider-review.md) lists "selection from a provider candidate" as a first-release cover source, and [ADR-0096](0096-reconcile-metadata-editing-with-provider-and-cover-decisions.md) keeps "choosing a candidate cover in the metadata tab" allowed within [ADR-0086](0086-cover-replacement.md)'s rules. It was never built.

Code observations on `main` (f95e67e), not runtime tests:

- Every provider's response holds a cover (Open Library `cover_i`, Google Books `imageLinks`, Audnexus `image`, Hardcover `cached_image` and the search document's `image`, Goodreads `imageUrl`), but `metadata.Match` has no place for it, so it is dropped. `ProviderCandidate` on the wire has only fields.
- Covers come only from the separate Search online under the cover (`GET /titles/{titleId}/cover-search`). ADR-0086 kept it off until an administrator turned it on, and its only switch was inside that dialog, which could turn it on but never off.

## Decision

Choosing a result's cover in the metadata tab is authorized by ADR-0095 as amended by ADR-0096; this record states how it is built. On 2026-12-10 the owner chose that online cover search is on by default ("we need to allow search online for covers by default") and asked where its setting is.

- **Server.** Each provider keeps the cover address of every result it returns, https only and at most 2048 characters (`Match.CoverURL`). Google's address is moved to https and its page-curl effect removed; Hardcover prefers the edition's cover over the book's; Goodreads' "nophoto" placeholder is dropped. `ProviderCandidate` gains an optional `coverUrl` (additive, [ADR-0082](0082-api-compatibility-policy-and-enforcement.md)), in every response that carries candidates.
- **Web.** The review panel of Search online shows a **Cover** row first when the chosen result has a cover: the title's cover now beside the offered one, with Keep and Use. It is preselected only when the title has no cover of its own for that medium, as an empty field is. Apply saves the chosen fields first, in their one save, then replaces the cover through `POST /titles/{titleId}/cover/from-url` with source `search`, using ADR-0086's guarded fetch and stored JPEG. An edition or paper book uses the ebook cover slot, a recording the audiobook slot.
- **On by default (owner's choice, 2026-12-10).** Migration `00016_cover_search_on_by_default.sql` makes online cover search default to on and turns it on for existing servers, since no server could have turned it off. ADR-0086's "off until an administrator enables it" no longer applies; the rest of ADR-0086 stands.
- **One switch, in Setup.** The same switch now also sits under Admin > Setup > Metadata > Sources ("Search online for covers"), where it can be turned off as well as on. It governs every online cover fetch: the cover's own Search online and the covers of Search online results. While it is off, a result's cover is neither previewed nor applied, and the switch is offered in the row. The browser never contacts a provider.

## Alternatives

- **Keep cover search off until enabled (ADR-0086).** Rejected by the owner on 2026-12-10.
- **Show provider covers whatever the switch says.** Would need `cover-preview` to accept addresses while the switch is off; unnecessary once it is on by default.
- **Add Hardcover and Google Books to the cover's own Search online instead.** Helps the cover tool, but still leaves Search online without covers.

## Consequences

- New and existing servers search Open Library and iTunes (and Goodreads where a library uses it) for covers when an administrator opens a cover search, sending only the title and author, without a step to allow it first.
- The search cache keeps cover addresses with the rest of a result; no new table.
- Book drop and paper-book lookups receive `coverUrl` too but do not show it yet.

## Verification

- Go tests: each provider maps its cover address (Open Library, Google Books, Audnexus, Hardcover ISBN and text search, Goodreads).
- Web tests: a result's cover is shown with Use preselected when the title has none, and Apply saves the fields and then posts the cover address; with the switch off nothing is fetched and the switch is offered; Setup > Metadata shows the switch on and turns it off.
- `ctl api-baseline update` records `coverUrl` as additive; `scripts/contracts/compare.py` passes.
- Not run: the migration against a live database, and a live search against the real providers.

## Open questions

None within this record's scope.
