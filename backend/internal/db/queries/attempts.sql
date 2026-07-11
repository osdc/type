-- name: InsertReservedAttempt :one
-- Idempotent on (enrollment_id, idempotency_key): a replay returns no row.
INSERT INTO attempts (id, enrollment_id, competition_id, player_id, idempotency_key, state)
VALUES ($1, $2, $3, $4, $5, 'reserved')
ON CONFLICT (enrollment_id, idempotency_key) DO NOTHING
RETURNING *;

-- name: GetAttempt :one
SELECT * FROM attempts WHERE id = $1;

-- name: GetAttemptForCompetition :one
SELECT * FROM attempts WHERE id = $1 AND competition_id = $2;

-- name: GetCommittedAttemptAnalytics :one
SELECT sqlc.embed(a), p.text AS prompt_text
FROM attempts a
JOIN prompts p ON p.id = a.prompt_id
WHERE a.id = $1
  AND a.player_id = $2
  AND a.competition_id = $3
  AND a.state = 'committed';

-- name: GetAttemptByIdempotency :one
SELECT * FROM attempts WHERE enrollment_id = $1 AND idempotency_key = $2;

-- name: SetAttemptPrompt :exec
UPDATE attempts SET prompt_id = $2 WHERE id = $1;

-- name: SetAttemptHeat :exec
UPDATE attempts SET heat_id = $2 WHERE id = $1;

-- name: CommitAttempt :one
UPDATE attempts
SET state = 'committed',
    prompt_id = COALESCE($2, prompt_id),
    heat_id = COALESCE($3, heat_id),
    wpm = $4, accuracy = $5, score = $6, verdict = $7, anticheat_score = $8,
    held = COALESCE($7 = 'flagged', false),
    committed_at = now()
WHERE id = $1 AND state = 'reserved'
RETURNING *;

-- name: ForfeitAttempt :exec
UPDATE attempts SET state = 'forfeited' WHERE id = $1 AND state = 'reserved';

-- name: ListCommittedAttempts :many
SELECT * FROM attempts
WHERE enrollment_id = $1 AND state = 'committed' AND held = false AND verdict != 'flagged'
ORDER BY committed_at ASC;

-- name: GetPublicPlayerAttemptStats :one
SELECT count(*)::bigint AS total_runs,
       count(DISTINCT a.competition_id)::bigint AS competitions_played,
       COALESCE(avg(a.wpm), 0)::float8 AS avg_wpm,
       COALESCE(avg(a.accuracy), 0)::float8 AS avg_accuracy,
       COALESCE(max(a.wpm), 0)::float8 AS best_wpm
FROM attempts a
JOIN competitions c ON c.id = a.competition_id
WHERE a.player_id = $1
  AND a.state = 'committed'
  AND a.verdict = 'accepted'
  AND c.visibility = 'public'
  AND c.status IN ('open', 'closed', 'finalized');

-- name: ListRecentPublicPlayerAttempts :many
SELECT a.id AS attempt_id,
       c.name AS competition_name,
       c.join_code,
       a.wpm,
       a.accuracy,
       a.score,
       a.committed_at
FROM attempts a
JOIN competitions c ON c.id = a.competition_id
WHERE a.player_id = $1
  AND a.state = 'committed'
  AND a.verdict = 'accepted'
  AND c.visibility = 'public'
  AND c.status IN ('open', 'closed', 'finalized')
ORDER BY a.committed_at DESC NULLS LAST
LIMIT $2;

-- name: SetAttemptHeld :exec
UPDATE attempts SET held = $2 WHERE id = $1;

-- name: ReviewAttempt :one
-- Organizer review outcome: set the final verdict, adjusted score, and clear the
-- hold.
UPDATE attempts SET verdict = $2, score = $3, held = false
WHERE id = $1 AND competition_id = $4 AND state = 'committed' AND verdict = 'flagged'
RETURNING *;

-- name: ListEnrollmentsWithExcessAbandons :many
SELECT e.id, e.player_id, p.display_name, e.abandons, c.abandon_refund_cap
FROM enrollments e
JOIN players p ON p.id = e.player_id
JOIN competitions c ON c.id = e.competition_id
WHERE e.competition_id = $1 AND e.abandons > c.abandon_refund_cap
ORDER BY e.abandons DESC;
