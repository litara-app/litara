-- +goose Up
-- The book drop switch (ADR-0157). One row. The book drop starts off, also on a server that already sets
-- LITARA_BOOK_DROP_PATH, so an administrator turns it on in Setup > Book drop, where the folder's state is shown.
CREATE TABLE book_drop_settings (
    singleton  boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    enabled    boolean NOT NULL DEFAULT false,
    updated_at timestamptz NOT NULL DEFAULT now(),
    updated_by uuid REFERENCES users (id) ON DELETE SET NULL
);
INSERT INTO book_drop_settings (singleton) VALUES (true);

-- +goose Down
DROP TABLE IF EXISTS book_drop_settings;
