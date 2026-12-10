# ADR-0157: Turn the book drop on and off in Setup, with a check of its folder

Status: Accepted
Date: 2026-12-10
Decision owner: Repository owner
Amends: [ADR-0140](0140-book-drop-folder.md) (how the book drop is turned on), [ADR-0146](0146-admin-links-together-at-the-sidebar-foot.md) (the Admin entries at the sidebar foot)

## Context

[ADR-0140](0140-book-drop-folder.md) turned the book drop on by `LITARA_BOOK_DROP_PATH` alone, and its only screen was a
section of each managed library's page under Setup > Libraries. On 2026-12-10 the owner could not find it ("I don't see
anything in the sidebar for bookdrop"). Nothing in the web app said whether the variable was set, or whether the server
could reach and write to the folder it names.

## Decision

On 2026-12-10 the owner asked to "gate it in admin setup where you can toggle it on and off and in there will tell you
if you don't have the required path". This record implements that request:

- A server-wide switch, stored in a one-row `book_drop_settings` table (migration `00007_book_drop_settings.sql`), read
  and changed by administrators at `GET`/`PUT /admin/book-drop-settings`. The book drop works only when the switch is
  on and `LITARA_BOOK_DROP_PATH` is set; otherwise listing reports `enabled: false` and uploads, deletes and drop plans
  answer `404 book_drop_off`. Turning it on without the variable answers `409 book_drop_path_required`.
- The switch starts off, on new servers and on upgraded ones that already set the variable (the shipped compose file
  sets it), so the book drop appears only once an administrator turns it on.
- Each read of the settings checks the folder and reports one state with a message: `unset`, `missing` (cannot be
  reached, for example not mounted), `not_folder`, `not_writable` (checked by creating and removing one hidden file),
  `inside_library` (it contains, lies inside or is a library root, whose files a drop import would remove) or `ok`.
- Web: Setup gains a Book drop tab (`/admin/book-drop`) with the switch, the folder path and its state, and a Check again
  action. The switch is disabled while the variable is unset, and any state but `ok` is explained under it. While the
  switch is on, the same page holds the drop itself: uploads, the file list, a choice of managed library to import into,
  and the import plan.
- While the switch is on, the Admin block at the sidebar foot gains a Book drop entry between Upkeep and Setup, with the
  number of files waiting as the usual brass count. The drop section on a managed library's page stays, and follows the
  same switch.

## Alternatives

- Keep the variable as the only switch and only add a status line. The owner asked for a switch.
- Start the switch on when the variable is set. That would show the book drop on every compose install, which sets the
  variable by default.
- Put the drop's screen under Upkeep. Its work fills up as files arrive, as Upkeep lists do, but the owner asked for it
  under Setup, and one page keeps the switch beside what it turns on.

## Consequences

An upgraded server that used the book drop through a library page loses it until an administrator turns the switch on.
The folder check writes and removes one hidden `.litara-check-*.part` file in the drop folder on each settings read;
listing already skips hidden files. Turning the switch off leaves the folder's files where they are, and an import plan
already approved still runs and removes its files once verified. Android has no book drop screen, so it needs no change.

## Verification

Completed: `internal/bookdrop` unit test of every folder state, including that the write check leaves nothing behind;
the HTTP flow test checks the drop starts off, refuses uploads while off, refuses a non-administrator's switch change,
and works after the switch is turned on; web tests check the disabled switch and its explanation when the variable is
unset, saving the switch, only managed libraries offered as targets, and a read-only folder named as the problem. Not
checked: a real Docker bind mount, NAS share or Windows host.

## Open questions

None within this record's scope.
