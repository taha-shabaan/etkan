-- +goose Up
ALTER TABLE teaching_session_attendance
  ADD CONSTRAINT teaching_session_attendance_marked_by_fk
  FOREIGN KEY (org_id, marked_by)
  REFERENCES organization_memberships(org_id, user_id)
  ON DELETE RESTRICT;

-- +goose Down
ALTER TABLE teaching_session_attendance
  DROP CONSTRAINT IF EXISTS teaching_session_attendance_marked_by_fk;
