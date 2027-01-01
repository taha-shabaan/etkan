-- +goose Up
CREATE TABLE gamification_challenges (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  subject_code text NOT NULL,
  template text NOT NULL CHECK (template IN ('sequence', 'match', 'quiz')),
  title text NOT NULL,
  content_payload jsonb NOT NULL,
  xp_reward int NOT NULL DEFAULT 50 CHECK (xp_reward > 0 AND xp_reward <= 500),
  is_practice boolean NOT NULL DEFAULT false,
  assigned_student_id uuid,
  class_group_id uuid,
  created_by uuid NOT NULL,
  status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'archived')),
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (org_id, id),
  FOREIGN KEY (org_id, assigned_student_id) REFERENCES organization_memberships(org_id, user_id) ON DELETE CASCADE,
  FOREIGN KEY (org_id, class_group_id) REFERENCES academy_class_groups(org_id, id) ON DELETE SET NULL (class_group_id),
  FOREIGN KEY (org_id, created_by) REFERENCES organization_memberships(org_id, user_id) ON DELETE RESTRICT
);

CREATE INDEX gamification_challenges_org_idx
  ON gamification_challenges(org_id, status, created_at DESC);

CREATE TABLE gamification_profiles (
  org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  student_id uuid NOT NULL,
  total_xp int NOT NULL DEFAULT 0 CHECK (total_xp >= 0),
  level int NOT NULL DEFAULT 1 CHECK (level >= 1),
  current_streak int NOT NULL DEFAULT 0 CHECK (current_streak >= 0),
  longest_streak int NOT NULL DEFAULT 0 CHECK (longest_streak >= 0),
  last_activity_date date,
  leaderboard_opt_in boolean NOT NULL DEFAULT true,
  display_mode text NOT NULL DEFAULT 'pseudonym' CHECK (display_mode IN ('real_name', 'pseudonym')),
  pseudonym text NOT NULL DEFAULT '',
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (org_id, student_id),
  FOREIGN KEY (org_id, student_id) REFERENCES organization_memberships(org_id, user_id) ON DELETE CASCADE
);

CREATE INDEX gamification_profiles_leaderboard_idx
  ON gamification_profiles(org_id, leaderboard_opt_in, total_xp DESC);

CREATE TABLE gamification_completions (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  challenge_id uuid,
  student_id uuid NOT NULL,
  source_type text NOT NULL CHECK (source_type IN ('challenge', 'session_attendance')),
  source_key text NOT NULL,
  score_percent int NOT NULL DEFAULT 100 CHECK (score_percent >= 0 AND score_percent <= 100),
  xp_awarded int NOT NULL DEFAULT 0 CHECK (xp_awarded >= 0),
  completed_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (org_id, student_id, source_key),
  FOREIGN KEY (org_id, challenge_id) REFERENCES gamification_challenges(org_id, id) ON DELETE SET NULL (challenge_id),
  FOREIGN KEY (org_id, student_id) REFERENCES organization_memberships(org_id, user_id) ON DELETE CASCADE
);

CREATE TABLE gamification_badges (
  org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  student_id uuid NOT NULL,
  badge_code text NOT NULL,
  earned_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (org_id, student_id, badge_code),
  FOREIGN KEY (org_id, student_id) REFERENCES organization_memberships(org_id, user_id) ON DELETE CASCADE
);

-- +goose StatementBegin
DO $$
DECLARE
  target_schema text := current_schema();
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'etkan_app') THEN
    EXECUTE format(
      'GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE %I.gamification_challenges, %I.gamification_profiles, %I.gamification_completions, %I.gamification_badges TO etkan_app',
      target_schema, target_schema, target_schema, target_schema
    );
  END IF;
END
$$;
-- +goose StatementEnd

ALTER TABLE gamification_challenges ENABLE ROW LEVEL SECURITY;
ALTER TABLE gamification_challenges FORCE ROW LEVEL SECURITY;
CREATE POLICY gamification_challenges_tenant_rls ON gamification_challenges
  USING (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  )
  WITH CHECK (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

ALTER TABLE gamification_profiles ENABLE ROW LEVEL SECURITY;
ALTER TABLE gamification_profiles FORCE ROW LEVEL SECURITY;
CREATE POLICY gamification_profiles_tenant_rls ON gamification_profiles
  USING (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  )
  WITH CHECK (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

ALTER TABLE gamification_completions ENABLE ROW LEVEL SECURITY;
ALTER TABLE gamification_completions FORCE ROW LEVEL SECURITY;
CREATE POLICY gamification_completions_tenant_rls ON gamification_completions
  USING (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  )
  WITH CHECK (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

ALTER TABLE gamification_badges ENABLE ROW LEVEL SECURITY;
ALTER TABLE gamification_badges FORCE ROW LEVEL SECURITY;
CREATE POLICY gamification_badges_tenant_rls ON gamification_badges
  USING (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  )
  WITH CHECK (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

-- +goose Down
DROP POLICY IF EXISTS gamification_badges_tenant_rls ON gamification_badges;
ALTER TABLE gamification_badges NO FORCE ROW LEVEL SECURITY;
ALTER TABLE gamification_badges DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS gamification_completions_tenant_rls ON gamification_completions;
ALTER TABLE gamification_completions NO FORCE ROW LEVEL SECURITY;
ALTER TABLE gamification_completions DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS gamification_profiles_tenant_rls ON gamification_profiles;
ALTER TABLE gamification_profiles NO FORCE ROW LEVEL SECURITY;
ALTER TABLE gamification_profiles DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS gamification_challenges_tenant_rls ON gamification_challenges;
ALTER TABLE gamification_challenges NO FORCE ROW LEVEL SECURITY;
ALTER TABLE gamification_challenges DISABLE ROW LEVEL SECURITY;

DROP TABLE IF EXISTS gamification_badges;
DROP TABLE IF EXISTS gamification_completions;
DROP TABLE IF EXISTS gamification_profiles;
DROP TABLE IF EXISTS gamification_challenges;
