-- +goose Up
ALTER TABLE organizations
  ADD COLUMN IF NOT EXISTS allow_self_registration BOOLEAN NOT NULL DEFAULT TRUE;

-- +goose Down
ALTER TABLE organizations
  DROP COLUMN IF EXISTS allow_self_registration;
