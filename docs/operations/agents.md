# Agent access over MCP (ADR-0149)

AI agents such as Claude Code, Claude, ChatGPT and Codex can work with Litara through its MCP server at
`<LITARA_PUBLIC_ORIGIN><LITARA_PUBLIC_PATH_PREFIX>/mcp`. Each connection acts for the person who approved it, with
only the capabilities they ticked, and never more than that person may do in Litara.

## Turning it on

Agent access is off until an administrator turns it on (`PUT /api/v1/admin/agent-access`, later a switch in
Admin › Setup › Integrations). It needs `LITARA_PUBLIC_ORIGIN`, which becomes the OAuth issuer. Hosted clients
(claude.ai, ChatGPT) need Litara on public HTTPS; Claude Code and Codex also work on a local address.

## Connecting a client

Clients sign in with OAuth 2.1; there are no API keys. Give the client the `/mcp` address and choose OAuth:

```sh
# Claude Code, then run /mcp inside it and pick litara to sign in
claude mcp add --transport http litara https://books.example.com/mcp
```

```toml
# Codex: ~/.codex/config.toml, then: codex mcp login litara
[mcp_servers.litara]
url = "https://books.example.com/mcp"
```

For claude.ai, Claude desktop and ChatGPT, add a custom connector with that address and leave the client ID and
secret empty. The client identifies itself (a Client ID Metadata Document, or dynamic registration), the browser
opens Litara's consent page, and you tick the capabilities it may use.

## Capabilities

| Capability | What it allows | Default policy |
| --- | --- | --- |
| `library:read` | Search and read titles, libraries and statistics | Everyone |
| `reading:read` | Your shelves, current reading and reading statistics | Everyone |
| `reading:write` | Save shelves and personal fields (not reading positions) | Everyone |
| `upkeep:read` | Needs attention, scans and the Upkeep reports | Admins |
| `upkeep:recommend` | Suggest a resolution for a Needs attention item | Admins |
| `upkeep:scan` | Start or cancel scans, refresh podcasts | Admins |
| `upkeep:resolve` | Resolve Needs attention items directly | Admins |
| `metadata:write` | Edit metadata and covers, merge authors | Admins |
| `files:write` | Change files on disk, with a confirmation step | Admins |

An administrator decides who may grant each one. Narrowing the policy takes the capability away from existing
connections at once. Admin status still gives no library content without a library grant; to limit an agent to
fewer libraries, connect it as a separate user with fewer grants.

## Suggested fixes

With `upkeep:recommend`, an agent leaves a suggested answer on a Needs attention item (`recommend_attention`). Every
administrator who manages that library sees it on the item in Upkeep, Needs attention, described in words with the
agent's reasoning, and applies or dismisses it. Nothing changes until someone applies it. With `upkeep:resolve` an
agent answers items itself (`resolve_attention`); leave that capability off unless you want that.

## Tokens, revocation and the audit log

Access tokens last an hour and refresh tokens 90 days, rotating on use; presenting a used refresh token again ends
the connection. People see and end their connections under `/api/v1/agent-connections`; administrators see everyone's
under `/api/v1/admin/agent-connections`. Every changing or refused tool call is written to the `agent_audit` table,
reads are counted per connection and day, and both are kept 90 days. Administrators read them under Upkeep, Agent
activity (`/api/v1/admin/agent-activity`), filtered by connection or outcome.
