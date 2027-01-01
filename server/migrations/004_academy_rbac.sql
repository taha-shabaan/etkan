-- +goose Up
ALTER TABLE organization_memberships
  DROP COLUMN IF EXISTS role;

CREATE TABLE academy_roles (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  code text NOT NULL,
  name text NOT NULL,
  description text NOT NULL DEFAULT '',
  is_built_in boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (org_id, code)
);

CREATE INDEX academy_roles_org_idx ON academy_roles(org_id);

CREATE TABLE academy_role_permissions (
  role_id uuid NOT NULL REFERENCES academy_roles(id) ON DELETE CASCADE,
  org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  permission_code text NOT NULL,
  PRIMARY KEY (role_id, permission_code)
);

CREATE INDEX academy_role_permissions_org_idx ON academy_role_permissions(org_id);

CREATE TABLE academy_member_roles (
  org_id uuid NOT NULL,
  user_id uuid NOT NULL,
  role_id uuid NOT NULL REFERENCES academy_roles(id) ON DELETE CASCADE,
  assigned_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (org_id, user_id, role_id),
  FOREIGN KEY (org_id, user_id) REFERENCES organization_memberships(org_id, user_id) ON DELETE CASCADE
);

CREATE INDEX academy_member_roles_user_idx ON academy_member_roles(org_id, user_id);

-- +goose StatementBegin
DO $$
DECLARE
  target_schema text := current_schema();
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'etkan_app') THEN
    EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE %I.academy_roles, %I.academy_role_permissions, %I.academy_member_roles TO etkan_app',
      target_schema, target_schema, target_schema);
  END IF;
END
$$;
-- +goose StatementEnd

ALTER TABLE academy_roles ENABLE ROW LEVEL SECURITY;
ALTER TABLE academy_roles FORCE ROW LEVEL SECURITY;
CREATE POLICY academy_roles_tenant_rls ON academy_roles
  USING (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  )
  WITH CHECK (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

ALTER TABLE academy_role_permissions ENABLE ROW LEVEL SECURITY;
ALTER TABLE academy_role_permissions FORCE ROW LEVEL SECURITY;
CREATE POLICY academy_role_permissions_tenant_rls ON academy_role_permissions
  USING (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  )
  WITH CHECK (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

ALTER TABLE academy_member_roles ENABLE ROW LEVEL SECURITY;
ALTER TABLE academy_member_roles FORCE ROW LEVEL SECURITY;
CREATE POLICY academy_member_roles_tenant_rls ON academy_member_roles
  USING (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  )
  WITH CHECK (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

-- +goose Down
DROP POLICY IF EXISTS academy_member_roles_tenant_rls ON academy_member_roles;
ALTER TABLE academy_member_roles NO FORCE ROW LEVEL SECURITY;
ALTER TABLE academy_member_roles DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS academy_role_permissions_tenant_rls ON academy_role_permissions;
ALTER TABLE academy_role_permissions NO FORCE ROW LEVEL SECURITY;
ALTER TABLE academy_role_permissions DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS academy_roles_tenant_rls ON academy_roles;
ALTER TABLE academy_roles NO FORCE ROW LEVEL SECURITY;
ALTER TABLE academy_roles DISABLE ROW LEVEL SECURITY;

DROP TABLE IF EXISTS academy_member_roles;
DROP TABLE IF EXISTS academy_role_permissions;
DROP TABLE IF EXISTS academy_roles;

ALTER TABLE organization_memberships
  ADD COLUMN IF NOT EXISTS role text NOT NULL DEFAULT 'member';
