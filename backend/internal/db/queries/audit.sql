-- name: CreateRunAudit :exec
INSERT INTO runs_audit (attempt_id, keystrokes_blob, arrivals_blob)
VALUES ($1, $2, $3)
ON CONFLICT (attempt_id) DO NOTHING;

-- name: GetRunAudit :one
SELECT * FROM runs_audit WHERE attempt_id = $1;
