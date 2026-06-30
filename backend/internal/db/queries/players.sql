-- name: GetPlayerByGitHubID :one
SELECT * FROM players WHERE github_id = $1;

-- name: GetPlayer :one
SELECT * FROM players WHERE id = $1;

-- name: GetPlayerByUsername :one
SELECT * FROM players WHERE username = $1;

-- name: UpsertPlayer :one
-- On first login, seed username from the lower-cased GitHub login and mirror the
-- GitHub avatar. On subsequent logins, keep the GitHub avatar mirror current but
-- never clobber a user-chosen username, display name, or custom-uploaded avatar.
INSERT INTO players (id, github_id, login, display_name, username, avatar_url, github_avatar_url)
VALUES ($1, $2, $3, $4, lower($3), $5, $5)
ON CONFLICT (github_id) DO UPDATE
SET login = EXCLUDED.login,
    display_name = CASE WHEN players.has_custom_display_name
                        THEN players.display_name ELSE EXCLUDED.display_name END,
    github_avatar_url = EXCLUDED.github_avatar_url,
    avatar_url = CASE WHEN players.has_custom_avatar
                      THEN players.avatar_url ELSE EXCLUDED.avatar_url END
RETURNING *;

-- name: ListPlayers :many
SELECT * FROM players ORDER BY created_at DESC;

-- name: SearchPlayers :many
-- Admin user list with optional text search and organizer/banned filters.
SELECT * FROM players
WHERE (sqlc.narg('q')::text IS NULL
       OR login ILIKE '%' || sqlc.narg('q') || '%'
       OR display_name ILIKE '%' || sqlc.narg('q') || '%'
       OR username ILIKE '%' || sqlc.narg('q') || '%')
  AND (NOT sqlc.arg('organizers_only')::bool OR is_organizer)
  AND (NOT sqlc.arg('banned_only')::bool OR banned)
ORDER BY created_at DESC
LIMIT sqlc.arg('lim') OFFSET sqlc.arg('off');

-- name: SetPlayerDisplayName :one
UPDATE players SET display_name = $2, has_custom_display_name = true WHERE id = $1 RETURNING *;

-- name: SetPlayerUsername :one
UPDATE players SET username = $2 WHERE id = $1 RETURNING *;

-- name: SetPlayerAvatar :one
UPDATE players SET avatar_url = $2, has_custom_avatar = true WHERE id = $1 RETURNING *;

-- name: ResetPlayerAvatar :one
UPDATE players SET avatar_url = github_avatar_url, has_custom_avatar = false WHERE id = $1 RETURNING *;

-- name: SetPlayerOrganizer :one
UPDATE players SET is_organizer = $2 WHERE id = $1 RETURNING *;

-- name: SetPlayerBanned :one
UPDATE players SET banned = $2, banned_reason = $3 WHERE id = $1 RETURNING *;

-- name: GetOrganizerByGitHubID :one
SELECT * FROM organizers WHERE github_id = $1;

-- name: GetOrganizer :one
SELECT * FROM organizers WHERE id = $1;

-- name: UpsertOrganizer :one
INSERT INTO organizers (id, github_id, name)
VALUES ($1, $2, $3)
ON CONFLICT (github_id) DO UPDATE
SET name = EXCLUDED.name
RETURNING *;
