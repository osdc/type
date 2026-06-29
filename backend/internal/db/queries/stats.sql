-- name: CountPlayers :one
SELECT count(*) FROM players;

-- name: CountBannedPlayers :one
SELECT count(*) FROM players WHERE banned;

-- name: CountOrganizerPlayers :one
SELECT count(*) FROM players WHERE is_organizer;

-- name: CountRecentSignups :one
-- New players in the last 7 days.
SELECT count(*) FROM players WHERE created_at > now() - interval '7 days';

-- name: CountCompetitionsByStatus :many
SELECT status, count(*) AS count FROM competitions GROUP BY status;

-- name: CountAttempts :one
SELECT count(*) FROM attempts;

-- name: CountCompetitionsHostedByGitHubID :one
-- Competitions a player has hosted, resolved through their organizer identity.
SELECT count(*) FROM competitions c
JOIN organizers o ON o.id = c.organizer_id
WHERE o.github_id = $1;

-- name: CountPublicCompetitionsHostedByGitHubID :one
SELECT count(*) FROM competitions c
JOIN organizers o ON o.id = c.organizer_id
WHERE o.github_id = $1
  AND c.visibility = 'public'
  AND c.status IN ('open', 'closed', 'finalized');

-- name: ListPublicCompetitionsByGitHubID :many
-- Public competitions hosted by a player, for their profile page.
SELECT c.*, (SELECT count(*) FROM enrollments e WHERE e.competition_id = c.id) AS player_count
FROM competitions c
JOIN organizers o ON o.id = c.organizer_id
WHERE o.github_id = $1
  AND c.visibility = 'public'
  AND c.status IN ('open', 'closed', 'finalized')
ORDER BY c.created_at DESC
LIMIT 50;

-- name: CountEnrollmentsByPlayer :one
SELECT count(*) FROM enrollments WHERE player_id = $1;
