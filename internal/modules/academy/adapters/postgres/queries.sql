-- name: CreateAcademy :exec
INSERT INTO organizations (id, name, slug, status, plan, default_locale, grace_ends_at, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: SaveAcademy :execrows
UPDATE organizations
SET name = $2,
    status = $3,
    plan = $4,
    default_locale = $5,
    grace_ends_at = $6,
    updated_at = $7
WHERE id = $1;

-- name: GetAcademyByID :one
SELECT id, name, slug, status, plan, default_locale, grace_ends_at, created_at, updated_at
FROM organizations
WHERE id = $1;

-- name: GetAcademyBySlug :one
SELECT id, name, slug, status, plan, default_locale, grace_ends_at, created_at, updated_at
FROM organizations
WHERE slug = $1;

-- name: InsertAcademyRole :exec
INSERT INTO academy_roles (id, org_id, code, name, description, is_built_in, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: InsertAcademyRolePermission :exec
INSERT INTO academy_role_permissions (role_id, org_id, permission_code)
VALUES ($1, $2, $3);

-- name: UpdateAcademyRole :execrows
UPDATE academy_roles
SET name = $3,
    description = $4,
    updated_at = $5
WHERE org_id = $1 AND id = $2;

-- name: DeleteAcademyRolePermissions :exec
DELETE FROM academy_role_permissions
WHERE org_id = $1 AND role_id = $2;

-- name: DeleteAcademyRole :execrows
DELETE FROM academy_roles
WHERE org_id = $1 AND id = $2 AND is_built_in = false;

-- name: GetAcademyRoleByID :one
SELECT id, org_id, code, name, description, is_built_in, created_at, updated_at
FROM academy_roles
WHERE org_id = $1 AND id = $2;

-- name: ListAcademyRoles :many
SELECT id, org_id, code, name, description, is_built_in, created_at, updated_at
FROM academy_roles
WHERE org_id = $1
ORDER BY is_built_in DESC, created_at ASC;

-- name: ListAcademyRolePermissions :many
SELECT role_id, permission_code
FROM academy_role_permissions
WHERE org_id = $1
ORDER BY permission_code ASC;

-- name: DeleteAcademyMemberRoles :exec
DELETE FROM academy_member_roles
WHERE org_id = $1 AND user_id = $2;

-- name: InsertAcademyMemberRole :exec
INSERT INTO academy_member_roles (org_id, user_id, role_id)
VALUES ($1, $2, $3)
ON CONFLICT (org_id, user_id, role_id) DO NOTHING;

-- name: LoadUserAuthRows :many
SELECT ar.code AS role_code, arp.permission_code
FROM academy_member_roles amr
JOIN organization_memberships om ON om.org_id = amr.org_id AND om.user_id = amr.user_id AND om.status = 'active'
JOIN users u ON u.id = amr.user_id AND u.status = 'active'
JOIN academy_roles ar ON ar.id = amr.role_id AND ar.org_id = amr.org_id
LEFT JOIN academy_role_permissions arp ON arp.role_id = ar.id AND arp.org_id = ar.org_id
WHERE amr.org_id = $1 AND amr.user_id = $2
ORDER BY ar.code ASC, arp.permission_code ASC;

-- name: ListAcademyMemberships :many
SELECT user_id, status
FROM organization_memberships
WHERE org_id = $1
ORDER BY created_at ASC;

-- name: ListAcademyMemberRoleRows :many
SELECT amr.user_id, ar.id AS role_id, ar.name AS role_name, arp.permission_code
FROM academy_member_roles amr
JOIN academy_roles ar ON ar.id = amr.role_id AND ar.org_id = amr.org_id
LEFT JOIN academy_role_permissions arp ON arp.role_id = ar.id AND arp.org_id = ar.org_id
WHERE amr.org_id = $1
ORDER BY amr.user_id ASC, ar.is_built_in DESC, ar.name ASC;
