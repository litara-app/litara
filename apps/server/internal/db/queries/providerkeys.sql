-- name: ListProviderKeys :many
SELECT provider, nonce, ciphertext, hint, updated_at FROM provider_keys ORDER BY provider;

-- name: UpsertProviderKey :one
INSERT INTO provider_keys (provider, nonce, ciphertext, hint) VALUES ($1, $2, $3, $4)
ON CONFLICT (provider) DO UPDATE SET nonce = EXCLUDED.nonce, ciphertext = EXCLUDED.ciphertext, hint = EXCLUDED.hint,
    updated_at = now()
RETURNING updated_at;

-- name: DeleteProviderKey :execrows
DELETE FROM provider_keys WHERE provider = $1;
