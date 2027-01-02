-- name: InsertInvitation :exec
INSERT INTO identity_invitations (id, org_id, code_hash, role_code, invited_email, max_uses, used_count, expires_at, created_by, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);

-- name: GetInvitationByCodeHash :one
SELECT id, org_id, code_hash, role_code, invited_email, max_uses, used_count, expires_at, revoked_at, created_by, created_at
FROM identity_invitations
WHERE org_id = $1 AND code_hash = $2;

-- name: IncrementInvitationUse :execrows
UPDATE identity_invitations
SET used_count = used_count + 1
WHERE org_id = $1 AND id = $2 AND used_count < max_uses AND revoked_at IS NULL;

-- name: ListInvitations :many
SELECT id, org_id, code_hash, role_code, invited_email, max_uses, used_count, expires_at, revoked_at, created_by, created_at
FROM identity_invitations
WHERE org_id = $1
ORDER BY created_at DESC
LIMIT 50;

-- name: RevokeInvitation :execrows
UPDATE identity_invitations
SET revoked_at = $3
WHERE org_id = $1 AND id = $2 AND revoked_at IS NULL;

-- name: GetUserByID :one
SELECT id, email, password_hash, first_name, last_name, status, is_child, child_org_id, username, pin_hash, primary_guardian_id, created_at, updated_at
FROM users
WHERE id = $1;

-- name: GetUserByEmail :one
SELECT id, email, password_hash, first_name, last_name, status, is_child, child_org_id, username, pin_hash, primary_guardian_id, created_at, updated_at
FROM users
WHERE email = $1;

-- name: InsertAdultUser :exec
INSERT INTO users (id, email, password_hash, first_name, last_name, status, is_child, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, false, $7, $8);

-- name: InsertChildProfile :exec
INSERT INTO users (id, email, password_hash, first_name, last_name, status, is_child, child_org_id, username, pin_hash, primary_guardian_id, created_at, updated_at)
VALUES ($1, NULL, NULL, $2, $3, $4, true, $5, $6, $7, $8, $9, $10);

-- name: GetChildByUsername :one
SELECT id, email, password_hash, first_name, last_name, status, is_child, child_org_id, username, pin_hash, primary_guardian_id, created_at, updated_at
FROM users
WHERE is_child = true AND child_org_id = $1 AND username = $2;

-- name: EnsureMembership :exec
INSERT INTO organization_memberships (org_id, user_id, status)
VALUES ($1, $2, 'active')
ON CONFLICT (org_id, user_id) DO NOTHING;

-- name: HasActiveMembership :one
SELECT EXISTS (
  SELECT 1 FROM organization_memberships
  WHERE org_id = $1 AND user_id = $2 AND status = 'active'
) AS active;

-- name: LinkGuardianChild :exec
INSERT INTO identity_guardian_children (org_id, guardian_user_id, child_user_id, relationship)
VALUES ($1, $2, $3, $4)
ON CONFLICT (org_id, guardian_user_id, child_user_id) DO NOTHING;

-- name: CheckGuardianChildLink :one
SELECT EXISTS (
  SELECT 1 FROM identity_guardian_children
  WHERE org_id = $1 AND guardian_user_id = $2 AND child_user_id = $3
) AS linked;

-- name: ListGuardianChildren :many
SELECT u.id, u.email, u.password_hash, u.first_name, u.last_name, u.status, u.is_child, u.child_org_id, u.username, u.pin_hash, u.primary_guardian_id, u.created_at, u.updated_at
FROM identity_guardian_children gc
JOIN users u ON u.id = gc.child_user_id
WHERE gc.org_id = $1 AND gc.guardian_user_id = $2
ORDER BY u.created_at ASC;

-- name: ListChildGuardianIDs :many
SELECT guardian_user_id
FROM identity_guardian_children
WHERE org_id = $1 AND child_user_id = $2
ORDER BY created_at ASC;

-- name: UpdateAccountProfile :execrows
UPDATE users
SET first_name = $2,
    last_name = $3,
    updated_at = $4
WHERE id = $1;

-- name: InsertAuthSession :exec
INSERT INTO auth_sessions (id, org_id, user_id, refresh_hash, expires_at, created_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: GetAuthSessionByRefreshHash :one
SELECT id, org_id, user_id, refresh_hash, expires_at, revoked_at, created_at
FROM auth_sessions
WHERE org_id = $1 AND refresh_hash = $2
FOR UPDATE;

-- name: RevokeAuthSessionByRefreshHash :execrows
UPDATE auth_sessions
SET revoked_at = $3,
    last_used_at = $3
WHERE org_id = $1 AND refresh_hash = $2 AND revoked_at IS NULL;
