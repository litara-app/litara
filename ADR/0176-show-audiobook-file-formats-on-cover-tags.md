# ADR-0176: Show the audiobook's file format on cover tags

Status: Accepted
Date: 2026-12-11
Decision owner: Repository owner

## Context

Cover tiles in the library grid and on author and series pages carry format tags. The ebook tag names the format ("EPUB", or "EPUB +" when a title has several), but the audiobook tag always said "AUDIO". The title page's own cover already named the audio format (for example "M4B"), because it loads the title's recording files.

The library list (`GET /titles`, `POST /titles/search`) only said that a title has a recording: `formats` holds the single value `audio` for any recording ([ADR-0107](0107-one-filter-format-for-search-and-smart-shelves.md) keeps that value for filters). The `title_rows` function already works out each title's recording file extensions as `audio_formats` for the format filter, but the list response did not carry them.

On 2026-12-11 the owner asked for the audiobook tag to say the format instead of "AUDIO".

## Decision

The owner chose, on 2026-12-11, to show the audiobook's format on its tag:

1. `TitleRow` gains `audioFormats`: the distinct lower-case file extensions of the title's recordings in granted libraries, such as `m4b` or `mp3`, read from the existing `title_rows.audio_formats` column. It is an additive response property under [ADR-0082](0082-api-compatibility-policy-and-enforcement.md). `formats` is unchanged and keeps `audio`.
2. The audiobook tag on a cover tile shows that format in capitals. When a title's recordings use more than one format, it shows the first followed by " +", the same rule the ebook tag and the title page already use.
3. When a title has a recording but no known extension (an older server, or a file name without one), the tag still says "AUDIO".

## Alternatives

- Look up each tile's recordings from the browser, as tiles already do for ebook formats when a row lacks them: one request per tile on a page of hundreds.
- Show every format ("M4B / MP3"): does not fit the tag, and disagrees with the ebook tag's rule.
- Change `formats` to hold the audio extensions in place of `audio`: breaks the format filter and third-party clients that look for `audio`.

## Consequences

- The library grid, author pages and series pages name the audiobook format without extra requests.
- The Android app can use the same field for its own chips in a later change.

## Verification

- `go test ./internal/apicompat/...` and the contract comparison accept the additive field.
- Web unit tests cover the tag label for one format, mixed formats and no known format.

## Open questions

None within this record's scope.
