-- name: GetWebReaderEnabled :one
-- The administrator's web reader switch (ADR-0131). A missing row means the default, on.
SELECT COALESCE((SELECT enabled FROM web_reader_settings WHERE singleton), true)::boolean AS enabled;

-- name: SetWebReaderEnabled :one
INSERT INTO web_reader_settings (singleton, enabled) VALUES (true, $1)
ON CONFLICT (singleton) DO UPDATE SET enabled = EXCLUDED.enabled, updated_at = now()
RETURNING enabled;
