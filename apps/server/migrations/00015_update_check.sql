-- +goose Up
-- The update check (ADR-0171). One row: whether the server asks GitHub for new Litara releases, and what the last
-- check found. The check starts on; an administrator can turn it off, and then the server never contacts GitHub for it.
CREATE TABLE update_check (
    singleton           boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    enabled             boolean NOT NULL DEFAULT true,
    checked_at          timestamptz,
    latest_version      text,
    latest_name         text,
    latest_url          text,
    latest_published_at timestamptz,
    last_error          text,
    updated_at          timestamptz NOT NULL DEFAULT now(),
    updated_by          uuid REFERENCES users (id) ON DELETE SET NULL
);
INSERT INTO update_check (singleton) VALUES (true);

-- +goose Down
DROP TABLE IF EXISTS update_check;
