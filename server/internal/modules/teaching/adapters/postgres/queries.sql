-- name: InsertSession :exec
INSERT INTO teaching_sessions (id, org_id, class_group_id, teacher_id, starts_at, ends_at, status, meeting_url, idempotency_key, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11);

-- name: GetSessionByID :one
SELECT id, org_id, class_group_id, teacher_id, starts_at, ends_at, status, meeting_url, idempotency_key, created_at, updated_at
FROM teaching_sessions
WHERE org_id = $1 AND id = $2;

-- name: GetSessionByIDForUpdate :one
SELECT id, org_id, class_group_id, teacher_id, starts_at, ends_at, status, meeting_url, idempotency_key, created_at, updated_at
FROM teaching_sessions
WHERE org_id = $1 AND id = $2
FOR UPDATE;

-- name: GetSessionByIdempotencyKey :one
SELECT id, org_id, class_group_id, teacher_id, starts_at, ends_at, status, meeting_url, idempotency_key, created_at, updated_at
FROM teaching_sessions
WHERE org_id = $1 AND idempotency_key = $2;

-- name: ListSessionsByAcademy :many
SELECT id, org_id, class_group_id, teacher_id, starts_at, ends_at, status, meeting_url, idempotency_key, created_at, updated_at
FROM teaching_sessions
WHERE org_id = $1
ORDER BY starts_at ASC;

-- name: ListSessionsByTeacher :many
SELECT id, org_id, class_group_id, teacher_id, starts_at, ends_at, status, meeting_url, idempotency_key, created_at, updated_at
FROM teaching_sessions
WHERE org_id = $1 AND teacher_id = $2
ORDER BY starts_at ASC;

-- name: ListSessionsByStudent :many
SELECT ts.id, ts.org_id, ts.class_group_id, ts.teacher_id, ts.starts_at, ts.ends_at, ts.status, ts.meeting_url, ts.idempotency_key, ts.created_at, ts.updated_at
FROM teaching_sessions ts
JOIN teaching_session_attendance tsa
  ON tsa.org_id = ts.org_id AND tsa.session_id = ts.id
WHERE ts.org_id = $1 AND tsa.student_id = $2
ORDER BY ts.starts_at ASC;

-- name: ListSessionsByParticipant :many
SELECT DISTINCT ts.id, ts.org_id, ts.class_group_id, ts.teacher_id, ts.starts_at, ts.ends_at, ts.status, ts.meeting_url, ts.idempotency_key, ts.created_at, ts.updated_at
FROM teaching_sessions ts
LEFT JOIN teaching_session_attendance tsa
  ON tsa.org_id = ts.org_id AND tsa.session_id = ts.id
WHERE ts.org_id = $1 AND (ts.teacher_id = $2 OR tsa.student_id = $2)
ORDER BY ts.starts_at ASC;

-- name: UpdateSessionStatus :execrows
UPDATE teaching_sessions
SET status = $3,
    updated_at = $4
WHERE org_id = $1 AND id = $2;

-- name: InsertSessionAttendance :exec
INSERT INTO teaching_session_attendance (org_id, session_id, student_id, slot, status, notes, marked_by, marked_at)
VALUES (
  sqlc.arg(org_id),
  sqlc.arg(session_id),
  sqlc.arg(student_id),
  tstzrange(sqlc.arg(starts_at)::timestamptz, sqlc.arg(ends_at)::timestamptz, '[)'),
  sqlc.arg(status),
  sqlc.arg(notes),
  sqlc.arg(marked_by),
  sqlc.arg(marked_at)
);

-- name: ListSessionAttendance :many
SELECT org_id, session_id, student_id, status, notes, marked_by, marked_at
FROM teaching_session_attendance
WHERE org_id = $1 AND session_id = $2
ORDER BY student_id ASC;

-- name: UpdateStudentAttendance :execrows
UPDATE teaching_session_attendance
SET status = $4,
    notes = $5,
    marked_by = $6,
    marked_at = $7
WHERE org_id = $1 AND session_id = $2 AND student_id = $3;

-- name: CancelAllSessionAttendance :exec
UPDATE teaching_session_attendance
SET status = 'cancelled'
WHERE org_id = $1 AND session_id = $2;

-- name: GetUserTimezone :one
SELECT timezone
FROM teaching_user_timezones
WHERE org_id = $1 AND user_id = $2;

-- name: UpdateUserTimezone :exec
INSERT INTO teaching_user_timezones (org_id, user_id, timezone, updated_at)
VALUES ($1, $2, $3, $4)
ON CONFLICT (org_id, user_id) DO UPDATE
SET timezone = EXCLUDED.timezone,
    updated_at = EXCLUDED.updated_at;
