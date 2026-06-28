-- name: CreateHeat :one
INSERT INTO heats (id, competition_id, prompt_id, status)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: StartHeat :exec
UPDATE heats SET status = 'active', started_at = now() WHERE id = $1;

-- name: SetHeatStatus :exec
UPDATE heats SET status = $2 WHERE id = $1;
