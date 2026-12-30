-- +goose Up
ALTER TABLE organizations
  ADD COLUMN IF NOT EXISTS default_locale text NOT NULL DEFAULT 'ar'
  CHECK (default_locale IN ('ar', 'en'));

-- +goose Down
ALTER TABLE organizations
  DROP COLUMN IF EXISTS default_locale;
