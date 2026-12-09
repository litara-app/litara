-- Agent access over MCP (ADR-0149).

-- name: GetAgentSettings :one
SELECT enabled, updated_at FROM agent_settings WHERE singleton;

-- name: SetAgentEnabled :exec
UPDATE agent_settings SET enabled = sqlc.arg(enabled), updated_at = now(), updated_by = sqlc.arg(updated_by) WHERE singleton;

-- name: ListAgentPolicy :many
SELECT capability, grantable_by FROM agent_policy ORDER BY capability;

-- name: SetAgentPolicy :exec
INSERT INTO agent_policy (capability, grantable_by) VALUES (sqlc.arg(capability), sqlc.arg(grantable_by))
ON CONFLICT (capability) DO UPDATE SET grantable_by = EXCLUDED.grantable_by;

-- name: CountOAuthClients :one
SELECT count(*) FROM oauth_clients;

-- name: DeleteStaleOAuthClients :exec
-- Registered clients that never completed a connection within a day are dropped, keeping open registration bounded.
DELETE FROM oauth_clients c
WHERE c.created_at < now() - interval '1 day'
  AND NOT EXISTS (SELECT 1 FROM oauth_grants g WHERE g.client_id = c.id)
  AND NOT EXISTS (SELECT 1 FROM oauth_codes o WHERE o.client_id = c.id);

-- name: CreateOAuthClient :one
INSERT INTO oauth_clients (name, client_uri, redirect_uris) VALUES ($1, $2, $3) RETURNING *;

-- name: UpsertMetadataClient :one
INSERT INTO oauth_clients (metadata_url, name, client_uri, redirect_uris, fetched_at)
VALUES (sqlc.arg(metadata_url), sqlc.arg(name), sqlc.arg(client_uri), sqlc.arg(redirect_uris), now())
ON CONFLICT (metadata_url) DO UPDATE
SET name = EXCLUDED.name, client_uri = EXCLUDED.client_uri, redirect_uris = EXCLUDED.redirect_uris, fetched_at = now()
RETURNING *;

-- name: GetOAuthClient :one
SELECT * FROM oauth_clients WHERE id = $1;

-- name: GetOAuthClientByMetadataURL :one
SELECT * FROM oauth_clients WHERE metadata_url = $1;

-- name: DeleteExpiredOAuthCodes :exec
DELETE FROM oauth_codes WHERE expires_at < now();

-- name: CreateOAuthCode :exec
INSERT INTO oauth_codes (code_hash, client_id, user_id, redirect_uri, code_challenge, scopes, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: ConsumeOAuthCode :one
DELETE FROM oauth_codes WHERE code_hash = $1 RETURNING *;

-- name: UpsertOAuthGrant :one
-- One connection per person and client: connecting again replaces the capabilities and ends the old tokens.
INSERT INTO oauth_grants (client_id, user_id, scopes) VALUES ($1, $2, $3)
ON CONFLICT (client_id, user_id) DO UPDATE SET scopes = EXCLUDED.scopes, created_at = now()
RETURNING *;

-- name: DeleteGrantTokens :exec
DELETE FROM oauth_tokens WHERE grant_id = $1;

-- name: CreateOAuthToken :exec
INSERT INTO oauth_tokens (token_hash, grant_id, kind, expires_at) VALUES ($1, $2, $3, $4);

-- name: GetOAuthToken :one
SELECT t.token_hash, t.grant_id, t.kind, t.expires_at, t.used_at,
       g.client_id, g.user_id, g.scopes, c.name AS client_name,
       u.is_admin AS user_is_admin, u.active AS user_active
FROM oauth_tokens t
JOIN oauth_grants g ON g.id = t.grant_id
JOIN oauth_clients c ON c.id = g.client_id
JOIN users u ON u.id = g.user_id
WHERE t.token_hash = $1;

-- name: MarkRefreshUsed :execrows
UPDATE oauth_tokens SET used_at = now() WHERE token_hash = $1 AND kind = 'refresh' AND used_at IS NULL;

-- name: DeleteExpiredOAuthTokens :exec
DELETE FROM oauth_tokens WHERE expires_at < now();

-- name: TouchOAuthGrant :exec
UPDATE oauth_grants SET last_used_at = now()
WHERE id = $1 AND (last_used_at IS NULL OR last_used_at < now() - interval '1 minute');

-- name: DeleteOAuthGrant :one
DELETE FROM oauth_grants WHERE id = $1 RETURNING *;

-- name: DeleteOwnOAuthGrant :one
DELETE FROM oauth_grants WHERE id = $1 AND user_id = $2 RETURNING *;

-- name: SetGrantScopes :one
UPDATE oauth_grants SET scopes = $2 WHERE id = $1 RETURNING *;

-- name: GetOAuthGrant :one
SELECT * FROM oauth_grants WHERE id = $1;

-- name: ListAgentConnections :many
-- Connections, newest first; every person's when user_id is null.
SELECT g.id, g.user_id, g.scopes, g.created_at, g.last_used_at,
       c.name AS client_name, c.client_uri, c.metadata_url,
       u.username, u.display_name
FROM oauth_grants g
JOIN oauth_clients c ON c.id = g.client_id
JOIN users u ON u.id = g.user_id
WHERE sqlc.narg(user_id)::uuid IS NULL OR g.user_id = sqlc.narg(user_id)::uuid
ORDER BY g.created_at DESC, g.id;

-- name: InsertAgentAudit :exec
INSERT INTO agent_audit (user_id, grant_id, client_name, action, capability, targets, summary, outcome, detail, duration_ms)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);

-- name: CountAgentRead :exec
INSERT INTO agent_read_counts (grant_id, day, tool, calls) VALUES ($1, current_date, $2, 1)
ON CONFLICT (grant_id, day, tool) DO UPDATE SET calls = agent_read_counts.calls + 1;

-- name: PruneAgentAudit :execrows
DELETE FROM agent_audit WHERE at < now() - interval '90 days';

-- name: PruneAgentReadCounts :execrows
DELETE FROM agent_read_counts WHERE day < current_date - 90;

-- name: ListAgentAudit :many
SELECT a.id, a.at, a.client_name, coalesce(u.username, '') AS username, a.grant_id, a.action, a.capability, a.targets,
    a.summary, a.outcome, a.detail, a.duration_ms, count(*) OVER () AS total
FROM agent_audit a
LEFT JOIN users u ON u.id = a.user_id
WHERE (sqlc.narg(grant_id)::uuid IS NULL OR a.grant_id = sqlc.narg(grant_id))
  AND (sqlc.narg(outcome)::text IS NULL OR a.outcome = sqlc.narg(outcome))
ORDER BY a.at DESC, a.id DESC
LIMIT @lim OFFSET @off;

-- name: SumAgentReads :many
SELECT r.grant_id, coalesce(c.name, '') AS client_name, coalesce(u.username, '') AS username, r.tool, sum(r.calls)::bigint AS calls
FROM agent_read_counts r
LEFT JOIN oauth_grants g ON g.id = r.grant_id
LEFT JOIN oauth_clients c ON c.id = g.client_id
LEFT JOIN users u ON u.id = g.user_id
WHERE r.day >= current_date - 29
  AND (sqlc.narg(grant_id)::uuid IS NULL OR r.grant_id = sqlc.narg(grant_id))
GROUP BY r.grant_id, c.name, u.username, r.tool
ORDER BY calls DESC, r.tool;
