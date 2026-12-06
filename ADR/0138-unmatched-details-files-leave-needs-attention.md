# ADR-0138: Take unmatched details files out of Needs attention

Status: Accepted
Date: 2026-12-06
Decision owner: Repository owner

## Context

On 2026-12-06 the owner saw "This details file matches no book" for `Stray Notes/metadata.opf` in Needs attention and
asked that `.opf` files not be part of it: Calibre writes one beside every book, so many libraries will have them. The
owner still wants them shown, and asked whether they are useful for pulling metadata.

[ADR-0134](0134-needs-attention-list-for-scanner-questions.md) decision 4 lists "sidecars nobody can own" in Needs
attention with Ignore, "since renaming the file is the fix". Today an OPF is already used when it can be matched: a
`<book>.opf`, or the one OPF in a folder holding exactly one ebook, is associated with that edition
([ADR-0081](0081-book-details-rating-review-and-dates.md)), and its values feed the edition's metadata. A file that
matches nothing raises the question, and with Calibre-style libraries there can be many.

## Decision

On 2026-12-06 the owner accepted this ("Accept, build"):

1. **Unmatched details files leave Needs attention.** A details file (OPF, CUE or Litara JSON) that matches no book is
   not a question: nothing the administrator can answer there, and no answer changes what Litara guesses. This
   supersedes ADR-0134 decision 4 for files that match nothing.
2. **Ambiguous ones stay.** A details file that several books could own is a real choice between books, so "Which book
   does this describe?" stays in Needs attention.
3. **They are still shown.** A read-only **Details files** list under Tools shows every details file with its state:
   *in use* (and for which book), *matches no book* (with the reason), or *several books could own it*. It links to the
   book and offers no changes.
4. The scanner's matching rules do not change. Using OPF values for metadata stays as ADR-0081 already decides: they
   fill a book's metadata when matched, and never override a protected user edit.

## Alternatives

- Drop unmatched files from the web app entirely: quietest, but a mistyped name then has no visible cause.
- Keep them in Needs attention but collapsed or bulk-ignored: still counts them in the sidebar badge, which buries real
  questions in Calibre libraries.
- Match more loosely, for example by the OPF's own title and authors: fewer unmatched files, but this is the guessing
  ADR-0055 rules out and needs its own record.

## Consequences

- The Needs attention count and the Tools badge drop by the number of unmatched files; existing open reviews for them
  must be hidden from the list and count, not deleted.
- One more read-only endpoint and page; no schema change.
- Android is not changed. A new `/api/v1` endpoint is additive ([ADR-0082](0082-api-compatibility-policy-and-enforcement.md)).

## Verification

Planned, none done: a scan of a folder with a stray OPF raises no Needs attention entry and no badge count; the stray
file appears under Details files as "matches no book" with its reason; an OPF matched to a book shows as in use for that
book; two candidate owners still raise the ownership question; an administrator without a library grant sees none of
them; the API compatibility check passes.

## Open questions

- Should ambiguous details files also move to Details files later, leaving Needs attention for books and audio only?
- Should the Details files list offer an action later, such as assigning a file to a book?
