-- name: GetPlayerByGitHubID :one
SELECT * FROM players WHERE github_id = $1;

-- name: GetPlayer :one
SELECT * FROM players WHERE id = $1;

-- name: UpsertPlayer :one
INSERT INTO players (id, github_id, login, display_name, avatar_url)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (github_id) DO UPDATE
SET login = EXCLUDED.login,
    display_name = EXCLUDED.display_name,
    avatar_url = EXCLUDED.avatar_url
RETURNING *;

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
