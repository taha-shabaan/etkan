-- name: CreateAcademy :exec
INSERT INTO organizations (id, name, slug, status, plan, default_locale, allow_self_registration, grace_ends_at, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);

-- name: SaveAcademy :execrows
UPDATE organizations
SET name = $2,
    status = $3,
    plan = $4,
    default_locale = $5,
    allow_self_registration = $6,
    grace_ends_at = $7,
    updated_at = $8
WHERE id = $1;

-- name: GetAcademyByID :one
SELECT id, name, slug, status, plan, default_locale, allow_self_registration, grace_ends_at, created_at, updated_at
FROM organizations
WHERE id = $1;

-- name: GetAcademyBySlug :one
SELECT id, name, slug, status, plan, default_locale, allow_self_registration, grace_ends_at, created_at, updated_at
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

-- name: InsertClassGroup :exec
INSERT INTO academy_class_groups (id, org_id, name, subject_code, teacher_id, max_students, status, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: GetClassGroupByID :one
SELECT id, org_id, name, subject_code, teacher_id, max_students, status, created_at, updated_at
FROM academy_class_groups
WHERE org_id = $1 AND id = $2;

-- name: GetClassGroupByIDForUpdate :one
SELECT id, org_id, name, subject_code, teacher_id, max_students, status, created_at, updated_at
FROM academy_class_groups
WHERE org_id = $1 AND id = $2
FOR UPDATE;

-- name: ListClassGroupsByAcademy :many
SELECT id, org_id, name, subject_code, teacher_id, max_students, status, created_at, updated_at
FROM academy_class_groups
WHERE org_id = $1
ORDER BY created_at ASC;

-- name: ListClassGroupsByTeacher :many
SELECT id, org_id, name, subject_code, teacher_id, max_students, status, created_at, updated_at
FROM academy_class_groups
WHERE org_id = $1 AND teacher_id = $2
ORDER BY created_at ASC;

-- name: ListActiveClassGroupsByTeacher :many
SELECT id, org_id, name, subject_code, teacher_id, max_students, status, created_at, updated_at
FROM academy_class_groups
WHERE org_id = $1 AND teacher_id = $2 AND status = 'active'
ORDER BY created_at ASC;

-- name: UpdateClassGroupTeacher :execrows
UPDATE academy_class_groups
SET teacher_id = $3,
    updated_at = $4
WHERE org_id = $1 AND id = $2;

-- name: InsertClassGroupStudent :exec
INSERT INTO academy_class_group_students (org_id, class_group_id, student_id, status, enrolled_at)
VALUES ($1, $2, $3, 'active', $4)
ON CONFLICT (org_id, class_group_id, student_id)
DO UPDATE SET status = 'active'
WHERE academy_class_group_students.status <> 'active';

-- name: CountActiveStudentsInClassGroup :one
SELECT COUNT(*)::int
FROM academy_class_group_students
WHERE org_id = $1 AND class_group_id = $2 AND status = 'active';

-- name: IsStudentEnrolledInClassGroup :one
SELECT EXISTS (
  SELECT 1
  FROM academy_class_group_students
  WHERE org_id = $1 AND class_group_id = $2 AND student_id = $3 AND status = 'active'
);

-- name: ListClassGroupStudentIDs :many
SELECT student_id
FROM academy_class_group_students
WHERE org_id = $1 AND class_group_id = $2 AND status = 'active'
ORDER BY enrolled_at ASC;

-- name: IsStudentAssignedToTeacher :one
SELECT EXISTS (
  SELECT 1
  FROM academy_class_group_students cgs
  JOIN academy_class_groups cg
    ON cg.org_id = cgs.org_id AND cg.id = cgs.class_group_id
  WHERE cgs.org_id = $1
    AND cg.teacher_id = $2
    AND cg.status = 'active'
    AND cgs.student_id = $3
    AND cgs.status = 'active'
);

-- name: ListAcademyTeachers :many
SELECT
  u.id AS user_id,
  u.first_name,
  u.last_name,
  u.email,
  om.status AS membership_status,
  om.created_at AS joined_at,
  (
    SELECT COUNT(*)::int
    FROM academy_class_groups cg
    WHERE cg.org_id = om.org_id AND cg.teacher_id = om.user_id AND cg.status = 'active'
  ) AS active_class_group_count
FROM organization_memberships om
JOIN users u ON u.id = om.user_id
WHERE om.org_id = $1
  AND (
    EXISTS (
      SELECT 1
      FROM academy_member_roles amr
      JOIN academy_roles ar ON ar.id = amr.role_id AND ar.org_id = amr.org_id
      WHERE amr.org_id = om.org_id AND amr.user_id = om.user_id AND ar.code = 'teacher'
    )
    OR (
      EXISTS (
        SELECT 1
        FROM academy_member_roles amr
        JOIN academy_roles ar ON ar.id = amr.role_id AND ar.org_id = amr.org_id
        WHERE amr.org_id = om.org_id AND amr.user_id = om.user_id AND ar.code = 'owner'
      )
      AND (
        EXISTS (
          SELECT 1
          FROM academy_class_groups cg
          WHERE cg.org_id = om.org_id AND cg.teacher_id = om.user_id
        )
        OR EXISTS (
          SELECT 1
          FROM academy_class_group_reassignments cgr
          WHERE cgr.org_id = om.org_id
            AND (cgr.previous_teacher_id = om.user_id OR cgr.new_teacher_id = om.user_id)
        )
      )
    )
  )
ORDER BY om.created_at ASC;

-- name: GetAcademyTeacherByID :one
SELECT
  u.id AS user_id,
  u.first_name,
  u.last_name,
  u.email,
  om.status AS membership_status,
  om.created_at AS joined_at
FROM organization_memberships om
JOIN users u ON u.id = om.user_id
WHERE om.org_id = $1
  AND om.user_id = $2
  AND EXISTS (
    SELECT 1
    FROM academy_member_roles amr
    JOIN academy_roles ar ON ar.id = amr.role_id AND ar.org_id = amr.org_id
    WHERE amr.org_id = om.org_id AND amr.user_id = om.user_id AND ar.code IN ('teacher', 'owner')
  );

-- name: MemberHasActiveRoleCode :one
SELECT EXISTS (
  SELECT 1
  FROM organization_memberships om
  JOIN users u ON u.id = om.user_id AND u.status = 'active'
  JOIN academy_member_roles amr ON amr.org_id = om.org_id AND amr.user_id = om.user_id
  JOIN academy_roles ar ON ar.id = amr.role_id AND ar.org_id = amr.org_id
  WHERE om.org_id = $1
    AND om.user_id = $2
    AND om.status = 'active'
    AND ar.code = ANY(sqlc.arg(role_codes)::text[])
);

-- name: MemberIsActiveOwner :one
SELECT EXISTS (
  SELECT 1
  FROM organization_memberships om
  JOIN users u ON u.id = om.user_id AND u.status = 'active'
  JOIN academy_member_roles amr ON amr.org_id = om.org_id AND amr.user_id = om.user_id
  JOIN academy_roles ar ON ar.id = amr.role_id AND ar.org_id = amr.org_id
  WHERE om.org_id = $1
    AND om.user_id = $2
    AND om.status = 'active'
    AND ar.code = 'owner'
);

-- name: CountActiveAcademyOwners :one
SELECT COUNT(DISTINCT om.user_id)::int
FROM organization_memberships om
JOIN users u ON u.id = om.user_id AND u.status = 'active'
JOIN academy_member_roles amr ON amr.org_id = om.org_id AND amr.user_id = om.user_id
JOIN academy_roles ar ON ar.id = amr.role_id AND ar.org_id = amr.org_id
WHERE om.org_id = $1
  AND om.status = 'active'
  AND ar.code = 'owner';

-- name: DisableAcademyMembership :execrows
UPDATE organization_memberships
SET status = 'disabled'
WHERE org_id = $1 AND user_id = $2;

-- name: ListAllAcademyStudents :many
SELECT
  u.id AS user_id,
  u.first_name,
  u.last_name,
  u.email,
  u.username,
  u.is_child,
  om.status AS membership_status,
  om.created_at AS joined_at
FROM organization_memberships om
JOIN users u ON u.id = om.user_id
WHERE om.org_id = $1
  AND EXISTS (
    SELECT 1
    FROM academy_member_roles amr
    JOIN academy_roles ar ON ar.id = amr.role_id AND ar.org_id = amr.org_id
    WHERE amr.org_id = om.org_id AND amr.user_id = om.user_id AND ar.code = 'student'
  )
ORDER BY om.created_at ASC;

-- name: ListTeacherStudents :many
SELECT DISTINCT
  u.id AS user_id,
  u.first_name,
  u.last_name,
  u.email,
  u.username,
  u.is_child,
  om.status AS membership_status,
  om.created_at AS joined_at
FROM academy_class_group_students cgs
JOIN academy_class_groups cg
  ON cg.org_id = cgs.org_id AND cg.id = cgs.class_group_id
JOIN organization_memberships om
  ON om.org_id = cgs.org_id AND om.user_id = cgs.student_id
JOIN users u ON u.id = om.user_id
WHERE cgs.org_id = $1
  AND cg.teacher_id = $2
  AND cg.status = 'active'
  AND cgs.status = 'active'
ORDER BY om.created_at ASC;

-- name: GetAcademyStudentByID :one
SELECT
  u.id AS user_id,
  u.first_name,
  u.last_name,
  u.email,
  u.username,
  u.is_child,
  om.status AS membership_status,
  om.created_at AS joined_at
FROM organization_memberships om
JOIN users u ON u.id = om.user_id
WHERE om.org_id = $1
  AND om.user_id = $2
  AND EXISTS (
    SELECT 1
    FROM academy_member_roles amr
    JOIN academy_roles ar ON ar.id = amr.role_id AND ar.org_id = amr.org_id
    WHERE amr.org_id = om.org_id AND amr.user_id = om.user_id AND ar.code = 'student'
  );

-- name: InsertClassGroupReassignment :exec
INSERT INTO academy_class_group_reassignments (id, org_id, class_group_id, previous_teacher_id, new_teacher_id, reassigned_by, reason, reassigned_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: ListClassGroupReassignments :many
SELECT id, org_id, class_group_id, previous_teacher_id, new_teacher_id, reassigned_by, reason, reassigned_at
FROM academy_class_group_reassignments
WHERE org_id = $1 AND class_group_id = $2
ORDER BY reassigned_at ASC;
