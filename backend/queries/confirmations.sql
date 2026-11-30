-- name: CreateAIConfirmation :one
INSERT INTO ai_action_confirmations (
    owner_id, conversation_id, action_type, summary, payload, expires_at
) VALUES (
    $1, $2, $3, $4, $5, $6
)
RETURNING *;

-- name: GetAIConfirmation :one
SELECT * FROM ai_action_confirmations
WHERE id = $1 AND owner_id = $2;

-- name: MarkAIConfirmationStatus :one
UPDATE ai_action_confirmations
SET status = $3
WHERE id = $1 AND owner_id = $2 AND status = 'pending'
RETURNING *;
