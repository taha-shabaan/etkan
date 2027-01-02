-- +goose Up
-- ADR-0002: Replace legacy quran_assignments with a subject-agnostic Core LMS
-- plus pluggable Subject Extension tables (starting with Quran and Arabic).

DROP TABLE IF EXISTS quran_assignments;

CREATE TABLE curriculum_subjects (
  code text PRIMARY KEY,
  name_ar text NOT NULL,
  name_en text NOT NULL,
  is_active boolean NOT NULL DEFAULT true,
  sort_order int NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL DEFAULT now()
);

INSERT INTO curriculum_subjects (code, name_ar, name_en, is_active, sort_order)
VALUES
  ('quran', 'القرآن الكريم والتجويد', 'Quran & Tajweed', true, 1),
  ('arabic', 'اللغة العربية', 'Arabic Language', true, 2)
ON CONFLICT (code) DO NOTHING;

CREATE TABLE curriculum_tracks (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  subject_code text NOT NULL REFERENCES curriculum_subjects(code),
  title text NOT NULL,
  description text NOT NULL DEFAULT '',
  track_kind text NOT NULL DEFAULT 'standard',
  status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'archived')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (org_id, id)
);

CREATE INDEX curriculum_tracks_org_subject_idx
  ON curriculum_tracks(org_id, subject_code, status);

CREATE TABLE curriculum_assignments (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  subject_code text NOT NULL REFERENCES curriculum_subjects(code),
  track_id uuid,
  class_group_id uuid,
  student_id uuid NOT NULL,
  teacher_id uuid NOT NULL,
  title text NOT NULL,
  instructions text NOT NULL DEFAULT '',
  due_at timestamptz,
  status text NOT NULL DEFAULT 'assigned' CHECK (status IN ('assigned', 'submitted', 'completed', 'cancelled')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (org_id, id),
  FOREIGN KEY (org_id, track_id) REFERENCES curriculum_tracks(org_id, id) ON DELETE SET NULL,
  FOREIGN KEY (org_id, class_group_id) REFERENCES academy_class_groups(org_id, id) ON DELETE SET NULL,
  FOREIGN KEY (org_id, student_id) REFERENCES organization_memberships(org_id, user_id) ON DELETE RESTRICT,
  FOREIGN KEY (org_id, teacher_id) REFERENCES organization_memberships(org_id, user_id) ON DELETE RESTRICT
);

CREATE INDEX curriculum_assignments_student_idx
  ON curriculum_assignments(org_id, student_id, created_at DESC);

CREATE TABLE curriculum_progress_logs (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  subject_code text NOT NULL REFERENCES curriculum_subjects(code),
  track_id uuid,
  class_group_id uuid,
  session_id uuid,
  assignment_id uuid,
  student_id uuid NOT NULL,
  teacher_id uuid NOT NULL,
  evaluation_rating int CHECK (evaluation_rating IS NULL OR (evaluation_rating >= 1 AND evaluation_rating <= 5)),
  notes text NOT NULL DEFAULT '',
  voice_note_ref text NOT NULL DEFAULT '',
  extension_data jsonb NOT NULL DEFAULT '{}'::jsonb,
  logged_at timestamptz NOT NULL DEFAULT now(),
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (org_id, id),
  FOREIGN KEY (org_id, track_id) REFERENCES curriculum_tracks(org_id, id) ON DELETE SET NULL,
  FOREIGN KEY (org_id, class_group_id) REFERENCES academy_class_groups(org_id, id) ON DELETE SET NULL,
  FOREIGN KEY (org_id, session_id) REFERENCES teaching_sessions(org_id, id) ON DELETE SET NULL,
  FOREIGN KEY (org_id, assignment_id) REFERENCES curriculum_assignments(org_id, id) ON DELETE SET NULL,
  FOREIGN KEY (org_id, student_id) REFERENCES organization_memberships(org_id, user_id) ON DELETE RESTRICT,
  FOREIGN KEY (org_id, teacher_id) REFERENCES organization_memberships(org_id, user_id) ON DELETE RESTRICT
);

CREATE INDEX curriculum_progress_logs_student_idx
  ON curriculum_progress_logs(org_id, student_id, logged_at DESC, id DESC);

CREATE INDEX curriculum_progress_logs_teacher_idx
  ON curriculum_progress_logs(org_id, teacher_id, logged_at DESC, id DESC);

-- Pluggable Subject Extension: Quran & Tajweed (3-part Recitation Log + reading tracks)
CREATE TABLE curriculum_quran_recitation_logs (
  org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  progress_log_id uuid NOT NULL,
  track_mode text NOT NULL DEFAULT 'memorization' CHECK (track_mode IN ('memorization', 'noorani_qaida', 'noor_al_bayan')),
  new_mem_surah int CHECK (new_mem_surah IS NULL OR (new_mem_surah >= 1 AND new_mem_surah <= 114)),
  new_mem_from_ayah int CHECK (new_mem_from_ayah IS NULL OR new_mem_from_ayah >= 1),
  new_mem_to_ayah int CHECK (new_mem_to_ayah IS NULL OR new_mem_to_ayah >= 1),
  recent_rev_surah int CHECK (recent_rev_surah IS NULL OR (recent_rev_surah >= 1 AND recent_rev_surah <= 114)),
  recent_rev_from_ayah int CHECK (recent_rev_from_ayah IS NULL OR recent_rev_from_ayah >= 1),
  recent_rev_to_ayah int CHECK (recent_rev_to_ayah IS NULL OR recent_rev_to_ayah >= 1),
  old_rev_surah int CHECK (old_rev_surah IS NULL OR (old_rev_surah >= 1 AND old_rev_surah <= 114)),
  old_rev_from_ayah int CHECK (old_rev_from_ayah IS NULL OR old_rev_from_ayah >= 1),
  old_rev_to_ayah int CHECK (old_rev_to_ayah IS NULL OR old_rev_to_ayah >= 1),
  reading_lesson text NOT NULL DEFAULT '',
  tajweed_notes text NOT NULL DEFAULT '',
  PRIMARY KEY (org_id, progress_log_id),
  FOREIGN KEY (org_id, progress_log_id) REFERENCES curriculum_progress_logs(org_id, id) ON DELETE CASCADE,
  CHECK (
    (new_mem_surah IS NULL AND new_mem_from_ayah IS NULL AND new_mem_to_ayah IS NULL)
    OR (new_mem_surah IS NOT NULL AND new_mem_from_ayah IS NOT NULL AND new_mem_to_ayah IS NOT NULL AND new_mem_to_ayah >= new_mem_from_ayah)
  ),
  CHECK (
    (recent_rev_surah IS NULL AND recent_rev_from_ayah IS NULL AND recent_rev_to_ayah IS NULL)
    OR (recent_rev_surah IS NOT NULL AND recent_rev_from_ayah IS NOT NULL AND recent_rev_to_ayah IS NOT NULL AND recent_rev_to_ayah >= recent_rev_from_ayah)
  ),
  CHECK (
    (old_rev_surah IS NULL AND old_rev_from_ayah IS NULL AND old_rev_to_ayah IS NULL)
    OR (old_rev_surah IS NOT NULL AND old_rev_from_ayah IS NOT NULL AND old_rev_to_ayah IS NOT NULL AND old_rev_to_ayah >= old_rev_from_ayah)
  )
);

-- Pluggable Subject Extension: Arabic Language (Levels -> Units -> Lessons, 4-skill scores, vocab/rule decks)
CREATE TABLE curriculum_arabic_progress_logs (
  org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  progress_log_id uuid NOT NULL,
  level_name text NOT NULL,
  unit_name text NOT NULL,
  lesson_name text NOT NULL,
  reading_score int CHECK (reading_score IS NULL OR (reading_score >= 0 AND reading_score <= 100)),
  listening_score int CHECK (listening_score IS NULL OR (listening_score >= 0 AND listening_score <= 100)),
  speaking_score int CHECK (speaking_score IS NULL OR (speaking_score >= 0 AND speaking_score <= 100)),
  writing_score int CHECK (writing_score IS NULL OR (writing_score >= 0 AND writing_score <= 100)),
  vocab_items jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(vocab_items) = 'array'),
  grammar_rule text NOT NULL DEFAULT '',
  PRIMARY KEY (org_id, progress_log_id),
  FOREIGN KEY (org_id, progress_log_id) REFERENCES curriculum_progress_logs(org_id, id) ON DELETE CASCADE
);

-- +goose StatementBegin
DO $$
DECLARE
  target_schema text := current_schema();
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'etkan_app') THEN
    EXECUTE format(
      'GRANT SELECT ON TABLE %I.curriculum_subjects TO etkan_app',
      target_schema
    );
    EXECUTE format(
      'GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE %I.curriculum_tracks, %I.curriculum_assignments, %I.curriculum_progress_logs, %I.curriculum_quran_recitation_logs, %I.curriculum_arabic_progress_logs TO etkan_app',
      target_schema, target_schema, target_schema, target_schema, target_schema
    );
  END IF;
END
$$;
-- +goose StatementEnd

-- Enforce RLS on every Academy-scoped curriculum table.
ALTER TABLE curriculum_tracks ENABLE ROW LEVEL SECURITY;
ALTER TABLE curriculum_tracks FORCE ROW LEVEL SECURITY;
CREATE POLICY curriculum_tracks_tenant_rls ON curriculum_tracks
  USING (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  )
  WITH CHECK (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

ALTER TABLE curriculum_assignments ENABLE ROW LEVEL SECURITY;
ALTER TABLE curriculum_assignments FORCE ROW LEVEL SECURITY;
CREATE POLICY curriculum_assignments_tenant_rls ON curriculum_assignments
  USING (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  )
  WITH CHECK (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

ALTER TABLE curriculum_progress_logs ENABLE ROW LEVEL SECURITY;
ALTER TABLE curriculum_progress_logs FORCE ROW LEVEL SECURITY;
CREATE POLICY curriculum_progress_logs_tenant_rls ON curriculum_progress_logs
  USING (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  )
  WITH CHECK (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

ALTER TABLE curriculum_quran_recitation_logs ENABLE ROW LEVEL SECURITY;
ALTER TABLE curriculum_quran_recitation_logs FORCE ROW LEVEL SECURITY;
CREATE POLICY curriculum_quran_recitation_logs_tenant_rls ON curriculum_quran_recitation_logs
  USING (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  )
  WITH CHECK (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

ALTER TABLE curriculum_arabic_progress_logs ENABLE ROW LEVEL SECURITY;
ALTER TABLE curriculum_arabic_progress_logs FORCE ROW LEVEL SECURITY;
CREATE POLICY curriculum_arabic_progress_logs_tenant_rls ON curriculum_arabic_progress_logs
  USING (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  )
  WITH CHECK (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

-- +goose Down
DROP POLICY IF EXISTS curriculum_arabic_progress_logs_tenant_rls ON curriculum_arabic_progress_logs;
ALTER TABLE curriculum_arabic_progress_logs NO FORCE ROW LEVEL SECURITY;
ALTER TABLE curriculum_arabic_progress_logs DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS curriculum_quran_recitation_logs_tenant_rls ON curriculum_quran_recitation_logs;
ALTER TABLE curriculum_quran_recitation_logs NO FORCE ROW LEVEL SECURITY;
ALTER TABLE curriculum_quran_recitation_logs DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS curriculum_progress_logs_tenant_rls ON curriculum_progress_logs;
ALTER TABLE curriculum_progress_logs NO FORCE ROW LEVEL SECURITY;
ALTER TABLE curriculum_progress_logs DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS curriculum_assignments_tenant_rls ON curriculum_assignments;
ALTER TABLE curriculum_assignments NO FORCE ROW LEVEL SECURITY;
ALTER TABLE curriculum_assignments DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS curriculum_tracks_tenant_rls ON curriculum_tracks;
ALTER TABLE curriculum_tracks NO FORCE ROW LEVEL SECURITY;
ALTER TABLE curriculum_tracks DISABLE ROW LEVEL SECURITY;

DROP TABLE IF EXISTS curriculum_arabic_progress_logs;
DROP TABLE IF EXISTS curriculum_quran_recitation_logs;
DROP TABLE IF EXISTS curriculum_progress_logs;
DROP TABLE IF EXISTS curriculum_assignments;
DROP TABLE IF EXISTS curriculum_tracks;
DROP TABLE IF EXISTS curriculum_subjects;

CREATE TABLE quran_assignments (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  org_id uuid NOT NULL REFERENCES organizations(id),
  student_id uuid NOT NULL REFERENCES users(id),
  teacher_id uuid NOT NULL REFERENCES users(id),
  from_surah int NOT NULL,
  from_ayah int NOT NULL,
  to_surah int NOT NULL,
  to_ayah int NOT NULL,
  due_at timestamptz,
  status text NOT NULL DEFAULT 'assigned'
);
