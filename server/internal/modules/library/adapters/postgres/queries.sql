-- name: CreateLibraryItem :exec
INSERT INTO library_items (
  id, org_id, scope, subject_code, content_type, audience, title, description,
  article_body, file_key, file_url, file_content_type, file_size_bytes, created_by, created_at, updated_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16);

-- name: GetLibraryItemByID :one
SELECT id, org_id, scope, subject_code, content_type, audience, title, description,
       article_body, file_key, file_url, file_content_type, file_size_bytes, created_by, created_at, updated_at
FROM library_items
WHERE id = $2
  AND (scope = 'platform' OR org_id = $1);

-- name: ListLibraryItems :many
SELECT id, org_id, scope, subject_code, content_type, audience, title, description,
       article_body, file_key, file_url, file_content_type, file_size_bytes, created_by, created_at, updated_at
FROM library_items
WHERE (
    (sqlc.arg(scope_filter)::text = '' AND (scope = 'platform' OR org_id = $1))
    OR (sqlc.arg(scope_filter)::text = 'platform' AND scope = 'platform')
    OR (sqlc.arg(scope_filter)::text = 'academy' AND scope = 'academy' AND org_id = $1)
  )
  AND (sqlc.arg(subject_code)::text = '' OR subject_code = sqlc.arg(subject_code)::text)
  AND (sqlc.arg(content_type)::text = '' OR content_type = sqlc.arg(content_type)::text)
  AND (sqlc.arg(include_teachers_only)::boolean = true OR audience = 'all_members')
ORDER BY created_at DESC, id DESC
LIMIT $2;

-- name: UpdateAcademyLibraryItem :one
UPDATE library_items
SET title = $3,
    description = $4,
    article_body = $5,
    subject_code = $6,
    audience = $7,
    updated_at = $8
WHERE scope = 'academy' AND org_id = $1 AND id = $2
RETURNING id, org_id, scope, subject_code, content_type, audience, title, description,
          article_body, file_key, file_url, file_content_type, file_size_bytes, created_by, created_at, updated_at;

-- name: DeleteAcademyLibraryItem :one
DELETE FROM library_items
WHERE scope = 'academy' AND org_id = $1 AND id = $2
RETURNING id, org_id, scope, subject_code, content_type, audience, title, description,
          article_body, file_key, file_url, file_content_type, file_size_bytes, created_by, created_at, updated_at;

-- name: LockAcademyStorage :exec
SELECT pg_advisory_xact_lock(hashtext('library_storage:' || $1::text));

-- name: SumAcademyStorageBytes :one
SELECT COALESCE(SUM(file_size_bytes), 0)::bigint
FROM library_items
WHERE scope = 'academy' AND org_id = $1;
