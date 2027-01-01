-- +goose Up
CREATE TABLE academy_class_groups (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  name text NOT NULL,
  subject_code text NOT NULL DEFAULT 'quran',
  teacher_id uuid NOT NULL,
  max_students int NOT NULL DEFAULT 1 CHECK (max_students >= 1 AND max_students <= 50),
  status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'archived')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (org_id, id),
  FOREIGN KEY (org_id, teacher_id) REFERENCES organization_memberships(org_id, user_id) ON DELETE RESTRICT
);

CREATE INDEX academy_class_groups_org_teacher_idx
  ON academy_class_groups(org_id, teacher_id, status);

CREATE TABLE academy_class_group_students (
  org_id uuid NOT NULL,
  class_group_id uuid NOT NULL,
  student_id uuid NOT NULL,
  status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'withdrawn')),
  enrolled_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (org_id, class_group_id, student_id),
  FOREIGN KEY (org_id, class_group_id) REFERENCES academy_class_groups(org_id, id) ON DELETE CASCADE,
  FOREIGN KEY (org_id, student_id) REFERENCES organization_memberships(org_id, user_id) ON DELETE RESTRICT
);

CREATE INDEX academy_class_group_students_student_idx
  ON academy_class_group_students(org_id, student_id, status);

CREATE TABLE academy_class_group_reassignments (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  class_group_id uuid NOT NULL,
  previous_teacher_id uuid NOT NULL,
  new_teacher_id uuid NOT NULL,
  reassigned_by uuid NOT NULL,
  reason text NOT NULL DEFAULT '',
  reassigned_at timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (org_id, class_group_id) REFERENCES academy_class_groups(org_id, id) ON DELETE CASCADE,
  FOREIGN KEY (org_id, previous_teacher_id) REFERENCES organization_memberships(org_id, user_id) ON DELETE RESTRICT,
  FOREIGN KEY (org_id, new_teacher_id) REFERENCES organization_memberships(org_id, user_id) ON DELETE RESTRICT,
  FOREIGN KEY (org_id, reassigned_by) REFERENCES organization_memberships(org_id, user_id) ON DELETE RESTRICT
);

CREATE INDEX academy_class_group_reassignments_group_idx
  ON academy_class_group_reassignments(org_id, class_group_id, reassigned_at DESC);

-- +goose StatementBegin
DO $$
DECLARE
  target_schema text := current_schema();
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'etkan_app') THEN
    EXECUTE format(
      'GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE %I.academy_class_groups, %I.academy_class_group_students, %I.academy_class_group_reassignments TO etkan_app',
      target_schema, target_schema, target_schema
    );
  END IF;
END
$$;
-- +goose StatementEnd

ALTER TABLE academy_class_groups ENABLE ROW LEVEL SECURITY;
ALTER TABLE academy_class_groups FORCE ROW LEVEL SECURITY;
CREATE POLICY academy_class_groups_tenant_rls ON academy_class_groups
  USING (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  )
  WITH CHECK (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

ALTER TABLE academy_class_group_students ENABLE ROW LEVEL SECURITY;
ALTER TABLE academy_class_group_students FORCE ROW LEVEL SECURITY;
CREATE POLICY academy_class_group_students_tenant_rls ON academy_class_group_students
  USING (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  )
  WITH CHECK (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

ALTER TABLE academy_class_group_reassignments ENABLE ROW LEVEL SECURITY;
ALTER TABLE academy_class_group_reassignments FORCE ROW LEVEL SECURITY;
CREATE POLICY academy_class_group_reassignments_tenant_rls ON academy_class_group_reassignments
  USING (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  )
  WITH CHECK (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

-- +goose Down
DROP POLICY IF EXISTS academy_class_group_reassignments_tenant_rls ON academy_class_group_reassignments;
ALTER TABLE academy_class_group_reassignments NO FORCE ROW LEVEL SECURITY;
ALTER TABLE academy_class_group_reassignments DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS academy_class_group_students_tenant_rls ON academy_class_group_students;
ALTER TABLE academy_class_group_students NO FORCE ROW LEVEL SECURITY;
ALTER TABLE academy_class_group_students DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS academy_class_groups_tenant_rls ON academy_class_groups;
ALTER TABLE academy_class_groups NO FORCE ROW LEVEL SECURITY;
ALTER TABLE academy_class_groups DISABLE ROW LEVEL SECURITY;

DROP TABLE IF EXISTS academy_class_group_reassignments;
DROP TABLE IF EXISTS academy_class_group_students;
DROP TABLE IF EXISTS academy_class_groups;
