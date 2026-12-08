-- +goose Up
-- Agent access over MCP (ADR-0149): the admin switch, the capability policy, the OAuth 2.1 authorization server's
-- clients, codes, grants and tokens, and the agent audit log.

-- One row. Agent access starts off, so an upgrade exposes nothing new until an administrator turns it on.
CREATE TABLE agent_settings (
    singleton  boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    enabled    boolean NOT NULL DEFAULT false,
    updated_at timestamptz NOT NULL DEFAULT now(),
    updated_by uuid REFERENCES users (id) ON DELETE SET NULL
);
INSERT INTO agent_settings (singleton) VALUES (true);

-- Who may grant each capability to a connection. A capability with no row is grantable by nobody.
CREATE TABLE agent_policy (
    capability   text PRIMARY KEY CHECK (capability ~ '^[a-z]+:[a-z]+$'),
    grantable_by text NOT NULL CHECK (grantable_by IN ('admins', 'everyone', 'nobody'))
);
INSERT INTO agent_policy (capability, grantable_by) VALUES
    ('library:read', 'everyone'),
    ('reading:read', 'everyone'),
    ('reading:write', 'everyone'),
    ('upkeep:read', 'admins'),
    ('upkeep:recommend', 'admins'),
    ('upkeep:scan', 'admins'),
    ('upkeep:resolve', 'admins'),
    ('metadata:write', 'admins'),
    ('files:write', 'admins');

-- A registered client. Dynamic registration makes rows with no metadata_url; a Client ID Metadata Document client is
-- keyed by the URL it is identified by, and its name and redirect URIs are refreshed from that document.
CREATE TABLE oauth_clients (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    metadata_url  text UNIQUE,
    name          text NOT NULL,
    client_uri    text,
    redirect_uris text[] NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    fetched_at    timestamptz
);

-- Authorization codes live five minutes and are used once. Only the SHA-256 of a code is stored.
CREATE TABLE oauth_codes (
    code_hash      bytea PRIMARY KEY,
    client_id      uuid NOT NULL REFERENCES oauth_clients (id) ON DELETE CASCADE,
    user_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    redirect_uri   text NOT NULL,
    code_challenge text NOT NULL,
    scopes         text[] NOT NULL,
    expires_at     timestamptz NOT NULL
);

-- A connection: one person's approval of one client, with the capabilities ticked at consent.
CREATE TABLE oauth_grants (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    client_id    uuid NOT NULL REFERENCES oauth_clients (id) ON DELETE CASCADE,
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    scopes       text[] NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz,
    UNIQUE (client_id, user_id)
);
CREATE INDEX oauth_grants_user_idx ON oauth_grants (user_id);

-- Access (1 hour) and refresh (90 days, rotating) tokens. A used refresh token is kept, marked, until it expires, so
-- presenting it again is detected as reuse and ends the connection.
CREATE TABLE oauth_tokens (
    token_hash bytea PRIMARY KEY,
    grant_id   uuid NOT NULL REFERENCES oauth_grants (id) ON DELETE CASCADE,
    kind       text NOT NULL CHECK (kind IN ('access', 'refresh')),
    expires_at timestamptz NOT NULL,
    used_at    timestamptz
);
CREATE INDEX oauth_tokens_grant_idx ON oauth_tokens (grant_id);

-- Every changing or refused tool call, and every connection event. Kept 90 days.
CREATE TABLE agent_audit (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    at          timestamptz NOT NULL DEFAULT now(),
    user_id     uuid REFERENCES users (id) ON DELETE SET NULL,
    grant_id    uuid,
    client_name text NOT NULL,
    action      text NOT NULL,
    capability  text,
    targets     jsonb NOT NULL DEFAULT '{}',
    summary     text NOT NULL DEFAULT '',
    outcome     text NOT NULL CHECK (outcome IN ('done', 'refused', 'failed', 'awaiting_approval', 'event')),
    detail      text NOT NULL DEFAULT '',
    duration_ms integer NOT NULL DEFAULT 0
);
CREATE INDEX agent_audit_at_idx ON agent_audit (at DESC);
CREATE INDEX agent_audit_user_idx ON agent_audit (user_id, at DESC);

-- Reads are counted, not logged one by one.
CREATE TABLE agent_read_counts (
    grant_id uuid NOT NULL REFERENCES oauth_grants (id) ON DELETE CASCADE,
    day      date NOT NULL,
    tool     text NOT NULL,
    calls    integer NOT NULL DEFAULT 0,
    PRIMARY KEY (grant_id, day, tool)
);

-- +goose Down
DROP TABLE IF EXISTS agent_read_counts;
DROP TABLE IF EXISTS agent_audit;
DROP TABLE IF EXISTS oauth_tokens;
DROP TABLE IF EXISTS oauth_grants;
DROP TABLE IF EXISTS oauth_codes;
DROP TABLE IF EXISTS oauth_clients;
DROP TABLE IF EXISTS agent_policy;
DROP TABLE IF EXISTS agent_settings;
