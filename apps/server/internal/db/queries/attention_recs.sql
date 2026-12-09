-- name: UpsertAttentionRecommendation :exec
INSERT INTO attention_recommendations (review_id, resolution, note, grant_id, client_name, user_id)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (review_id) DO UPDATE SET resolution = EXCLUDED.resolution, note = EXCLUDED.note, grant_id = EXCLUDED.grant_id,
    client_name = EXCLUDED.client_name, user_id = EXCLUDED.user_id, created_at = now();

-- name: DeleteAttentionRecommendation :execrows
DELETE FROM attention_recommendations WHERE review_id = $1;

-- name: ListAttentionRecommendations :many
SELECT r.review_id, r.resolution, r.note, r.client_name, r.created_at, coalesce(u.username, '') AS username
FROM attention_recommendations r
LEFT JOIN users u ON u.id = r.user_id
WHERE r.review_id = ANY(@ids::uuid[]);
