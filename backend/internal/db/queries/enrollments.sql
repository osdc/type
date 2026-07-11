-- name: GetOrCreateEnrollment :one
-- credits_total is set on insert; on conflict the existing row is returned
-- unchanged (a no-op update so RETURNING yields the row).
INSERT INTO enrollments (id, competition_id, player_id, credits_total)
VALUES ($1, $2, $3, $4)
ON CONFLICT (competition_id, player_id)
DO UPDATE SET status = enrollments.status
RETURNING *;

-- name: GetEnrollment :one
SELECT * FROM enrollments WHERE id = $1;

-- name: GetEnrollmentByPlayer :one
SELECT * FROM enrollments WHERE competition_id = $1 AND player_id = $2;

-- name: ReserveCredit :one
-- Atomic capacity check + reservation. Returns no row if at capacity.
UPDATE enrollments
SET credits_reserved = credits_reserved + 1
WHERE id = $1 AND credits_used + credits_reserved < credits_total
RETURNING *;

-- name: CommitCredit :one
-- Moves a reserved credit to used. Returns no row if nothing to commit.
UPDATE enrollments
SET credits_reserved = credits_reserved - 1,
    credits_used = credits_used + 1
WHERE id = $1 AND credits_reserved > 0
RETURNING *;

-- name: UpdateEnrollmentAggregate :exec
-- Sets the aggregate and stamps qualified_at the first time the player qualifies.
UPDATE enrollments
SET agg_score = $2,
    agg_accuracy = $3,
    qualified = $4,
    qualified_at = CASE
        WHEN $4 AND qualified_at IS NULL THEN now()
        ELSE qualified_at
    END
WHERE id = $1;

-- name: ListPlayerCompetitions :many
-- Competitions the player has enrolled in, with their credit ledger, newest first.
SELECT sqlc.embed(c), e.credits_total, e.credits_used, e.credits_reserved
FROM enrollments e
JOIN competitions c ON c.id = e.competition_id
WHERE e.player_id = $1
ORDER BY e.created_at DESC;

-- name: ListLeaderboard :many
-- Qualified entries, ordered by aggregate score, then accuracy, then the earliest
-- qualifying time (§5 tie-break).
SELECT e.id, e.player_id, p.display_name, p.username, p.avatar_url,
       e.agg_score, e.agg_accuracy, e.credits_used, e.qualified_at
FROM enrollments e
JOIN players p ON p.id = e.player_id
WHERE e.competition_id = $1 AND e.qualified = true
ORDER BY e.agg_score DESC, e.agg_accuracy DESC, e.qualified_at ASC NULLS LAST
LIMIT $2;

-- name: ListFlaggedAttempts :many
-- Flagged committed attempts for organizer review, newest first.
SELECT a.*, p.display_name
FROM attempts a
JOIN players p ON p.id = a.player_id
WHERE a.competition_id = $1 AND a.verdict = 'flagged'
ORDER BY a.committed_at DESC;

-- name: RefundReserved :one
-- Refunds a reserved credit (no keys typed). Increments the abandon counter.
UPDATE enrollments
SET credits_reserved = credits_reserved - 1,
    abandons = abandons + 1
WHERE id = $1 AND credits_reserved > 0
RETURNING *;
