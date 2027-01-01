-- name: ListSubjects :many
SELECT code, name_ar, name_en, is_active, sort_order, created_at
FROM curriculum_subjects
WHERE is_active = true
ORDER BY sort_order ASC, code ASC;

-- name: CreateTrack :exec
INSERT INTO curriculum_tracks (
  id, org_id, subject_code, title, description, track_kind, status, created_at, updated_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: ListTracks :many
SELECT id, org_id, subject_code, title, description, track_kind, status, created_at, updated_at
FROM curriculum_tracks
WHERE org_id = $1
  AND (sqlc.arg(subject_code)::text = '' OR subject_code = sqlc.arg(subject_code)::text)
ORDER BY created_at DESC, id DESC;

-- name: CreateAssignment :exec
INSERT INTO curriculum_assignments (
  id, org_id, subject_code, track_id, class_group_id, student_id, teacher_id,
  title, instructions, due_at, status, created_at, updated_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13);

-- name: ListAssignments :many
SELECT id, org_id, subject_code, track_id, class_group_id, student_id, teacher_id,
       title, instructions, due_at, status, created_at, updated_at
FROM curriculum_assignments
WHERE org_id = $1
  AND (sqlc.arg(subject_code)::text = '' OR subject_code = sqlc.arg(subject_code)::text)
  AND (sqlc.narg(teacher_id)::uuid IS NULL OR teacher_id = sqlc.narg(teacher_id)::uuid)
  AND (cardinality(sqlc.arg(student_ids)::uuid[]) = 0 OR student_id = ANY(sqlc.arg(student_ids)::uuid[]))
ORDER BY created_at DESC, id DESC
LIMIT $2;

-- name: CreateProgressLog :exec
INSERT INTO curriculum_progress_logs (
  id, org_id, subject_code, track_id, class_group_id, session_id, assignment_id,
  student_id, teacher_id, evaluation_rating, notes, voice_note_ref, extension_data, logged_at, created_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15);

-- name: SaveQuranExtension :exec
INSERT INTO curriculum_quran_recitation_logs (
  org_id, progress_log_id, track_mode,
  new_mem_surah, new_mem_from_ayah, new_mem_to_ayah,
  recent_rev_surah, recent_rev_from_ayah, recent_rev_to_ayah,
  old_rev_surah, old_rev_from_ayah, old_rev_to_ayah,
  reading_lesson, tajweed_notes
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
ON CONFLICT (org_id, progress_log_id) DO UPDATE SET
  track_mode = EXCLUDED.track_mode,
  new_mem_surah = EXCLUDED.new_mem_surah,
  new_mem_from_ayah = EXCLUDED.new_mem_from_ayah,
  new_mem_to_ayah = EXCLUDED.new_mem_to_ayah,
  recent_rev_surah = EXCLUDED.recent_rev_surah,
  recent_rev_from_ayah = EXCLUDED.recent_rev_from_ayah,
  recent_rev_to_ayah = EXCLUDED.recent_rev_to_ayah,
  old_rev_surah = EXCLUDED.old_rev_surah,
  old_rev_from_ayah = EXCLUDED.old_rev_from_ayah,
  old_rev_to_ayah = EXCLUDED.old_rev_to_ayah,
  reading_lesson = EXCLUDED.reading_lesson,
  tajweed_notes = EXCLUDED.tajweed_notes;

-- name: SaveArabicExtension :exec
INSERT INTO curriculum_arabic_progress_logs (
  org_id, progress_log_id, level_name, unit_name, lesson_name,
  reading_score, listening_score, speaking_score, writing_score,
  vocab_items, grammar_rule
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
ON CONFLICT (org_id, progress_log_id) DO UPDATE SET
  level_name = EXCLUDED.level_name,
  unit_name = EXCLUDED.unit_name,
  lesson_name = EXCLUDED.lesson_name,
  reading_score = EXCLUDED.reading_score,
  listening_score = EXCLUDED.listening_score,
  speaking_score = EXCLUDED.speaking_score,
  writing_score = EXCLUDED.writing_score,
  vocab_items = EXCLUDED.vocab_items,
  grammar_rule = EXCLUDED.grammar_rule;

-- name: ListProgressLogs :many
SELECT
  l.id, l.org_id, l.subject_code, l.track_id, l.class_group_id, l.session_id, l.assignment_id,
  l.student_id, l.teacher_id, l.evaluation_rating, l.notes, l.voice_note_ref, l.extension_data, l.logged_at, l.created_at,
  q.track_mode AS q_track_mode,
  q.new_mem_surah AS q_new_mem_surah,
  q.new_mem_from_ayah AS q_new_mem_from_ayah,
  q.new_mem_to_ayah AS q_new_mem_to_ayah,
  q.recent_rev_surah AS q_recent_rev_surah,
  q.recent_rev_from_ayah AS q_recent_rev_from_ayah,
  q.recent_rev_to_ayah AS q_recent_rev_to_ayah,
  q.old_rev_surah AS q_old_rev_surah,
  q.old_rev_from_ayah AS q_old_rev_from_ayah,
  q.old_rev_to_ayah AS q_old_rev_to_ayah,
  q.reading_lesson AS q_reading_lesson,
  q.tajweed_notes AS q_tajweed_notes,
  a.level_name AS a_level_name,
  a.unit_name AS a_unit_name,
  a.lesson_name AS a_lesson_name,
  a.reading_score AS a_reading_score,
  a.listening_score AS a_listening_score,
  a.speaking_score AS a_speaking_score,
  a.writing_score AS a_writing_score,
  a.vocab_items AS a_vocab_items,
  a.grammar_rule AS a_grammar_rule
FROM curriculum_progress_logs l
LEFT JOIN curriculum_quran_recitation_logs q
  ON q.org_id = l.org_id AND q.progress_log_id = l.id
LEFT JOIN curriculum_arabic_progress_logs a
  ON a.org_id = l.org_id AND a.progress_log_id = l.id
WHERE l.org_id = $1
  AND (sqlc.arg(subject_code)::text = '' OR l.subject_code = sqlc.arg(subject_code)::text)
  AND (sqlc.narg(teacher_id)::uuid IS NULL OR l.teacher_id = sqlc.narg(teacher_id)::uuid)
  AND (cardinality(sqlc.arg(student_ids)::uuid[]) = 0 OR l.student_id = ANY(sqlc.arg(student_ids)::uuid[]))
ORDER BY l.logged_at DESC, l.id DESC
LIMIT $2;
