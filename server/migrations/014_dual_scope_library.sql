-- +goose Up
-- Dual-Scope Library:
-- 1) Platform Library (org_id IS NULL, scope = 'platform'): curated by Etkan, readable across all Academies.
-- 2) Academy Library (org_id IS NOT NULL, scope = 'academy'): tenant-isolated with FORCE RLS and storage quota tracking.

CREATE TABLE library_items (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  org_id uuid REFERENCES organizations(id) ON DELETE CASCADE,
  scope text NOT NULL CHECK (scope IN ('platform', 'academy')),
  subject_code text NOT NULL,
  content_type text NOT NULL CHECK (content_type IN ('book_pdf', 'article')),
  audience text NOT NULL DEFAULT 'all_members' CHECK (audience IN ('all_members', 'teachers_only')),
  title text NOT NULL,
  description text NOT NULL DEFAULT '',
  article_body text NOT NULL DEFAULT '',
  file_key text NOT NULL DEFAULT '',
  file_url text NOT NULL DEFAULT '',
  file_content_type text NOT NULL DEFAULT '',
  file_size_bytes bigint NOT NULL DEFAULT 0 CHECK (file_size_bytes >= 0),
  created_by uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CHECK (
    (scope = 'platform' AND org_id IS NULL)
    OR (scope = 'academy' AND org_id IS NOT NULL)
  ),
  FOREIGN KEY (org_id, created_by) REFERENCES organization_memberships(org_id, user_id) ON DELETE SET NULL (created_by)
);

CREATE INDEX library_items_scope_subject_idx
  ON library_items(scope, org_id, subject_code, content_type, audience, created_at DESC);

-- Seed curated Platform Library entries readable across all Academies.
INSERT INTO library_items (
  id, org_id, scope, subject_code, content_type, audience, title, description, article_body
)
VALUES
  (
    '01950000-0000-7000-8000-000000001001',
    NULL,
    'platform',
    'quran',
    'article',
    'all_members',
    'أحكام النون الساكنة والتنوين — دليل ميسر',
    'ملخص عملي لأحكام الإظهار والإدغام والإقلاب والإخفاء مع أمثلة قرآنية',
    'تنقسم أحكام النون الساكنة والتنوين إلى أربعة أحكام رئيسية: الإظهار الحلقي، الإدغام (بغنة وبغير غنة)، الإقلاب، والإخفاء الحقيقي.'
  ),
  (
    '01950000-0000-7000-8000-000000001002',
    NULL,
    'platform',
    'arabic',
    'article',
    'all_members',
    'مقدمة في الجملة الاسمية والفعلية',
    'شرح مبسط للفرق بين المبتدأ والخبر والفعل والفاعل لطلبة اللغة العربية',
    'تتكون الجملة الاسمية من مبتدأ وخبر، بينما تبدأ الجملة الفعلية بفعل وفاعل.'
  ),
  (
    '01950000-0000-7000-8000-000000001003',
    NULL,
    'platform',
    'quran',
    'article',
    'teachers_only',
    'دليل المعلم في إدارة حلقات التحفيظ للأطفال',
    'منهجية تربوية خاصة بالمعلمين لتحفيز الأطفال أثناء التسميع',
    'احرص على تقسيم الحصة بين الحفظ الجديد والمراجعة القريبة والبعيدة مع تشجيع متوازن.'
  )
ON CONFLICT (id) DO NOTHING;

-- +goose StatementBegin
DO $$
DECLARE
  target_schema text := current_schema();
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'etkan_app') THEN
    EXECUTE format(
      'GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE %I.library_items TO etkan_app',
      target_schema
    );
  END IF;
END
$$;
-- +goose StatementEnd

-- RLS: Platform Library rows (scope = 'platform', org_id IS NULL) are readable by all Academies;
-- Academy Library rows are strictly isolated to app.current_org_id.
ALTER TABLE library_items ENABLE ROW LEVEL SECURITY;
ALTER TABLE library_items FORCE ROW LEVEL SECURITY;
CREATE POLICY library_items_tenant_select_rls ON library_items
  FOR SELECT
  USING (
    scope = 'platform'
    OR NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

CREATE POLICY library_items_tenant_write_rls ON library_items
  FOR ALL
  USING (
    scope = 'academy'
    AND (
      NULLIF(current_setting('app.current_org_id', true), '') IS NULL
      OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
    )
  )
  WITH CHECK (
    scope = 'academy'
    AND (
      NULLIF(current_setting('app.current_org_id', true), '') IS NULL
      OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
    )
  );

-- +goose Down
DROP POLICY IF EXISTS library_items_tenant_write_rls ON library_items;
DROP POLICY IF EXISTS library_items_tenant_select_rls ON library_items;
ALTER TABLE library_items NO FORCE ROW LEVEL SECURITY;
ALTER TABLE library_items DISABLE ROW LEVEL SECURITY;
DROP TABLE IF EXISTS library_items;
