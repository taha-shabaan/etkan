-- name: CreateAcademy :exec
INSERT INTO organizations (id, name, slug, status, plan, default_locale, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: SaveAcademy :execrows
UPDATE organizations
SET name = $2,
    status = $3,
    plan = $4,
    default_locale = $5,
    updated_at = $6
WHERE id = $1;

-- name: GetAcademyByID :one
SELECT id, name, slug, status, plan, default_locale, created_at, updated_at
FROM organizations
WHERE id = $1;

-- name: GetAcademyBySlug :one
SELECT id, name, slug, status, plan, default_locale, created_at, updated_at
FROM organizations
WHERE slug = $1;
