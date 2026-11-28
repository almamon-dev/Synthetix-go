-- name: GetUserByEmail :one
SELECT id, email, password_hash, full_name, is_active, created_at
FROM users
WHERE email = $1;

-- name: CreateUser :one
INSERT INTO users (email, password_hash, full_name)
VALUES ($1, $2, $3)
RETURNING id, email, full_name, is_active, created_at;

-- name: CreateTenant :one
INSERT INTO tenants (name, slug, currency, timezone)
VALUES ($1, $2, $3, $4)
RETURNING id, name, slug, plan, status, currency, timezone, created_at;

-- name: ListUserTenants :many
SELECT t.id, t.name, t.slug, t.plan, t.status, t.currency, r.name AS role_name
FROM tenant_memberships tm
JOIN tenants t ON t.id = tm.tenant_id
JOIN roles r ON r.id = tm.role_id
WHERE tm.user_id = $1 AND tm.status = 'active'
ORDER BY t.created_at ASC;

-- name: ListTenantMembers :many
SELECT tm.id, u.id AS user_id, u.email, u.full_name, r.id AS role_id, r.name AS role_name, tm.status, tm.joined_at
FROM tenant_memberships tm
JOIN users u ON u.id = tm.user_id
JOIN roles r ON r.id = tm.role_id
WHERE tm.tenant_id = $1
ORDER BY tm.joined_at DESC;

-- name: ListTenantRoles :many
SELECT id, tenant_id, name, description, is_system, created_at
FROM roles
WHERE tenant_id = $1
ORDER BY name ASC;

