-- +goose Up
-- Each person's own Hardcover account (ADR-0169). A person connects with Hardcover's OAuth device sign-in; Litara
-- keeps the tokens encrypted with a key derived from LITARA_SECRET_KEY and uses them only for that person's library.
-- While a sign-in is waiting for approval the row holds the device code; once approved it holds the tokens.
CREATE TABLE hardcover_accounts (
    user_id            uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    state              text NOT NULL CHECK (state IN ('pending', 'connected', 'reconnect')),
    -- The waiting sign-in (state pending).
    device_nonce       bytea,
    device_code        bytea,
    user_code          text,
    verification_uri   text,
    verification_full  text,
    device_expires_at  timestamptz,
    poll_interval      integer NOT NULL DEFAULT 5 CHECK (poll_interval BETWEEN 1 AND 600),
    last_polled_at     timestamptz,
    -- The tokens (state connected or reconnect), sealed together as one JSON document.
    token_nonce        bytea,
    tokens             bytea,
    access_expires_at  timestamptz,
    scopes             text NOT NULL DEFAULT '',
    hardcover_user_id  bigint,
    hardcover_username text,
    connected_at       timestamptz,
    last_error         text,
    updated_at         timestamptz NOT NULL DEFAULT now(),
    CHECK ((state = 'pending') = (device_code IS NOT NULL)),
    CHECK ((device_code IS NULL) = (device_nonce IS NULL)),
    CHECK ((tokens IS NULL) = (token_nonce IS NULL)),
    CHECK (state = 'pending' OR tokens IS NOT NULL)
);

-- What each person syncs with Hardcover, in each direction (ADR-0169). Everything starts off: nothing is sent to or
-- taken from Hardcover until the person turns it on.
CREATE TABLE hardcover_sync_settings (
    user_id       uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    push_status   boolean NOT NULL DEFAULT false,
    push_progress boolean NOT NULL DEFAULT false,
    push_dates    boolean NOT NULL DEFAULT false,
    push_rating   boolean NOT NULL DEFAULT false,
    push_review   boolean NOT NULL DEFAULT false,
    push_owned    boolean NOT NULL DEFAULT false,
    pull_status   boolean NOT NULL DEFAULT false,
    pull_dates    boolean NOT NULL DEFAULT false,
    pull_rating   boolean NOT NULL DEFAULT false,
    pull_review   boolean NOT NULL DEFAULT false,
    updated_at    timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS hardcover_sync_settings;
DROP TABLE IF EXISTS hardcover_accounts;
