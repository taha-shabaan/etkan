-- +goose Up
ALTER TABLE teaching_sessions
  ADD COLUMN meeting_provider text NOT NULL DEFAULT 'manual'
  CHECK (meeting_provider IN ('manual', 'zoom', 'google_meet'));

ALTER TABLE teaching_sessions
  ADD COLUMN meeting_external_id text NOT NULL DEFAULT '';

CREATE TABLE teaching_meeting_connections (
  org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  teacher_id uuid NOT NULL,
  provider text NOT NULL CHECK (provider IN ('zoom', 'google_meet')),
  account_email text NOT NULL DEFAULT '',
  access_token_enc text NOT NULL,
  refresh_token_enc text NOT NULL DEFAULT '',
  expires_at timestamptz,
  connected_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (org_id, teacher_id, provider),
  FOREIGN KEY (org_id, teacher_id) REFERENCES organization_memberships(org_id, user_id) ON DELETE CASCADE
);

CREATE TABLE teaching_oauth_nonces (
  nonce text PRIMARY KEY,
  org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  teacher_id uuid NOT NULL,
  provider text NOT NULL CHECK (provider IN ('zoom', 'google_meet')),
  expires_at timestamptz NOT NULL,
  consumed_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (org_id, teacher_id) REFERENCES organization_memberships(org_id, user_id) ON DELETE CASCADE
);

-- +goose StatementBegin
DO $$
DECLARE
  target_schema text := current_schema();
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'etkan_app') THEN
    EXECUTE format(
      'GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE %I.teaching_meeting_connections, %I.teaching_oauth_nonces TO etkan_app',
      target_schema, target_schema
    );
  END IF;
END
$$;
-- +goose StatementEnd

ALTER TABLE teaching_meeting_connections ENABLE ROW LEVEL SECURITY;
ALTER TABLE teaching_meeting_connections FORCE ROW LEVEL SECURITY;
CREATE POLICY teaching_meeting_connections_tenant_rls ON teaching_meeting_connections
  USING (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  )
  WITH CHECK (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

ALTER TABLE teaching_oauth_nonces ENABLE ROW LEVEL SECURITY;
ALTER TABLE teaching_oauth_nonces FORCE ROW LEVEL SECURITY;
CREATE POLICY teaching_oauth_nonces_tenant_rls ON teaching_oauth_nonces
  USING (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  )
  WITH CHECK (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

-- +goose Down
DROP POLICY IF EXISTS teaching_oauth_nonces_tenant_rls ON teaching_oauth_nonces;
ALTER TABLE teaching_oauth_nonces NO FORCE ROW LEVEL SECURITY;
ALTER TABLE teaching_oauth_nonces DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS teaching_meeting_connections_tenant_rls ON teaching_meeting_connections;
ALTER TABLE teaching_meeting_connections NO FORCE ROW LEVEL SECURITY;
ALTER TABLE teaching_meeting_connections DISABLE ROW LEVEL SECURITY;

DROP TABLE IF EXISTS teaching_oauth_nonces;
DROP TABLE IF EXISTS teaching_meeting_connections;

ALTER TABLE teaching_sessions DROP COLUMN IF EXISTS meeting_external_id;
ALTER TABLE teaching_sessions DROP COLUMN IF EXISTS meeting_provider;
