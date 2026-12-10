-- Each person's Hardcover account and sync choices (ADR-0169).

-- name: GetHardcoverAccount :one
SELECT * FROM hardcover_accounts WHERE user_id = $1;

-- name: StartHardcoverSignIn :one
-- A new sign-in replaces any earlier one, and any earlier connection: connecting again is how a person reconnects.
INSERT INTO hardcover_accounts (user_id, state, device_nonce, device_code, user_code, verification_uri, verification_full,
    device_expires_at, poll_interval, last_polled_at, token_nonce, tokens, access_expires_at, scopes, hardcover_user_id,
    hardcover_username, connected_at, last_error, updated_at)
VALUES (sqlc.arg(user_id), 'pending', sqlc.arg(device_nonce), sqlc.arg(device_code), sqlc.arg(user_code),
    sqlc.arg(verification_uri), sqlc.arg(verification_full), sqlc.arg(device_expires_at), sqlc.arg(poll_interval), NULL,
    NULL, NULL, NULL, '', NULL, NULL, NULL, NULL, now())
ON CONFLICT (user_id) DO UPDATE SET state = 'pending', device_nonce = EXCLUDED.device_nonce,
    device_code = EXCLUDED.device_code, user_code = EXCLUDED.user_code, verification_uri = EXCLUDED.verification_uri,
    verification_full = EXCLUDED.verification_full, device_expires_at = EXCLUDED.device_expires_at,
    poll_interval = EXCLUDED.poll_interval, last_polled_at = NULL, token_nonce = NULL, tokens = NULL,
    access_expires_at = NULL, scopes = '', hardcover_user_id = NULL, hardcover_username = NULL, connected_at = NULL,
    last_error = NULL, updated_at = now()
RETURNING *;

-- name: NoteHardcoverPoll :exec
UPDATE hardcover_accounts SET last_polled_at = sqlc.arg(polled_at), poll_interval = sqlc.arg(poll_interval), updated_at = now()
WHERE user_id = sqlc.arg(user_id) AND state = 'pending';

-- name: ConnectHardcover :one
UPDATE hardcover_accounts SET state = 'connected', device_nonce = NULL, device_code = NULL, user_code = NULL,
    verification_uri = NULL, verification_full = NULL, device_expires_at = NULL, last_polled_at = NULL,
    token_nonce = sqlc.arg(token_nonce), tokens = sqlc.arg(tokens), access_expires_at = sqlc.arg(access_expires_at),
    scopes = sqlc.arg(scopes), hardcover_user_id = sqlc.arg(hardcover_user_id),
    hardcover_username = sqlc.arg(hardcover_username), connected_at = now(), last_error = NULL, updated_at = now()
WHERE user_id = sqlc.arg(user_id)
RETURNING *;

-- name: StoreHardcoverTokens :exec
UPDATE hardcover_accounts SET state = 'connected', token_nonce = sqlc.arg(token_nonce), tokens = sqlc.arg(tokens),
    access_expires_at = sqlc.arg(access_expires_at), last_error = NULL, updated_at = now()
WHERE user_id = sqlc.arg(user_id) AND state <> 'pending';

-- name: MarkHardcoverReconnect :exec
UPDATE hardcover_accounts SET state = 'reconnect', last_error = sqlc.arg(last_error), updated_at = now()
WHERE user_id = sqlc.arg(user_id) AND state <> 'pending';

-- name: DeleteHardcoverAccount :one
DELETE FROM hardcover_accounts WHERE user_id = $1 RETURNING *;

-- name: GetHardcoverSyncSettings :one
SELECT * FROM hardcover_sync_settings WHERE user_id = $1;

-- name: PutHardcoverSyncSettings :one
INSERT INTO hardcover_sync_settings (user_id, push_status, push_progress, push_dates, push_rating, push_review,
    push_owned, pull_status, pull_dates, pull_rating, pull_review, updated_at)
VALUES (sqlc.arg(user_id), sqlc.arg(push_status), sqlc.arg(push_progress), sqlc.arg(push_dates), sqlc.arg(push_rating),
    sqlc.arg(push_review), sqlc.arg(push_owned), sqlc.arg(pull_status), sqlc.arg(pull_dates), sqlc.arg(pull_rating),
    sqlc.arg(pull_review), now())
ON CONFLICT (user_id) DO UPDATE SET push_status = EXCLUDED.push_status, push_progress = EXCLUDED.push_progress,
    push_dates = EXCLUDED.push_dates, push_rating = EXCLUDED.push_rating, push_review = EXCLUDED.push_review,
    push_owned = EXCLUDED.push_owned, pull_status = EXCLUDED.pull_status, pull_dates = EXCLUDED.pull_dates,
    pull_rating = EXCLUDED.pull_rating, pull_review = EXCLUDED.pull_review, updated_at = now()
RETURNING *;

-- ---- push (ADR-0170) ----------------------------------------------------------

-- name: ListHardcoverPushAccounts :many
-- Connected people with at least one push kind on.
SELECT a.user_id FROM hardcover_accounts a JOIN hardcover_sync_settings s ON s.user_id = a.user_id
WHERE a.state = 'connected' AND (s.push_status OR s.push_progress OR s.push_dates OR s.push_rating)
ORDER BY a.last_sync_at NULLS FIRST, a.user_id;

-- name: HardcoverPushCandidates :many
-- The person's titles that have anything to send: a picked or derived status, a rating, dates or a position.
-- Ids from editions the person can see come first; ISBNs come from editions and paper copies.
WITH c AS (
    SELECT p.title_id FROM title_personal p WHERE p.user_id = sqlc.arg(user_id)
    UNION SELECT e.title_id FROM edition_position_state s JOIN editions e ON e.id = s.edition_id WHERE s.user_id = sqlc.arg(user_id)
    UNION SELECT e.title_id FROM edition_completion_state s JOIN editions e ON e.id = s.edition_id WHERE s.user_id = sqlc.arg(user_id) AND s.finished
    UNION SELECT r.title_id FROM position_state s JOIN recordings r ON r.id = s.recording_id WHERE s.user_id = sqlc.arg(user_id)
    UNION SELECT r.title_id FROM completion_state s JOIN recordings r ON r.id = s.recording_id WHERE s.user_id = sqlc.arg(user_id) AND s.finished
    UNION SELECT p.title_id FROM paper_reading_state s JOIN physical_copies p ON p.id = s.copy_id WHERE s.user_id = sqlc.arg(user_id) AND s.status <> 'not_started'
)
SELECT t.id AS title_id, t.title,
    title_reading_status(sqlc.arg(user_id), t.id)::text AS status,
    tp.rating_halves, tp.started_at, tp.finished_at,
    COALESCE((SELECT NULLIF(effective_edition_field(e.id, 'hardcover_id') #>> '{}', '') FROM editions e
        WHERE e.title_id = t.id AND NULLIF(effective_edition_field(e.id, 'hardcover_id') #>> '{}', '') IS NOT NULL
        ORDER BY e.created_at, e.id LIMIT 1), '')::text AS hardcover_id,
    COALESCE((SELECT array_agg(DISTINCT x.v) FROM (
        SELECT effective_edition_field(e.id, 'isbn') #>> '{}' AS v FROM editions e WHERE e.title_id = t.id
        UNION ALL SELECT p.isbn FROM physical_copies p WHERE p.title_id = t.id AND p.removed_at IS NULL) x
        WHERE x.v IS NOT NULL AND x.v <> ''), '{}')::text[] AS isbns,
    -- The latest place the person reached, as a fraction (-1 when none), and whether it was listening.
    COALESCE((SELECT f.fraction FROM (
        SELECT s.end_fraction::float8 AS fraction, s.ended_at AS at FROM reading_sessions s JOIN editions e ON e.id = s.edition_id
            WHERE s.user_id = sqlc.arg(user_id) AND e.title_id = t.id AND s.end_fraction IS NOT NULL
        UNION ALL SELECT s.end_fraction::float8, s.ended_at FROM listening_sessions s JOIN recordings r ON r.id = s.recording_id
            WHERE s.user_id = sqlc.arg(user_id) AND r.title_id = t.id AND s.end_fraction IS NOT NULL
        UNION ALL SELECT (s.page::float8 / p.page_count), s.changed_at FROM paper_reading_state s JOIN physical_copies p ON p.id = s.copy_id
            WHERE s.user_id = sqlc.arg(user_id) AND p.title_id = t.id AND s.page IS NOT NULL AND p.page_count > 0 AND s.changed_at IS NOT NULL
        ) f ORDER BY f.at DESC LIMIT 1), -1)::float8 AS fraction,
    COALESCE((SELECT true FROM listening_sessions s JOIN recordings r ON r.id = s.recording_id
        WHERE s.user_id = sqlc.arg(user_id) AND r.title_id = t.id AND s.end_fraction IS NOT NULL
          AND s.ended_at >= ALL (SELECT x.ended_at FROM reading_sessions x JOIN editions e ON e.id = x.edition_id
              WHERE x.user_id = sqlc.arg(user_id) AND e.title_id = t.id AND x.end_fraction IS NOT NULL)
        LIMIT 1), false)::boolean AS listening,
    l.state AS link_state, l.matched_by, l.book_id, l.edition_id, l.user_book_id, l.pushed, l.checked_at
FROM c JOIN titles t ON t.id = c.title_id
LEFT JOIN title_personal tp ON tp.user_id = sqlc.arg(user_id) AND tp.title_id = t.id
LEFT JOIN hardcover_links l ON l.user_id = sqlc.arg(user_id) AND l.title_id = t.id
ORDER BY l.pushed_at NULLS FIRST, t.id;

-- name: PutHardcoverLink :exec
INSERT INTO hardcover_links (user_id, title_id, state, matched_by, book_id, edition_id, user_book_id, pushed, pushed_at, checked_at, last_error)
VALUES (sqlc.arg(user_id), sqlc.arg(title_id), sqlc.arg(state), sqlc.narg(matched_by), sqlc.narg(book_id), sqlc.narg(edition_id),
    sqlc.narg(user_book_id), sqlc.arg(pushed), sqlc.narg(pushed_at), sqlc.arg(checked_at), sqlc.narg(last_error))
ON CONFLICT (user_id, title_id) DO UPDATE SET state = EXCLUDED.state, matched_by = EXCLUDED.matched_by, book_id = EXCLUDED.book_id,
    edition_id = EXCLUDED.edition_id, user_book_id = EXCLUDED.user_book_id, pushed = EXCLUDED.pushed,
    pushed_at = EXCLUDED.pushed_at, checked_at = EXCLUDED.checked_at, last_error = EXCLUDED.last_error;

-- name: DeleteHardcoverLinks :exec
DELETE FROM hardcover_links WHERE user_id = $1;

-- name: NoteHardcoverSync :exec
UPDATE hardcover_accounts SET last_sync_at = sqlc.arg(at), last_sync_sent = sqlc.arg(sent), last_sync_failed = sqlc.arg(failed),
    last_sync_error = sqlc.narg(last_error)
WHERE user_id = sqlc.arg(user_id);

-- name: SetHardcoverUserID :exec
UPDATE hardcover_accounts SET hardcover_user_id = sqlc.arg(hardcover_user_id),
    hardcover_username = COALESCE(sqlc.narg(hardcover_username), hardcover_username)
WHERE user_id = sqlc.arg(user_id);

-- name: HardcoverUnmatched :many
SELECT l.title_id, t.title, t.authors FROM hardcover_links l JOIN titles t ON t.id = l.title_id
WHERE l.user_id = $1 AND l.state = 'not_found' ORDER BY lower(t.title), t.id LIMIT 200;

-- name: HardcoverLinkCounts :one
SELECT count(*) FILTER (WHERE state = 'matched')::bigint AS matched, count(*) FILTER (WHERE state = 'not_found')::bigint AS not_found,
    count(*) FILTER (WHERE last_error IS NOT NULL)::bigint AS failing
FROM hardcover_links WHERE user_id = $1;
