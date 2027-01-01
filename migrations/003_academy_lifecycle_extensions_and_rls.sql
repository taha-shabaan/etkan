-- +goose Up
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS vector;

-- +goose StatementBegin
DO $$
DECLARE
  target_schema text := current_schema();
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'etkan_app') THEN
    CREATE ROLE etkan_app NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
  END IF;
  EXECUTE 'GRANT USAGE ON SCHEMA public TO etkan_app';
  EXECUTE format('GRANT USAGE ON SCHEMA %I TO etkan_app', target_schema);
  EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA %I TO etkan_app', target_schema);
  EXECUTE format('GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA %I TO etkan_app', target_schema);
  EXECUTE format('ALTER DEFAULT PRIVILEGES IN SCHEMA %I GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO etkan_app', target_schema);
  EXECUTE format('ALTER DEFAULT PRIVILEGES IN SCHEMA %I GRANT USAGE, SELECT ON SEQUENCES TO etkan_app', target_schema);
END
$$;
-- +goose StatementEnd

ALTER TABLE organizations
  DROP CONSTRAINT IF EXISTS organizations_status_check;

ALTER TABLE organizations
  ADD CONSTRAINT organizations_status_check
  CHECK (status IN ('active', 'grace_period', 'read_only_lock', 'suspended', 'deleted'));

ALTER TABLE organizations
  ADD COLUMN IF NOT EXISTS grace_ends_at timestamptz;

-- Defense-in-depth PostgreSQL Row-Level Security (ADR-0008, ADR-0009).
-- When TxManager.WithinTx sets transaction-local app.current_org_id, queries and mutations
-- are restricted to that Academy's org_id; system/background jobs with unset app.current_org_id pass through.
ALTER TABLE organization_memberships ENABLE ROW LEVEL SECURITY;
ALTER TABLE organization_memberships FORCE ROW LEVEL SECURITY;
CREATE POLICY organization_memberships_tenant_rls ON organization_memberships
  USING (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  )
  WITH CHECK (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

ALTER TABLE auth_sessions ENABLE ROW LEVEL SECURITY;
ALTER TABLE auth_sessions FORCE ROW LEVEL SECURITY;
CREATE POLICY auth_sessions_tenant_rls ON auth_sessions
  USING (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  )
  WITH CHECK (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

ALTER TABLE scheduling_bookings ENABLE ROW LEVEL SECURITY;
ALTER TABLE scheduling_bookings FORCE ROW LEVEL SECURITY;
CREATE POLICY scheduling_bookings_tenant_rls ON scheduling_bookings
  USING (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  )
  WITH CHECK (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

ALTER TABLE payment_subscriptions ENABLE ROW LEVEL SECURITY;
ALTER TABLE payment_subscriptions FORCE ROW LEVEL SECURITY;
CREATE POLICY payment_subscriptions_tenant_rls ON payment_subscriptions
  USING (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  )
  WITH CHECK (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

ALTER TABLE notification_deliveries ENABLE ROW LEVEL SECURITY;
ALTER TABLE notification_deliveries FORCE ROW LEVEL SECURITY;
CREATE POLICY notification_deliveries_tenant_rls ON notification_deliveries
  USING (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  )
  WITH CHECK (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

ALTER TABLE quran_assignments ENABLE ROW LEVEL SECURITY;
ALTER TABLE quran_assignments FORCE ROW LEVEL SECURITY;
CREATE POLICY quran_assignments_tenant_rls ON quran_assignments
  USING (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  )
  WITH CHECK (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

-- +goose Down
DROP POLICY IF EXISTS quran_assignments_tenant_rls ON quran_assignments;
ALTER TABLE quran_assignments NO FORCE ROW LEVEL SECURITY;
ALTER TABLE quran_assignments DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS notification_deliveries_tenant_rls ON notification_deliveries;
ALTER TABLE notification_deliveries NO FORCE ROW LEVEL SECURITY;
ALTER TABLE notification_deliveries DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS payment_subscriptions_tenant_rls ON payment_subscriptions;
ALTER TABLE payment_subscriptions NO FORCE ROW LEVEL SECURITY;
ALTER TABLE payment_subscriptions DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS scheduling_bookings_tenant_rls ON scheduling_bookings;
ALTER TABLE scheduling_bookings NO FORCE ROW LEVEL SECURITY;
ALTER TABLE scheduling_bookings DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS auth_sessions_tenant_rls ON auth_sessions;
ALTER TABLE auth_sessions NO FORCE ROW LEVEL SECURITY;
ALTER TABLE auth_sessions DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS organization_memberships_tenant_rls ON organization_memberships;
ALTER TABLE organization_memberships NO FORCE ROW LEVEL SECURITY;
ALTER TABLE organization_memberships DISABLE ROW LEVEL SECURITY;

ALTER TABLE organizations
  DROP COLUMN IF EXISTS grace_ends_at;

ALTER TABLE organizations
  DROP CONSTRAINT IF EXISTS organizations_status_check;

ALTER TABLE organizations
  ADD CONSTRAINT organizations_status_check
  CHECK (status IN ('active', 'suspended', 'deleted'));
