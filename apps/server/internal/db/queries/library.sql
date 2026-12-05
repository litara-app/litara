-- name: InsertLibrary :one
INSERT INTO libraries (id, name, content) VALUES ($1, $2, COALESCE(sqlc.narg(content)::text, 'books')) RETURNING *;

-- name: GetLibraryConfig :one
-- provider_order and autofill_title_match are what applies to this library: the server's settings when it is allowed
-- online lookup, and nothing otherwise (ADR-0133).
SELECT lc.*,
       (CASE WHEN lc.online_lookup THEN COALESCE(ms.provider_order, '{}') ELSE '{}' END)::text[] AS provider_order,
       (lc.online_lookup AND COALESCE(ms.autofill_title_match, false))::boolean AS autofill_title_match
FROM library_config lc LEFT JOIN metadata_settings ms ON true
WHERE lc.library_id = $1;

-- name: UpsertLibraryConfig :one
INSERT INTO library_config (library_id, mode, root_path, follow_symlinks, sentinel_path, sentinel_sha256,
                            scan_interval_secs, verify_interval_secs, stability_secs, import_template,
                            writeback_backups, backup_root, online_lookup)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, COALESCE(sqlc.narg(online_lookup)::boolean, false))
ON CONFLICT (library_id) DO UPDATE SET
    mode = EXCLUDED.mode, root_path = EXCLUDED.root_path, follow_symlinks = EXCLUDED.follow_symlinks,
    sentinel_path = EXCLUDED.sentinel_path, sentinel_sha256 = EXCLUDED.sentinel_sha256,
    scan_interval_secs = EXCLUDED.scan_interval_secs, verify_interval_secs = EXCLUDED.verify_interval_secs,
    stability_secs = EXCLUDED.stability_secs, import_template = EXCLUDED.import_template,
    writeback_backups = EXCLUDED.writeback_backups, backup_root = EXCLUDED.backup_root,
    online_lookup = COALESCE(sqlc.narg(online_lookup)::boolean, library_config.online_lookup), updated_at = now()
RETURNING *;

-- name: GetRootHealth :one
SELECT * FROM root_health WHERE library_id = $1;

-- name: UpsertRootHealth :exec
INSERT INTO root_health (library_id, state, detail, checked_at) VALUES ($1, $2, $3, now())
ON CONFLICT (library_id) DO UPDATE SET state = EXCLUDED.state, detail = EXCLUDED.detail, checked_at = now();
