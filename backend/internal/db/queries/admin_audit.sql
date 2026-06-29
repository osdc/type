-- name: InsertAdminAudit :exec
INSERT INTO admin_audit_log (id, action, target_type, target_id, detail)
VALUES ($1, $2, $3, $4, $5);

-- name: ListAdminAudit :many
SELECT * FROM admin_audit_log
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;
