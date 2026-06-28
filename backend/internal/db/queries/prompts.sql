-- name: CreatePrompt :one
INSERT INTO prompts (id, text, language, word_count)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetPrompt :one
SELECT * FROM prompts WHERE id = $1;
