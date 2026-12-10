-- The book drop switch (ADR-0157).

-- name: GetBookDropSettings :one
SELECT enabled, updated_at FROM book_drop_settings WHERE singleton;

-- name: SetBookDropEnabled :exec
UPDATE book_drop_settings SET enabled = sqlc.arg(enabled), updated_at = now(), updated_by = sqlc.arg(updated_by) WHERE singleton;

-- name: ListLibraryRoots :many
-- Every library's root folder, so the book drop can say when it overlaps one.
SELECT c.library_id, c.root_path FROM library_config c ORDER BY c.library_id;
