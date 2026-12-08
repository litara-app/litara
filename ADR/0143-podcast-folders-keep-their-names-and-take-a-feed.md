# ADR-0143: Podcast folders keep their own names and can be given a feed

Status: Accepted
Date: 2026-12-08
Decision owner: Repository owner

## Context

[ADR-0126](0126-podcasts.md) keeps old Litara's layout, `<root>/<slug of the podcast title>/<episode>.<ext>`, so an old
Litara podcast folder can be linked by a storage scan. The implementation enforced that slug shape on every folder: a
storage scan skipped any folder whose name was not lowercase letters, digits and dashes (`^[a-z0-9-]{1,80}$`), the
database refused other names, and streaming re-checked the shape.

On 2026-12-08 the owner pointed a podcast library at four folders of his own. The scan found one and reported "3 folders
skipped because their names are not podcast folder names": "Dan Carlin's Hardcore History" and "Linux Home Server Show"
failed on capitals, spaces and an apostrophe, and the third was empty. He also asked how to give such a podcast its RSS
subscription afterwards. There was no way: a podcast made from a folder has no feed, and subscribing always creates a
new podcast in a new slug folder, so its existing files never link to the feed's episodes.

## Decision

The owner approved on 2026-12-08: accept the folder names people use, list skipped folders with a reason, and add a way
to give a folder-made podcast its feed, matching its files to the feed's episodes on a best-effort basis ("I guess we
should do best effort for matching names in the feed"). In the same conversation he asked for the Podcasts page to drop
its tabs, show every podcast with whether it is subscribed, and offer subscribing and OPML import from a Subscribe button.

- **Folder names.** A podcast folder may have any single, visible folder name of at most 255 bytes of valid UTF-8 with no
  slash, backslash, colon or control character (`validDirName`). Folders Litara creates for a new subscription still use
  the slug of ADR-0126. The database check and the streaming and artwork checks use the same rule, so a stored name can
  never leave the library root.
- **Scan report.** The storage scan returns, besides the count, up to 100 skipped folders with a reason: `name` (the rule
  above), `no_audio` (no audio file directly inside; subfolders are not read) or `unreadable`. A folder that does not
  become a podcast because it holds no audio is now counted as skipped.
- **Add feed.** `POST /api/v1/podcasts/{podcastId}/feed` (management rights) gives a podcast with no feed its feed address.
  The podcast keeps its folder and becomes subscribed. A feed another podcast in the library uses is refused (409), as is
  a podcast that already has a feed.
- **Matching.** A stored file matches a feed episode when its name is old Litara's name for the episode GUID; otherwise
  when its name, compared as lowercase words, equals the title, holds the whole title (two words or more), is held by the
  title (two words or more), or shares at least 60% of distinct words. Each file and each episode is used once, best
  score first; a file with two equally good candidates is left alone. A matched file's episode takes the feed item's
  GUID, so progress and the file stay with it. Unmatched files stay listed as local episodes. Later storage scans use the
  same title matching for files dropped into a podcast with a feed.
- **Titles from folder names.** A folder or file name with a space or a capital letter is used as the title as it is;
  dashed slugs are still turned back into words.
- **Web.** The Podcasts page shows one list of every podcast with a Subscribed, Not subscribed or No feed badge; a
  Subscribe button opens a dialog with the feed address and OPML import. A podcast with no feed offers Add feed on its
  page to anyone who can manage it. The library's storage scan lists the skipped folders and why.

## Alternatives

- Keep the slug rule and only explain it better: the owner's folders would still need renaming by hand outside Litara.
- Rename folders to slugs during the scan: moves the owner's files without asking.
- Match only by old Litara's GUID file names: links nothing for folders filled by other tools.
- Match by publication date or episode number as well: more matches, but more wrong ones; left for later.

## Consequences

- An existing database keeps the old `dir_name` check until it is created afresh, because pre-production schema changes
  are folded into the init migration ([ADR-0030](0030-consolidate-preproduction-migrations.md)). Until then a scan of a
  folder with such a name fails on that check; dropping the constraint
  (`ALTER TABLE podcasts DROP CONSTRAINT podcasts_dir_name_check`) and restarting is enough on such a database.
- Matching is best effort: a file can be matched to the wrong episode when names are vague, and files named only by date
  or number usually stay unmatched.
- The API gains one additive operation and an additive response property ([ADR-0082](0082-api-compatibility-policy-and-enforcement.md)).
- Android shows the same podcasts; it gains no Add feed action in this change.

## Verification

Completed in the implementing change: unit tests for matching (GUID name, same words, containment, shared words, word
boundaries, ties) and for folder names and titles; a PostgreSQL integration test that scans a folder named "Dan Carlin's
Hardcore History", lists an empty folder as skipped, refuses Add feed to a non-administrator, adds the feed, matches one
file and leaves one, refuses a second feed, and links a later file by title on rescan; the full server suite and the API
baseline update; web typecheck and unit tests for the one-list Podcasts page, the Subscribe dialog, Add feed and the
skipped-folder list. Not verified: a run against the owner's own folders and real feeds.

## Open questions

None within this record's scope. Matching by date or episode number, reading season subfolders, and Add feed on Android
are possible follow-ups.
