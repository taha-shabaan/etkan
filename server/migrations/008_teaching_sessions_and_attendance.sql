-- +goose Up
DROP TABLE IF EXISTS scheduling_bookings;

CREATE TABLE teaching_user_timezones (
  org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  user_id uuid NOT NULL,
  timezone text NOT NULL DEFAULT 'Africa/Cairo',
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (org_id, user_id),
  FOREIGN KEY (org_id, user_id) REFERENCES organization_memberships(org_id, user_id) ON DELETE CASCADE
);

CREATE TABLE teaching_sessions (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  class_group_id uuid NOT NULL,
  teacher_id uuid NOT NULL,
  starts_at timestamptz NOT NULL,
  ends_at timestamptz NOT NULL,
  slot tstzrange GENERATED ALWAYS AS (tstzrange(starts_at, ends_at, '[)')) STORED,
  status text NOT NULL DEFAULT 'scheduled' CHECK (status IN ('scheduled', 'live', 'completed', 'cancelled')),
  meeting_url text NOT NULL DEFAULT '',
  idempotency_key text,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CHECK (ends_at > starts_at),
  UNIQUE (org_id, id),
  FOREIGN KEY (org_id, class_group_id) REFERENCES academy_class_groups(org_id, id) ON DELETE CASCADE,
  FOREIGN KEY (org_id, teacher_id) REFERENCES organization_memberships(org_id, user_id) ON DELETE RESTRICT
);

ALTER TABLE teaching_sessions
  ADD CONSTRAINT teaching_no_teacher_overlap
  EXCLUDE USING gist (org_id WITH =, teacher_id WITH =, slot WITH &&)
  WHERE (status IN ('scheduled', 'live'));

CREATE UNIQUE INDEX teaching_sessions_idem_idx
  ON teaching_sessions(org_id, idempotency_key)
  WHERE idempotency_key IS NOT NULL;

CREATE INDEX teaching_sessions_org_teacher_time_idx
  ON teaching_sessions(org_id, teacher_id, starts_at);

CREATE INDEX teaching_sessions_org_group_time_idx
  ON teaching_sessions(org_id, class_group_id, starts_at);

CREATE TABLE teaching_session_attendance (
  org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  session_id uuid NOT NULL,
  student_id uuid NOT NULL,
  slot tstzrange NOT NULL,
  status text NOT NULL DEFAULT 'scheduled' CHECK (status IN ('scheduled', 'present', 'absent', 'excused', 'cancelled')),
  notes text NOT NULL DEFAULT '',
  marked_by uuid,
  marked_at timestamptz,
  PRIMARY KEY (org_id, session_id, student_id),
  FOREIGN KEY (org_id, session_id) REFERENCES teaching_sessions(org_id, id) ON DELETE CASCADE,
  FOREIGN KEY (org_id, student_id) REFERENCES organization_memberships(org_id, user_id) ON DELETE RESTRICT
);

ALTER TABLE teaching_session_attendance
  ADD CONSTRAINT teaching_no_student_overlap
  EXCLUDE USING gist (org_id WITH =, student_id WITH =, slot WITH &&)
  WHERE (status IN ('scheduled', 'present'));

CREATE INDEX teaching_session_attendance_student_idx
  ON teaching_session_attendance(org_id, student_id, status);

-- +goose StatementBegin
DO $$
DECLARE
  target_schema text := current_schema();
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'etkan_app') THEN
    EXECUTE format(
      'GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE %I.teaching_user_timezones, %I.teaching_sessions, %I.teaching_session_attendance TO etkan_app',
      target_schema, target_schema, target_schema
    );
  END IF;
END
$$;
-- +goose StatementEnd

ALTER TABLE teaching_sessions ENABLE ROW LEVEL SECURITY;
ALTER TABLE teaching_sessions FORCE ROW LEVEL SECURITY;
CREATE POLICY teaching_sessions_tenant_rls ON teaching_sessions
  USING (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  )
  WITH CHECK (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

ALTER TABLE teaching_user_timezones ENABLE ROW LEVEL SECURITY;
ALTER TABLE teaching_user_timezones FORCE ROW LEVEL SECURITY;
CREATE POLICY teaching_user_timezones_tenant_rls ON teaching_user_timezones
  USING (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  )
  WITH CHECK (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

ALTER TABLE teaching_session_attendance ENABLE ROW LEVEL SECURITY;
ALTER TABLE teaching_session_attendance FORCE ROW LEVEL SECURITY;
CREATE POLICY teaching_session_attendance_tenant_rls ON teaching_session_attendance
  USING (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  )
  WITH CHECK (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

-- +goose Down
DROP POLICY IF EXISTS teaching_user_timezones_tenant_rls ON teaching_user_timezones;
ALTER TABLE teaching_user_timezones NO FORCE ROW LEVEL SECURITY;
ALTER TABLE teaching_user_timezones DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS teaching_session_attendance_tenant_rls ON teaching_session_attendance;
ALTER TABLE teaching_session_attendance NO FORCE ROW LEVEL SECURITY;
ALTER TABLE teaching_session_attendance DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS teaching_sessions_tenant_rls ON teaching_sessions;
ALTER TABLE teaching_sessions NO FORCE ROW LEVEL SECURITY;
ALTER TABLE teaching_sessions DISABLE ROW LEVEL SECURITY;

DROP TABLE IF EXISTS teaching_session_attendance;
DROP TABLE IF EXISTS teaching_sessions;
DROP TABLE IF EXISTS teaching_user_timezones;

CREATE TABLE IF NOT EXISTS scheduling_bookings (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  org_id uuid NOT NULL REFERENCES organizations(id),
  teacher_id uuid NOT NULL REFERENCES users(id),
  student_id uuid NOT NULL REFERENCES users(id),
  starts_at timestamptz NOT NULL,
  ends_at timestamptz NOT NULL,
  status text NOT NULL CHECK (status IN ('confirmed','cancelled','completed','no_show')),
  idempotency_key text,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CHECK (ends_at > starts_at)
);
