# Architecture decision records

Only Accepted records authorize implementation. Proposed records are discussion material. Acceptance comes from explicit user choices, recorded on the date in each ADR. For accepted records with open questions, only the stated decision is authorized.

| ID | Decision | Status |
| --- | --- | --- |
| [0001](0001-use-repository-adrs.md) | Enforce repository ADRs and archive the old stack | Accepted |
| [0002](0002-use-go-backend.md) | Build the backend in Go | Accepted |
| [0003](0003-start-fresh.md) | Original fresh-start migration exemption; replaced by 0063 | Superseded |
| [0004](0004-support-existing-and-managed-libraries.md) | Scan existing folders; offer managed imports | Accepted |
| [0005](0005-preserve-native-android-media.md) | Start from native Android; preserve Cast and Auto | Accepted |
| [0006](0006-model-titles-editions-and-files.md) | Separate titles, editions/recordings, and files | Accepted |
| [0007](0007-support-nas-book-storage.md) | Support NAS book folders with local state | Accepted |
| [0008](0008-use-postgresql.md) | Use PostgreSQL | Accepted |
| [0009](0009-open-versioned-api.md) | Publish an API open to third-party clients | Accepted |
| [0010](0010-react-mantine-web.md) | Original React/TypeScript/Mantine web decision; replaced by 0079 | Superseded |
| [0011](0011-first-usable-release.md) | Define the first usable release scope | Accepted |
| [0012](0012-mit-licensing-direction.md) | Original all-MIT direction; replaced by 0017 | Superseded |
| [0013](0013-library-access-local-login.md) | Per-user library access; local login first | Accepted |
| [0014](0014-protect-metadata-edits.md) | Protect edits; make overwrite/write-back explicit | Accepted |
| [0015](0015-reading-state-and-sync.md) | Reading state and sync conflicts | Accepted |
| [0016](0016-backend-process-and-tooling.md) | Backend topology and tooling | Accepted |
| [0017](0017-separate-android-agpl-license.md) | Android AGPL; backend/web MIT | Accepted |
| [0018](0018-stable-media-identities.md) | Play recordings using stable versioned file identities | Accepted |
| [0019](0019-file-anchored-audio-positions.md) | File/version plus millisecond audio positions | Accepted |
| [0020](0020-bearer-media-and-cast-proxy.md) | Bearer media requests and the phone Cast proxy | Accepted |
| [0021](0021-native-refresh-sessions.md) | Rotating native refresh tokens and device sessions | Accepted |
| [0022](0022-edition-recording-completion.md) | Edition/recording completion and title history | Accepted |
| [0023](0023-android-distribution-flavors.md) | Full and Cast-free F-Droid builds | Accepted |
| [0024](0024-go-backend-tooling.md) | Huma, sqlc/pgx, Goose, and River backend tooling | Accepted |
| [0025](0025-broad-format-targets.md) | Broad format targets and explicit capability states | Accepted |
| [0026](0026-evaluate-wasm-media-inspection.md) | Original WASM evaluation-first approach; replaced by 0028 | Superseded |
| [0027](0027-web-reader-engines.md) | Pristine Foliate, dedicated PDF.js, and Android reader preservation | Accepted |
| [0028](0028-bundle-native-ffmpeg-tools.md) | Bundle ffprobe/FFmpeg now; defer WASM testing | Accepted |
| [0029](0029-recording-manifests-and-chapters.md) | File-relative chapters, CUE precedence, and fallback file markers | Accepted |

| [0030](0030-consolidate-preproduction-migrations.md) | Consolidate application migrations into init until production; replaced by 0148 | Superseded |

| [0031](0031-admin-provisioned-accounts-and-library-grants.md) | Admin-provisioned accounts and explicit library grants | Accepted |
| [0032](0032-offline-access-and-account-logout.md) | Allow offline downloads until the next online access check | Accepted |

| [0033](0033-native-session-lifetimes.md) | Bound native access and refresh-session lifetimes | Accepted |

| [0034](0034-resume-conflict-choice.md) | Preserve competing resume positions and ask on resume | Accepted |

| [0035](0035-recording-natural-end-completion.md) | Complete recordings at natural end with manual controls | Accepted |

| [0036](0036-native-refresh-retry-and-revocation.md) | Make native refresh retries idempotent and revoke reused sessions | Accepted |

| [0037](0037-same-origin-web-session-cookies.md) | Use protected same-origin browser session cookies | Accepted |

| [0038](0038-api-discovery-and-conventions.md) | Use one versioned API, discovery and pagination convention | Accepted |

| [0039](0039-recording-readiness-and-offline-content-versions.md) | Gate incomplete recordings and retain versioned downloads | Accepted |

| [0040](0040-revisioned-audio-progress-protocol.md) | Use idempotent revisioned audio writes with explicit conflicts | Accepted |

| [0041](0041-opaque-credentials-and-browser-session-profile.md) | Use opaque credentials and a protected browser session profile | Accepted |

| [0042](0042-validate-whole-chapter-sources.md) | Validate chapter sources as a whole before falling back | Accepted |

| [0043](0043-t003-retention-and-seeded-integration-scope.md) | Retain sync evidence and scope T003 to a seeded integration slice | Accepted |

| [0044](0044-fingerprint-moves-and-content-replacements.md) | Match unique file moves and version changed bytes | Accepted |

| [0045](0045-conservative-grouping-and-manual-repair.md) | Group conservatively and preserve identities through manual repair | Accepted |

| [0046](0046-reviewed-copy-only-managed-imports.md) | Copy verified managed imports after explicit review | Accepted |

| [0047](0047-metadata-source-priority-and-protected-clears.md) | Prefer protected edits then sidecar metadata over embedded values | Accepted |

| [0048](0048-reviewed-in-file-metadata-writeback.md) | Include explicitly reviewed in-file metadata updates | Accepted |

| [0049](0049-opt-in-metadata-providers.md) | Include opt-in Open Library Google Books and Audnexus enrichment | Accepted |

| [0050](0050-mounted-nas-reconciliation-and-stability.md) | Reconcile OS-mounted libraries without destructive absence handling | Accepted |

| [0051](0051-optional-backups-per-library.md) | Make metadata write-back backups optional per library | Accepted |

| [0052](0052-fidelity-tested-tag-writing-formats.md) | Enable metadata writes only for fidelity-tested formats | Accepted |

| [0053](0053-reviewed-json-sidecar-export.md) | Offer previewed JSON sidecar export alongside in-file updates | Accepted |

| [0054](0054-per-library-modes-and-managed-naming.md) | Configure library modes and preview managed-import templates | Accepted |

| [0055](0055-unambiguous-sidecar-and-cue-association.md) | Associate sidecars and CUE only without ambiguity | Accepted |

| [0056](0056-shared-catalog-administrator-library-permissions.md) | Require administrator status and a library grant for catalog management | Accepted |

| [0057](0057-writeback-recovery-with-backups-off-by-default.md) | Default backups off while requiring recoverable staged writes | Accepted |

| [0058](0058-sha256-cache-and-content-verification.md) | Cache SHA-256 fingerprints with daily and manual verification | Accepted |

| [0059](0059-canonical-root-boundaries-and-explicit-health.md) | Contain paths and explicitly verify library root identity | Accepted |

| [0060](0060-provider-priority-and-identifier-match-review.md) | Configure provider priority and review uncertain metadata matches | Accepted |

| [0061](0061-audio-ordering-and-provisional-title-links.md) | Order audio from consistent evidence and review uncertain title links | Accepted |

| [0062](0062-target-litara-2-release.md) | Target 2.0.0 for the completed rebuild release | Accepted |

| [0063](0063-optional-legacy-data-import.md) | Require a personal-state migration path before 2.0.0 ships; replaced by 0128 | Superseded |

| [0064](0064-pause-github-actions-until-release-readiness.md) | Pause GitHub Actions until explicit release readiness; replaced by 0127 | Superseded |

| [0065](0065-ebook-editions-and-reading-state.md) | File-anchored ebook editions and revisioned reading state | Accepted |

| [0066](0066-private-annotations-and-shelves.md) | Private annotations and private/shared manual/smart shelves | Accepted |

| [0067](0067-isolated-web-readers-and-bounded-comic-extraction.md) | Isolated web readers and bounded comic extraction | Accepted |

| [0068](0068-web-offline-and-t005-client-scope.md) | Online web flows with recoverable pending writes | Accepted |

| [0069](0069-web-tooling-serving-and-t005-gap-ownership.md) | Same-origin web build and end-to-end T005 ownership | Accepted |

| [0070](0070-recording-repair-successors-and-retained-state.md) | Recording repair successors with retained source state | Accepted |
| [0071](0071-separate-reader-origin.md) | Serve the web reader from a separate origin; replaced by 0131 | Superseded |
| [0072](0072-cbr-cb7-extraction-libraries.md) | CBR and CB7 extraction libraries | Accepted |
| [0073](0073-t006-opds-acquisition-and-credentials.md) | T006 OPDS acquisition and app credentials | Accepted |
| [0074](0074-t006-smtp-ownership-and-delivery-recovery.md) | T006 SMTP ownership and recoverable delivery | Accepted |
| [0075](0075-t006-koreader-separate-source-and-identity.md) | T006 isolated KOReader positions and file identity | Accepted |
| [0076](0076-t006-koreader-device-revisions-and-conflicts.md) | T006 KOReader device credentials and retained conflicts | Accepted |
| [0077](0077-provider-identification-and-rate-limits.md) | Optional Open Library contact and per-provider request budgets | Accepted |
| [0078](0078-report-confirmed-ebook-damage.md) | Report confirmed ebook damage as incomplete | Accepted |
| [0079](0079-ui-sdk-only-web-interface.md) | Build the web interface with UI SDK only and remove Mantine | Accepted |
| [0080](0080-optional-short-browser-sessions.md) | Let people choose a shorter browser sign-in | Rejected |
| [0081](0081-book-details-rating-review-and-dates.md) | Add descriptive book details and personal rating, review and reading dates | Accepted |
| [0082](0082-api-compatibility-policy-and-enforcement.md) | Keep the versioned API compatible, and enforce it mechanically | Accepted |
| [0083](0083-tanstack-table-for-data-tables.md) | Use TanStack Table for the web app's data tables | Accepted |
| [0084](0084-tanstack-virtual-for-long-lists.md) | Use TanStack Virtual to window long lists and grids | Accepted |
| [0085](0085-stackable-filter-groups.md) | Let library filters stack into AND/OR groups | Accepted |
| [0086](0086-cover-replacement.md) | Let administrators replace a title's cover | Accepted |
| [0087](0087-hardcover-provider-search-cache-and-reviewed-autofill.md) | Add Hardcover, cache provider searches and offer reviewed auto-fill | Accepted |
| [0088](0088-goodreads-amazon-and-audible-metadata.md) | Decide whether to use Goodreads, Amazon and Audible metadata | Proposed |
| [0089](0089-notification-system.md) | Route responses to actions through a notification system | Accepted |
| [0090](0090-auto-fill-from-a-single-title-and-author-match.md) | Let auto-fill use one clear title-and-author match when a book has no identifier | Accepted |
| [0091](0091-bundle-open-licensed-reading-fonts.md) | Bundle open-licensed reading fonts with the app | Accepted |
| [0092](0092-record-reading-sessions.md) | Record every reading session | Accepted |
| [0093](0093-android-reader-parity-with-the-web-reader.md) | Bring the web reader's features to the Android reader | Accepted |
| [0094](0094-highlight-colour-and-style-in-annotations.md) | Store a highlight's color in the annotation | Accepted |
| [0095](0095-field-level-metadata-editing-and-provider-review.md) | Edit metadata per field with locks, provenance and reviewed provider apply | Accepted |
| [0096](0096-reconcile-metadata-editing-with-provider-and-cover-decisions.md) | Reconcile ADR-0095 with the Hardcover, auto-fill and cover decisions | Accepted |
| [0097](0097-metadata-field-locks.md) | Make metadata locks separate from edits | Accepted |
| [0098](0098-reading-stats-and-heatmap.md) | Reading stats and a reading heatmap | Accepted |
| [0099](0099-annotations-hub.md) | An annotations hub with search and export | Accepted |
| [0100](0100-author-and-series-directories.md) | Author and series directories | Accepted |
| [0101](0101-authors-by-last-name.md) | Sort and filter authors by last name by default | Accepted |
| [0102](0102-editable-lockable-author-data.md) | Pull, edit and lock author data as for books | Accepted |
| [0103](0103-series-data-and-missing-books.md) | Series data and books missing from the library | Accepted |
| [0104](0104-author-and-series-page-defaults.md) | Defaults for the author and series pages | Accepted |
| [0105](0105-author-photos-and-concurrent-edits.md) | Store author photos like covers and refuse out-of-date edits | Accepted |
| [0106](0106-provider-text-and-images.md) | Keep and credit author and series text and images from providers | Accepted |
| [0107](0107-one-filter-format-for-search-and-smart-shelves.md) | Use one filter format for library search and smart shelves | Accepted |
| [0108](0108-schema-names-in-api-compatibility.md) | Keep published schema names stable within `v1` | Accepted |
| [0109](0109-audiobook-listening-sessions.md) | Record audiobook listening sessions | Accepted |
| [0110](0110-audiobook-bookmarks.md) | Audiobook bookmarks | Accepted |
| [0111](0111-android-download-location.md) | Keep Android Litara downloads in phone storage | Accepted |
| [0112](0112-remove-the-bookorbit-client.md) | Remove the BookOrbit client from Android and abandon its data | Accepted |
| [0113](0113-android-pdf-highlighting.md) | How Android creates and draws PDF highlights | Accepted |
| [0114](0114-physical-books-in-2-0-0.md) | Physical books in 2.0.0 | Accepted |
| [0115](0115-goodreads-through-its-graphql-endpoint.md) | Add Goodreads as a metadata and cover source through its GraphQL endpoint | Accepted |
| [0116](0116-physical-copy-records.md) | Store physical copies as their own records | Accepted |
| [0117](0117-csv-import-of-paper-books.md) | Import paper books from a CSV file | Accepted |
| [0118](0118-android-editing-parity-and-background-annotations.md) | Android filter rules and shared editing, with background sending of annotations | Accepted |
| [0119](0119-web-first-run-setup.md) | First-run setup in the web app, protected by an operator-set setup password | Accepted |
| [0120](0120-folders-the-server-may-serve-from.md) | Folders the server may serve original files from | Accepted |
| [0121](0121-scans-fill-a-library-as-they-go.md) | A scan fills its library as it goes, and the app shows that it is scanning | Accepted |
| [0122](0122-library-creator-gets-access.md) | Creating a library in Administration gives its creator access | Accepted |
| [0123](0123-android-app-layout.md) | The Android app takes BookOrbit's layout | Accepted |
| [0124](0124-yearly-reading-goals.md) | Yearly reading goals | Accepted |
| [0125](0125-library-stats.md) | Library stats | Accepted |
| [0126](0126-podcasts.md) | Podcasts | Accepted |
| [0127](0127-re-enable-github-actions-for-validation-and-builds.md) | Re-enable GitHub Actions for validation and unsigned builds | Accepted |
| [0128](0128-meeting-the-2-0-migration-requirement.md) | Release 2.0.0 with a manual migration path; replaces the 0063 gate | Accepted |
| [0129](0129-publishing-the-2-0-container-image.md) | Publish the 2.0 image under a new name and keep v1 users from being prompted | Accepted |
| [0130](0130-server-migrates-on-startup.md) | The server applies database migrations at startup | Accepted |
| [0131](0131-same-origin-web-reader-with-neutralized-books.md) | Same-origin web reader with neutralized books and an off switch | Accepted |
| [0132](0132-metadata-provider-keys-stored-in-litara.md) | Store online metadata provider keys in Litara, write-only and masked | Accepted |
| [0133](0133-metadata-administration-and-full-scan-field-rules.md) | Give metadata its own administration tab and set field rules for a full metadata scan | Accepted |
| [0134](0134-needs-attention-list-for-scanner-questions.md) | Replace per-library reviews with a plain-language Needs attention list | Accepted |
| [0135](0135-rebuild-the-documentation-site-with-fuma-docs.md) | Rebuild the Litara documentation site with Fuma Docs on GitHub Pages | Accepted |
| [0136](0136-tools-area-and-on-demand-scans.md) | Add a Tools area and on-demand scans for every library or one | Accepted |
| [0137](0137-duplicate-books-missing-files-and-chapter-health-tools.md) | Add Duplicate books, Missing files and Chapter health tools | Accepted |
| [0138](0138-unmatched-details-files-leave-needs-attention.md) | Take unmatched details files out of Needs attention | Accepted |
| [0139](0139-per-library-field-rule-overrides.md) | Let a library override field rules for a full metadata scan | Accepted |
| [0140](0140-book-drop-folder.md) | Add a book drop folder that empties after verified imports | Accepted |
| [0141](0141-recommended-source-order-per-field.md) | Use a recommended source order per field when a field rule names no sources | Accepted |
| [0142](0142-on-this-page-and-section-search.md) | Show what is on long settings pages and let search find their sections | Accepted |
| [0143](0143-podcast-folders-keep-their-names-and-take-a-feed.md) | Podcast folders keep their own names and can be given a feed | Accepted |
| [0144](0144-author-name-normalization-and-merging.md) | Normalize author names, merge authors and suggest duplicates | Accepted |
| [0145](0145-library-stats-entries-open-filtered-library.md) | Let library stats entries open the library filtered to them | Accepted |
| [0146](0146-admin-links-together-at-the-sidebar-foot.md) | Put every admin link together at the sidebar foot, as Upkeep and Setup | Accepted |
| [0147](0147-semver-releases-with-release-please.md) | Make semver releases with release-please | Accepted |
| [0148](0148-freeze-the-schema-baseline-and-ship-incremental-migrations.md) | Freeze the schema baseline; ship every schema change as a new migration | Accepted |
| [0149](0149-mcp-server-with-oauth-and-capability-grants.md) | Serve MCP at /mcp with OAuth and per-capability grants | Accepted |
| [0150](0150-series-completion-new-and-upcoming-books.md) | Series completion with new and upcoming books | Accepted |
| [0151](0151-open-library-as-the-series-fallback.md) | Open Library as the series fallback | Accepted |
| [0152](0152-letter-jump-rail-for-library-and-authors.md) | A letter jump rail on the right edge of the library and the authors | Accepted |
| [0153](0153-publish-android-releases-to-the-self-hosted-f-droid-repo.md) | Publish signed Android releases to the self-hosted F-Droid repository | Accepted |
| [0154](0154-show-ebook-file-names-on-the-files-tab.md) | Show each ebook file's name on disk on the title's Files tab | Accepted |
| [0155](0155-series-suggestions-from-matched-lists.md) | Series suggestions from matched series lists | Accepted |
| [0156](0156-hardcover-first-in-the-recommended-source-order.md) | Put Hardcover first in the recommended source order and Goodreads last | Accepted |
| [0157](0157-book-drop-switch-in-setup.md) | Turn the book drop on and off in Setup, with a check of its folder | Accepted |
| [0158](0158-link-the-documentation-from-the-web-app.md) | Link the documentation and the source from the web app, with a guide mark on each page | Accepted |
| [0159](0159-puid-and-pgid.md) | Run the container as PUID:PGID, with writable cache and temporary folders | Accepted |
| [0160](0160-quiet-answer-for-a-missing-cover.md) | Answer a missing cover with 204 when the client asks for it | Accepted |
| [0161](0161-metadata-matching-in-the-book-drop.md) | Match book drop files with online metadata before import | Accepted |
| [0162](0162-online-lookup-for-paper-only-books.md) | Search online and Auto-fill for books held only on paper | Accepted |
| [0163](0163-reading-status-you-can-pick.md) | A reading status the person can pick, beside the automatic one | Accepted |
| [0164](0164-a-book-in-more-than-one-series.md) | A book in more than one series | Accepted |
| [0165](0165-scheduled-jobs-in-upkeep.md) | Show every scheduled job, its runs and failures in Upkeep | Accepted |
| [0166](0166-storage-checks-and-a-cache-that-falls-back.md) | Check every folder the server writes to, and fall back to a writable cache | Accepted |
| [0167](0167-keep-group-add-groups.md) | Keep the container's supplementary groups when dropping root | Accepted |
| [0168](0168-hardcover-rating-and-featured-series.md) | Hardcover's rating under the stars, and Hardcover's featured series | Accepted |
| [0169](0169-connect-hardcover-per-person.md) | Each person connects their own Hardcover account, with a choice per kind and direction | Accepted |
| [0170](0170-push-reading-to-hardcover.md) | Push each person's reading to their own Hardcover account | Accepted |
| [0171](0171-version-and-update-check.md) | Show the running version and check GitHub for newer releases | Accepted |
| [0172](0172-covers-in-search-online-results.md) | Offer each Search online result's cover, and search online for covers by default | Accepted |
| [0173](0173-every-hardcover-series.md) | Offer every series Hardcover lists when its metadata is pulled | Accepted |
| [0174](0174-android-themes-and-book-pages.md) | Android gets Clean and Reading Room themes, and new book, library and series layouts | Accepted |
| [0175](0175-coming-soon-countdown-and-timeline.md) | Coming soon leads with a countdown and a timeline by month | Accepted |
| [0176](0176-show-audiobook-file-formats-on-cover-tags.md) | Show the audiobook's file format on cover tags | Accepted |
| [0177](0177-reading-progress-on-covers.md) | Show reading progress as a foil line on covers, with a server default and a per-person choice | Accepted |
| [0178](0178-android-author-pages-and-author-lookup.md) | Android author pages get a new layout and online author lookup | Accepted |
| [0179](0179-coloured-author-placeholders.md) | Authors without a photo get a name-picked leather colour with gold initials | Proposed |
| [0180](0180-reading-progress-on-android-covers.md) | Draw the reading progress line on Android covers and offer the account's choice in Settings | Accepted |
| [0181](0181-android-reading-room-after-hours.md) | After Hours for Android Reading Room in dark mode | Accepted |
| [0182](0182-author-filter-suggestions.md) | Author rules in filters suggest author names from the library | Proposed |
| [0183](0183-one-series-for-every-file-of-a-book.md) | One series for every file of a book | Proposed |
| [0184](0184-android-catches-up-with-the-web.md) | Android catches up with the web's reader features | Accepted |
| [0185](0185-renaming-and-merging-series.md) | Renaming and merging series | Accepted |
| [0186](0186-author-merges-rename-the-books.md) | Author merges rename the books | Accepted |

## Workflow

1. Read [research](RESEARCH.md), relevant decisions, and the reference code.
2. Create a numbered proposal using [the template](TEMPLATE.md). Include concrete user-visible differences and meaningful alternatives.
3. Ask focused questions. Record the user's answer; do not assume the recommended option was selected.
4. Update status and index after explicit acceptance. Unanswered implementation choices remain open.
5. Reference governing accepted ADRs in implementation PRs/handoffs. Review behavior against the record.
6. To change an accepted decision, accept a new superseding ADR first, then mark/link the old one as Superseded. Do not erase the original rationale.

Statuses: Proposed, Accepted, Rejected, Superseded. No application implementation may rely on a Proposed or Rejected decision.

Run `pwsh -NoProfile -File scripts/Validate-Adrs.ps1`. CI checks numbering, metadata, sections, local links, and index status. Human review enforces decision substance and approval; automation does not infer either.
