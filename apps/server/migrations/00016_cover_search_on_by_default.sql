-- +goose Up
-- Online cover search is on by default (ADR-0172, amending ADR-0086). Existing servers are turned on too: until now the
-- only switch could turn it on, never off, so no server has chosen to keep it off.
ALTER TABLE cover_settings ALTER COLUMN search_enabled SET DEFAULT true;
UPDATE cover_settings SET search_enabled = true, updated_at = now() WHERE singleton;

-- +goose Down
ALTER TABLE cover_settings ALTER COLUMN search_enabled SET DEFAULT false;
