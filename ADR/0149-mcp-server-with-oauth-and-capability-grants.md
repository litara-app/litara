# ADR-0149: Serve MCP at /mcp with OAuth and per-capability grants

Status: Accepted
Date: 2026-12-08
Decision owner: Repository owner

## Context

On 2026-12-08 the owner asked for MCP access into Litara: "For admins this might allow AI agents to do upkeep actions
like recommending actions for Needs attention, kicking off scans, and other options. I do want to be able to set
granular permissions for some things." He pointed to his Cookira project as the model.

Code observations on 2026-12-08, not runtime tests:

- **Cookira** (`github.com/deranjer/cookira`, `internal/oauth`, `internal/mcpserver`, `internal/auth`) serves MCP at
  `/mcp` with `modelcontextprotocol/go-sdk` over stateless Streamable HTTP. Agents connect through OAuth 2.1 only:
  RFC 9728/8414 discovery, RFC 7591 dynamic registration, authorization code with PKCE S256, 1-hour access tokens,
  rotating 90-day refresh tokens, revocation, all secrets stored as SHA-256 hashes, per-IP rate limits on the
  unauthenticated endpoints. `/mcp` accepts only OAuth tokens and the REST API rejects them. A person picks read-only
  or read-write on a consent page, and the connection is listed and revocable under Settings › Connected apps. Every
  tool calls the same service layer as the REST API.
- **Litara** already has the actions an agent would take, as `/api/v1` operations: `listAttention`, `resolveReview`,
  `startScan`, `startMetadataScan`, `cancelMetadataScan`, `refreshPodcast`, the Upkeep reports (`listDuplicates`,
  `listMissingFiles`, `listChapterHealth`), and personal reading operations (`listShelves`, `putShelf`,
  `getContinueReading`, `getReadingStats`, `putTitlePersonal`). It has a public origin setting
  (`LITARA_PUBLIC_ORIGIN`, `LITARA_PUBLIC_PATH_PREFIX`).
- The **MCP 2026-07-28 revision** makes the protocol stateless, prefers Client ID Metadata Documents (CIMD) over
  dynamic registration (now deprecated, not removed) and asks authorization servers to return `iss` (RFC 9207).
  go-sdk v1.8.0 negotiates 2026-07-28 only in stateless mode.
- Accepted records that bound this: [ADR-0013](0013-library-access-local-login.md) and
  [ADR-0031](0031-admin-provisioned-accounts-and-library-grants.md) (admin powers do not grant library content),
  [ADR-0041](0041-opaque-credentials-and-browser-session-profile.md) (opaque server-side credentials),
  [ADR-0073](0073-t006-opds-acquisition-and-credentials.md) (protocol credentials never gain general API authority),
  [ADR-0082](0082-api-compatibility-policy-and-enforcement.md) (the `/api/v1` compatibility promise) and
  [ADR-0148](0148-freeze-the-schema-baseline-and-ship-incremental-migrations.md) (schema changes are new migrations).

The design was shown in https://claude.ai/artifact/F7JFxKo4D1eeKT4dXQjsDU.

## Decision

On 2026-12-08 the owner approved that design ("Approve, start building") and answered its questions: OAuth only like
Cookira, reading tools for every person in the first release, and audit rows kept 90 days.

1. **Transport.** The Go server serves MCP at `<public origin><path prefix>/mcp` with go-sdk over stateless
   Streamable HTTP (MCP 2026-07-28). `/mcp` validates `Origin`. Long jobs are started by one tool and reported by
   another; no call holds a request open for a job.
2. **Off until an admin turns it on.** An admin switch enables `/mcp` and the OAuth endpoints; it starts off, so an
   upgrade exposes nothing new.
3. **OAuth 2.1 only, as in Cookira.** No static API keys or long-lived tokens. Discovery, CIMD with dynamic
   registration as fallback, authorization code with PKCE S256, `iss` in the authorization response, 1-hour access
   tokens, rotating 90-day refresh tokens, revocation, SHA-256-hashed secrets and per-IP rate limits. `/mcp` accepts
   only these tokens; `/api/v1` rejects them; login sessions and OPDS/KOReader app passwords are rejected by `/mcp`.
   Approving a connection needs a person's browser login.
4. **Capabilities are OAuth scopes**, chosen per connection on the consent page:
   `library:read`, `reading:read`, `reading:write`, `upkeep:read`, `upkeep:recommend`, `upkeep:scan`,
   `upkeep:resolve`, `metadata:write`, `files:write`. A missing one is answered with `insufficient_scope`.
5. **Effective access is an intersection, checked on every call:** the capabilities granted at consent, the admin
   policy for that person, and what the person may do in Litara now (account active, admin or not, current library
   grants). Admin capability still gives no library content without a grant. On 2026-12-08 the owner dropped a
   per-connection library picker from the first release, because library grants are checked inside the SQL queries;
   to limit an agent to fewer libraries, connect it as a separate user with fewer grants. Narrowing the policy removes the capability from existing connections at once. Editing a connection can
   only narrow it; widening goes through consent again.
6. **Admin policy.** Admin › Setup › Integrations holds one row per capability with "Admins / Everyone / Nobody".
   Defaults: `library:read`, `reading:*` for everyone; `upkeep:*`, `metadata:write`, `files:write` for admins.
7. **Never over MCP:** user management, library grants, provider keys, SMTP, setup and approving connections.
8. **Risky actions.** Needs attention defaults to recommend-then-apply: `upkeep:recommend` stores a suggested
   resolution with reasoning on the item and a person applies it in Upkeep. `upkeep:resolve` resolves directly.
   `files:write` actions use plan-then-confirm: a plan tool returns the plan and a single-use code (10 minutes, bound
   to the connection and the plan's inputs) that `confirm_plan` redeems; per connection, the code can instead require a
   person's approval in Upkeep, which is the default for `files:write`. Tools carry MCP annotations
   (`readOnlyHint`, `destructiveHint`, `idempotentHint`), but Litara's own checks are the guard.
9. **First release tools:** `whoami`, `list_libraries`, `search_titles`, `get_title`, `library_stats`,
   `list_attention`, `upkeep_report`, `list_scans`, `recommend_attention`, `resolve_attention`,
   `start_library_scan`, `start_metadata_scan`, `cancel_metadata_scan`, `refresh_podcast`, `currently_reading`,
   `list_shelves`, `reading_stats`, `save_shelf`, `set_title_personal`. Each runs the `/api/v1` operations the apps
   use, in process, as the connection's person, so Litara's own admin and library-grant checks apply; an agent may
   run only the operations its tools need. Reading positions and progress stay out of MCP. Metadata and
   `files:write` tools come later.
10. **Audit.** Every changing or refused call writes an `agent_audit` row (time, person, connection, tool,
    capability, targets, argument summary without secrets, outcome, duration); reads are counted per connection per
    day. Connection events are logged too. Rows are kept 90 days, pruned by a daily job. Changes also carry the
    agent as actor where Litara already keeps history.
11. **UI.** Consent page at `/oauth/authorize`; Settings › Connected apps beside app passwords; an "AI agents (MCP)"
    section in Admin › Setup › Integrations with the switch, URL, policy and every connection; agent suggestions and
    pending plans in Admin › Upkeep › Needs attention, and an Agent activity page in Upkeep.
12. **Schema** follows ADR-0148: new numbered migrations, never `00001_init.sql`.
13. **Compatibility.** `/mcp` is outside `/api/v1`, so ADR-0082's OpenAPI check does not cover it; a snapshot test of
    tool names and input schemas guards against silent changes.

## Alternatives

- **Static API keys or long-lived tokens** for unattended agents: simpler for scripts, but a leaked key lasts until
  noticed; declined in favour of Cookira's OAuth-only approach. A rotating refresh token keeps an agent connected if
  it runs at least every 90 days.
- **Read-only or read-write, as in Cookira:** too coarse for "granular permissions"; an upkeep agent would get file
  writes with scans.
- **Per-tool permissions:** finest control, but a long consent page and a grant list that changes with every new tool.
- **A separate MCP process or sidecar calling `/api/v1`:** another deployable and a second credential path.
- **Relying on the client to ask before destructive calls:** not every client does; kept only as a hint.

## Consequences

- Hosted clients (claude.ai, ChatGPT) need Litara on public HTTPS with `LITARA_PUBLIC_ORIGIN` set; local clients work
  against `http://localhost` in development.
- New tables (OAuth clients, codes, grants, tokens, policy, audit, attention recommendations, pending plans) arrive as
  migrations.
- A new capability needs a policy default and consent wording; a new tool needs a capability and the snapshot update.
- Android needs no change.

## Verification

Planned, not yet done:

- Integration tests: discovery, CIMD and dynamic registration, PKCE, refresh rotation and reuse detection, revocation,
  `/api/v1` rejecting MCP tokens and `/mcp` rejecting sessions and app passwords.
- Permission tests: every tool refuses without its capability, outside the person's library grants, after the policy is
  narrowed, after admin is removed, and for an admin without a library grant.
- Confirmation tests: a confirm code is single-use, expires, is bound to its connection, and fails if inputs change.
- Audit rows for changing and refused calls; pruning after 90 days.
- A real client (Claude Code) connects, lists Needs attention, recommends a resolution and starts a scan.

## Open questions

- Settled 2026-12-09: an agent's Needs attention suggestion is shown to every administrator who manages the library,
  with the app and person it came through, since any of them may resolve the item. Applying it is the ordinary
  resolve; dismissing it leaves the item open.
