-- name: CreateCompetition :one
INSERT INTO competitions (
    id, organizer_id, name, mode, attempts_n, scoring, min_attempts_to_qualify,
    prompt_language, prompt_length_type, prompt_length_value, accuracy_floor,
    abandon_refund_cap, timing_type, starts_at, duration_ms, opens_at, closes_at,
    join_code, status, visibility
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20
)
RETURNING *;

-- name: GetCompetition :one
SELECT * FROM competitions WHERE id = $1;

-- name: GetCompetitionByJoinCode :one
SELECT * FROM competitions WHERE join_code = $1;

-- name: ListCompetitionsByOrganizer :many
SELECT * FROM competitions WHERE organizer_id = $1 ORDER BY created_at DESC;

-- name: UpdateCompetitionConfig :one
-- Only allowed while in draft (enforced in the service layer and the WHERE clause).
UPDATE competitions SET
    name = $2, mode = $3, attempts_n = $4, scoring = $5, min_attempts_to_qualify = $6,
    prompt_language = $7, prompt_length_type = $8, prompt_length_value = $9,
    accuracy_floor = $10, abandon_refund_cap = $11, timing_type = $12,
    starts_at = $13, duration_ms = $14, opens_at = $15, closes_at = $16,
    visibility = $17
WHERE id = $1 AND status = 'draft'
RETURNING *;

-- name: UpdateCompetitionStatus :one
UPDATE competitions SET status = $2 WHERE id = $1 RETURNING *;

-- name: SetCompetitionVisibility :one
-- Visibility can be toggled at any point in the lifecycle (unlike config edits).
UPDATE competitions SET visibility = $2 WHERE id = $1 RETURNING *;

-- name: ListPublicCompetitions :many
-- The public discovery feed: published competitions players can find without a code.
SELECT c.*, o.name AS organizer_name,
       (SELECT count(*) FROM enrollments e WHERE e.competition_id = c.id) AS player_count
FROM competitions c
JOIN organizers o ON o.id = c.organizer_id
WHERE c.visibility = 'public' AND c.status IN ('open', 'closed', 'finalized')
ORDER BY c.created_at DESC
LIMIT $1;

-- name: DeleteCompetition :exec
DELETE FROM competitions WHERE id = $1 AND status = 'draft';

-- name: AdminDeleteCompetition :exec
-- Force-delete by a super-admin, regardless of status or ownership.
DELETE FROM competitions WHERE id = $1;

-- name: AdminListCompetitions :many
-- Cross-organizer competition list for the admin console, with owner + counts.
SELECT c.*, o.name AS organizer_name, o.github_id AS organizer_github_id,
       (SELECT count(*) FROM enrollments e WHERE e.competition_id = c.id) AS player_count
FROM competitions c
JOIN organizers o ON o.id = c.organizer_id
WHERE (sqlc.narg('status')::text IS NULL OR c.status = sqlc.narg('status'))
  AND (sqlc.narg('q')::text IS NULL
       OR c.name ILIKE '%' || sqlc.narg('q') || '%'
       OR o.name ILIKE '%' || sqlc.narg('q') || '%')
ORDER BY c.created_at DESC
LIMIT sqlc.arg('lim') OFFSET sqlc.arg('off');

-- name: GetCompetitionWithOwner :one
SELECT c.*, o.name AS organizer_name, o.github_id AS organizer_github_id,
       (SELECT count(*) FROM enrollments e WHERE e.competition_id = c.id) AS player_count
FROM competitions c
JOIN organizers o ON o.id = c.organizer_id
WHERE c.id = $1;

-- name: ListScheduledToOpen :many
-- Draft/scheduled competitions whose start time has arrived.
SELECT * FROM competitions
WHERE status = 'draft'
  AND ((timing_type = 'scheduled' AND starts_at <= now())
       OR (timing_type = 'window' AND opens_at <= now()));

-- name: ListOpenToClose :many
-- Open competitions whose window has elapsed.
SELECT * FROM competitions
WHERE status = 'open'
  AND ((timing_type = 'scheduled' AND starts_at + (duration_ms || ' milliseconds')::interval <= now())
       OR (timing_type = 'window' AND closes_at <= now()));
