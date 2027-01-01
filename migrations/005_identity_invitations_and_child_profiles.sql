-- +goose Up
ALTER TABLE users
  ALTER COLUMN email DROP NOT NULL,
  ALTER COLUMN password_hash DROP NOT NULL,
  ADD COLUMN IF NOT EXISTS is_child boolean NOT NULL DEFAULT false,
  ADD COLUMN IF NOT EXISTS child_org_id uuid REFERENCES organizations(id) ON DELETE CASCADE,
  ADD COLUMN IF NOT EXISTS username citext,
  ADD COLUMN IF NOT EXISTS pin_hash text,
  ADD COLUMN IF NOT EXISTS primary_guardian_id uuid REFERENCES users(id) ON DELETE RESTRICT;

ALTER TABLE users
  DROP CONSTRAINT IF EXISTS users_identity_mode_check;

ALTER TABLE users
  ADD CONSTRAINT users_identity_mode_check CHECK (
    (is_child = false AND email IS NOT NULL AND password_hash IS NOT NULL)
    OR
    (is_child = true AND email IS NULL AND child_org_id IS NOT NULL AND username IS NOT NULL AND pin_hash IS NOT NULL AND primary_guardian_id IS NOT NULL)
  );

CREATE UNIQUE INDEX IF NOT EXISTS users_child_org_username_uniq
  ON users(child_org_id, username)
  WHERE is_child = true;

CREATE TABLE identity_invitations (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  code_hash text NOT NULL UNIQUE,
  role_code text NOT NULL,
  invited_email citext,
  max_uses int NOT NULL DEFAULT 1 CHECK (max_uses > 0),
  used_count int NOT NULL DEFAULT 0 CHECK (used_count >= 0),
  expires_at timestamptz NOT NULL,
  revoked_at timestamptz,
  created_by uuid NOT NULL REFERENCES users(id),
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX identity_invitations_org_idx ON identity_invitations(org_id);

CREATE TABLE identity_guardian_children (
  org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  guardian_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  child_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  relationship text NOT NULL DEFAULT 'parent',
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (org_id, guardian_user_id, child_user_id),
  CHECK (guardian_user_id <> child_user_id)
);

CREATE INDEX identity_guardian_children_child_idx ON identity_guardian_children(org_id, child_user_id);

-- +goose StatementBegin
DO $$
DECLARE
  target_schema text := current_schema();
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'etkan_app') THEN
    EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE %I.identity_invitations, %I.identity_guardian_children TO etkan_app',
      target_schema, target_schema);
  END IF;
END
$$;
-- +goose StatementEnd

ALTER TABLE identity_invitations ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity_invitations FORCE ROW LEVEL SECURITY;
CREATE POLICY identity_invitations_tenant_rls ON identity_invitations
  USING (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  )
  WITH CHECK (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

ALTER TABLE identity_guardian_children ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity_guardian_children FORCE ROW LEVEL SECURITY;
CREATE POLICY identity_guardian_children_tenant_rls ON identity_guardian_children
  USING (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  )
  WITH CHECK (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

-- +goose Down
DROP POLICY IF EXISTS identity_guardian_children_tenant_rls ON identity_guardian_children;
ALTER TABLE identity_guardian_children NO FORCE ROW LEVEL SECURITY;
ALTER TABLE identity_guardian_children DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS identity_invitations_tenant_rls ON identity_invitations;
ALTER TABLE identity_invitations NO FORCE ROW LEVEL SECURITY;
ALTER TABLE identity_invitations DISABLE ROW LEVEL SECURITY;

DROP TABLE IF EXISTS identity_guardian_children;
DROP TABLE IF EXISTS identity_invitations;

DROP INDEX IF EXISTS users_child_org_username_uniq;
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_identity_mode_check;
ALTER TABLE users
  DROP COLUMN IF EXISTS primary_guardian_id,
  DROP COLUMN IF EXISTS pin_hash,
  DROP COLUMN IF EXISTS username,
  DROP COLUMN IF EXISTS child_org_id,
  DROP COLUMN IF EXISTS is_child;
