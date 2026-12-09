# ADR-0154: Show each ebook file's name on disk on the title's Files tab

Status: Accepted
Date: 2026-12-09
Decision owner: Repository owner

## Context

A title's Files tab lists its ebook and comic files in a table whose first column was "Edition". It showed the edition label, which for most books is empty, so the column fell back to the format in capitals ("EPUB") and repeated the Format column beside it. The audiobook file table already showed each audio file's name.

The server already stores each file version's own name on disk (`file_versions.filename`, the base name without its folder) and uses it for download names, but the edition wire shape (`EditionFile`) did not include it.

On 2026-12-09 the owner asked for that column to show the full actual name of the file.

## Decision

The owner chose, on 2026-12-09, to show the file's full name on disk in place of the edition label:

1. `EditionFile` gains `filename`: the current file version's base name. It is an additive response property under [ADR-0082](0082-api-compatibility-policy-and-enforcement.md); every response that carries an edition's file carries it.
2. On the Files tab the first column of the ebook table is "File" and shows that name, linked to the edition as before. The name is shown whole and wraps instead of being shortened. The audio file names wrap the same way.
3. The dim line under the name keeps the language, and the edition label only when it says something other than the format or the file name.

## Alternatives

- Keep the label and add the file name as a second line: keeps the duplicate "EPUB" the owner pointed at.
- Truncate long names with an ellipsis and a tooltip: the owner asked for the full name.
- Show the path relative to the library root: longer, and the folder is usually the author and title already shown on the page.

## Consequences

- Clients see one more property on edition files; per ADR-0082 they ignore it if they do not use it. Android parses with unknown keys ignored.
- The name is the current file version's. A rename on disk shows after the next scan records it.
- Long names make the ebook row taller. Numeric cells no longer wrap, so the size stays on one line.

## Verification

- `go test ./internal/apicompat/...` accepts the change as additive; `scripts/contracts/compare.py` lists the difference in `amendments.json`.
- Checked in the real application (E2E serve harness, Chromium) at 1300 px and 420 px with a long-named EPUB: the whole name shows and wraps.

## Open questions

None within this record's scope.
