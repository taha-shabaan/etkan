-- +goose Up
ALTER TABLE academy_roles
  ADD CONSTRAINT academy_roles_org_id_id_uniq UNIQUE (org_id, id);

ALTER TABLE academy_member_roles
  DROP CONSTRAINT IF EXISTS academy_member_roles_role_id_fkey,
  ADD CONSTRAINT academy_member_roles_org_role_fkey
    FOREIGN KEY (org_id, role_id) REFERENCES academy_roles(org_id, id) ON DELETE CASCADE;

-- +goose Down
ALTER TABLE academy_member_roles
  DROP CONSTRAINT IF EXISTS academy_member_roles_org_role_fkey,
  ADD CONSTRAINT academy_member_roles_role_id_fkey
    FOREIGN KEY (role_id) REFERENCES academy_roles(id) ON DELETE CASCADE;

ALTER TABLE academy_roles
  DROP CONSTRAINT IF EXISTS academy_roles_org_id_id_uniq;
