-- +goose Up
-- Suggested fixes for Needs attention (ADR-0149 decision 8): an agent with upkeep:recommend stores the resolution it
-- would choose, with its reasoning, and an administrator applies or dismisses it. One suggestion per item; a newer one
-- replaces it. Every administrator who manages the library sees it.
CREATE TABLE attention_recommendations (
    review_id   uuid PRIMARY KEY REFERENCES review_items (id) ON DELETE CASCADE,
    resolution  jsonb NOT NULL,
    note        text NOT NULL DEFAULT '' CHECK (length(note) <= 4000),
    -- Who suggested it: the connection's app and person. grant_id has no foreign key so the suggestion outlives a
    -- revoked connection.
    grant_id    uuid,
    client_name text NOT NULL,
    user_id     uuid REFERENCES users (id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE attention_recommendations;
