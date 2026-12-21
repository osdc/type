-- name: CreatePracticeRun :one
INSERT INTO practice_runs (id, player_id, prompt_id, length_type, length_value, wpm, accuracy, verdict)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: GetPracticeRun :one
SELECT r.id, r.length_type, r.length_value, r.wpm, r.accuracy, r.verdict, r.created_at,
       p.display_name, p.username, p.avatar_url
FROM practice_runs r
JOIN players p ON p.id = r.player_id
WHERE r.id = $1 AND NOT p.banned;

-- name: ListRecentPracticeRuns :many
SELECT id, length_type, length_value, wpm, accuracy, created_at
FROM practice_runs
WHERE player_id = $1 AND verdict = 'accepted'
ORDER BY created_at DESC
LIMIT $2;

-- name: ListPracticeBests :many
SELECT DISTINCT ON (length_type, length_value)
       id, length_type, length_value, wpm, accuracy, created_at
FROM practice_runs
WHERE player_id = $1 AND verdict = 'accepted'
ORDER BY length_type, length_value, wpm DESC;
