-- The guide links switch (ADR-0158).

-- name: GetGuideLinkSettings :one
SELECT enabled, updated_at FROM guide_link_settings WHERE singleton;

-- name: SetGuideLinksEnabled :exec
UPDATE guide_link_settings SET enabled = sqlc.arg(enabled), updated_at = now(), updated_by = sqlc.arg(updated_by) WHERE singleton;
