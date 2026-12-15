-- name: ListTenants :many
SELECT *
FROM tenants
WHERE deleted_at IS NULL
ORDER BY created_at
LIMIT 500;

-- name: GetTenantByID :one
SELECT *
FROM tenants
WHERE id = $1 AND deleted_at IS NULL;
