-- +goose Up
-- The guide links switch (ADR-0158). One row. Guide links start on: a small mark beside each page title in the web
-- app opens that feature's page in the Litara documentation, and an administrator can hide them for everyone.
CREATE TABLE guide_link_settings (
    singleton  boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    enabled    boolean NOT NULL DEFAULT true,
    updated_at timestamptz NOT NULL DEFAULT now(),
    updated_by uuid REFERENCES users (id) ON DELETE SET NULL
);
INSERT INTO guide_link_settings (singleton) VALUES (true);

-- +goose Down
DROP TABLE IF EXISTS guide_link_settings;
