-- +goose Up
-- Reading progress on covers (ADR-0177). A title read as an ebook and heard as an audiobook at once has two places;
-- `combined` says which one the cover's bar shows: the one further ahead (the default), the ebook, the audiobook, the
-- one used most recently, both as two lines, or no bar at all.

-- The administrator's default, one row.
CREATE TABLE progress_bar_settings (
    singleton  boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    combined   text NOT NULL DEFAULT 'ahead' CHECK (combined IN ('ahead', 'ebook', 'audio', 'recent', 'both', 'off')),
    updated_at timestamptz NOT NULL DEFAULT now(),
    updated_by uuid REFERENCES users (id) ON DELETE SET NULL
);
INSERT INTO progress_bar_settings (singleton) VALUES (true);

-- A person's own choice. No row is "use the administrator's default".
CREATE TABLE user_progress_bar (
    user_id    uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    combined   text NOT NULL CHECK (combined IN ('ahead', 'ebook', 'audio', 'recent', 'both', 'off')),
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS user_progress_bar;
DROP TABLE IF EXISTS progress_bar_settings;
