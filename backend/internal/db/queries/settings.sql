-- name: ListSettings :many
SELECT key, value FROM server_settings;

-- name: GetSetting :one
SELECT value FROM server_settings WHERE key = $1;

-- name: UpsertSetting :exec
INSERT INTO server_settings (key, value)
VALUES ($1, $2)
ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value;
