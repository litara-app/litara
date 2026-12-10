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
