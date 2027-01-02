-- +goose Up
-- Ensure the non-superuser DB owner role (e.g. Supabase `postgres` or Neon owner)
-- is explicitly granted membership in `etkan_app` so `SET LOCAL ROLE etkan_app`
-- succeeds under PostgreSQL 16 (where createrole_self_grant defaults to empty).
-- +goose StatementBegin
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'etkan_app') THEN
    BEGIN
      EXECUTE format('GRANT etkan_app TO %I', current_user);
    EXCEPTION WHEN insufficient_privilege THEN
      NULL;
    END;
  END IF;
END
$$;
-- +goose StatementEnd

-- +goose Down
-- Role membership grant is safe to retain on rollback.
