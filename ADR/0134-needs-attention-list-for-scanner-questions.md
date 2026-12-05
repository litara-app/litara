# ADR-0134: Replace per-library reviews with a plain-language Needs attention list

Status: Accepted
Date: 2026-12-05
Decision owner: Repository owner

## Context

On 2026-12-05 the owner asked what the "Reviews" section on a library page is. After an explanation the owner asked for
a proposal to turn it into a "Needs attention" list, and then accepted this record with its recommended choices.

Reviews are questions the file scanner will not guess at, as required by
[ADR-0055](0055-unambiguous-sidecar-and-cue-association.md) and
[ADR-0061](0061-audio-ordering-and-provisional-title-links.md). The web app shows each one as its kind, an internal key,
the raw JSON of the candidates and fields to type IDs into (`apps/web/src/admin/LibrariesPage.tsx`). Reading the server
(`apps/server/internal/ingest`) shows that some questions cannot be answered at all. These were found by reading the
code and have not been reproduced in a running app:

- Audio order: the web asks for file IDs separated by spaces. The server expects relative file paths, which can contain
  spaces.
- A folder naming several albums: the only answer is "one recording". When those files also have no consistent order,
  that answer is refused with "order the files first", and no ordering question exists. Nothing says "these are
  separate books".
- A metadata sidecar that matches several recordings raises a question, but the only accepted answer applies to CUE
  files.
- A sidecar that several ebooks could own, or that matches nothing, is marked as needing review but raises no question,
  so it appears nowhere in the web app.
- Online-match reviews from before [ADR-0133](0133-metadata-administration-and-full-scan-field-rules.md) have no
  answer in the web app.

## Decision

On 2026-12-05 the owner chose "Accept and build" for the proposal with its recommended choices:

1. **One list.** Administration gains a Needs attention tab, with a count, covering every library the administrator can
   manage. The Reviews section on a library page becomes a line with that library's count and a link. The list shows
   five questions a page.
2. **Plain questions.** Each entry says what happened in a sentence, names the books and files involved and offers a
   button for each answer, with what the answer does. No IDs, internal keys or JSON are shown or typed.

| Situation | Question | Answers |
| --- | --- | --- |
| Same title and authors as a book already there | Is this the same book? | Same book; Keep separate |
| A missing file and identical bytes elsewhere | Did this file move? | Yes, with a choice when several paths fit; No, it is a new file |
| Audio files with no consistent order | What order do these play in? | Move files up or down, then Save order |
| One folder naming several albums | One audiobook or several? | One (ordering it first if needed); Separate, one per album |
| Several CUE files for a recording | Which chapter list is right? | Pick one, with its chapter names shown |
| A sidecar that several books could own | Which book does this describe? | Pick one book |

3. **Ignore.** Every entry can be ignored. An ignored question changes nothing in the catalog and does not return unless
   the files involved change.
4. **Sidecars nobody can own** appear in the list with the reason and Ignore, since renaming the file is the fix.
5. **Old online-match reviews** are not shown; they can be dismissed with Ignore through the same list or left alone.
6. **Full metadata scan results** stay on the Metadata tab. Needs attention is about files and how they form books.
7. **The scanner asks the same questions as today.** This record changes how they are presented and answered, not when
   Litara guesses.

## Alternatives

- Keep the section per library and only reword it: smaller, but an administrator still has to open every library to
  find out whether anything is waiting.
- Have the scanner guess more and ask less: fewer entries, but wrong groupings and orders appear silently, and ADR-0055
  and ADR-0061 would have to be superseded.
- Include uncertain online matches in the same list: one place for everything, but a large library's full scan could
  bury the few file questions under hundreds of metadata ones.
- Answer each question on the affected book's page instead: good context, but a file that has not become a book yet has
  no page.

## Consequences

- The questions that cannot be answered today get working answers. This needs new server answers (separate albums,
  ordering an ungrouped folder, choosing a sidecar's owner, ignore), not just a new page.
- The `/api/v1` review endpoints keep their current requests and responses; names and new answers are additive
  ([ADR-0082](0082-api-compatibility-policy-and-enforcement.md)).
- Any schema change follows [ADR-0030](0030-consolidate-preproduction-migrations.md) for as long as that record applies.
- Only administrators who manage a library see its questions, as today.
- Android is not changed.

## Verification

Planned, none done: each situation in the table is raised by a scan of synthetic files and answered from the web app
without typing an ID; a path containing spaces can be ordered; a mixed-album folder with no consistent order can be
resolved either way; an ignored question stays gone across a rescan and returns when its files change; a stale answer is
refused; an administrator without a library grant sees none of its questions; the API compatibility check passes.

## Open questions

None within this record's scope.
