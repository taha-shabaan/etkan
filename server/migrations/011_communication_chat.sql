-- +goose Up
CREATE TABLE communication_conversations (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  kind text NOT NULL CHECK (kind IN ('direct', 'class_group', 'announcement')),
  title text NOT NULL DEFAULT '',
  class_group_id uuid,
  direct_key text,
  created_by uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (org_id, id),
  FOREIGN KEY (org_id, created_by) REFERENCES organization_memberships(org_id, user_id) ON DELETE RESTRICT,
  FOREIGN KEY (org_id, class_group_id) REFERENCES academy_class_groups(org_id, id) ON DELETE CASCADE
);

CREATE UNIQUE INDEX communication_conversations_direct_key_idx
  ON communication_conversations(org_id, direct_key)
  WHERE direct_key IS NOT NULL;

CREATE UNIQUE INDEX communication_conversations_group_idx
  ON communication_conversations(org_id, class_group_id)
  WHERE class_group_id IS NOT NULL;

CREATE INDEX communication_conversations_org_updated_idx
  ON communication_conversations(org_id, updated_at DESC);

CREATE TABLE communication_participants (
  org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  conversation_id uuid NOT NULL,
  user_id uuid NOT NULL,
  role text NOT NULL DEFAULT 'member' CHECK (role IN ('member', 'observer')),
  joined_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (org_id, conversation_id, user_id),
  FOREIGN KEY (org_id, conversation_id) REFERENCES communication_conversations(org_id, id) ON DELETE CASCADE,
  FOREIGN KEY (org_id, user_id) REFERENCES organization_memberships(org_id, user_id) ON DELETE CASCADE
);

CREATE INDEX communication_participants_user_idx
  ON communication_participants(org_id, user_id);

CREATE TABLE communication_messages (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  conversation_id uuid NOT NULL,
  sender_id uuid NOT NULL,
  message_type text NOT NULL DEFAULT 'text' CHECK (message_type IN ('text', 'voice_note', 'image', 'file')),
  body text NOT NULL DEFAULT '',
  attachment_key text NOT NULL DEFAULT '',
  attachment_url text NOT NULL DEFAULT '',
  attachment_content_type text NOT NULL DEFAULT '',
  attachment_size_bytes bigint NOT NULL DEFAULT 0 CHECK (attachment_size_bytes >= 0),
  duration_seconds int NOT NULL DEFAULT 0 CHECK (duration_seconds >= 0),
  created_at timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (org_id, conversation_id) REFERENCES communication_conversations(org_id, id) ON DELETE CASCADE,
  FOREIGN KEY (org_id, sender_id) REFERENCES organization_memberships(org_id, user_id) ON DELETE RESTRICT
);

CREATE INDEX communication_messages_conv_created_idx
  ON communication_messages(org_id, conversation_id, created_at ASC);

-- +goose StatementBegin
DO $$
DECLARE
  target_schema text := current_schema();
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'etkan_app') THEN
    EXECUTE format(
      'GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE %I.communication_conversations, %I.communication_participants, %I.communication_messages TO etkan_app',
      target_schema, target_schema, target_schema
    );
  END IF;
END
$$;
-- +goose StatementEnd

ALTER TABLE communication_conversations ENABLE ROW LEVEL SECURITY;
ALTER TABLE communication_conversations FORCE ROW LEVEL SECURITY;
CREATE POLICY communication_conversations_tenant_rls ON communication_conversations
  USING (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  )
  WITH CHECK (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

ALTER TABLE communication_participants ENABLE ROW LEVEL SECURITY;
ALTER TABLE communication_participants FORCE ROW LEVEL SECURITY;
CREATE POLICY communication_participants_tenant_rls ON communication_participants
  USING (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  )
  WITH CHECK (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

ALTER TABLE communication_messages ENABLE ROW LEVEL SECURITY;
ALTER TABLE communication_messages FORCE ROW LEVEL SECURITY;
CREATE POLICY communication_messages_tenant_rls ON communication_messages
  USING (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  )
  WITH CHECK (
    NULLIF(current_setting('app.current_org_id', true), '') IS NULL
    OR org_id = NULLIF(current_setting('app.current_org_id', true), '')::uuid
  );

-- +goose Down
DROP POLICY IF EXISTS communication_messages_tenant_rls ON communication_messages;
ALTER TABLE communication_messages NO FORCE ROW LEVEL SECURITY;
ALTER TABLE communication_messages DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS communication_participants_tenant_rls ON communication_participants;
ALTER TABLE communication_participants NO FORCE ROW LEVEL SECURITY;
ALTER TABLE communication_participants DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS communication_conversations_tenant_rls ON communication_conversations;
ALTER TABLE communication_conversations NO FORCE ROW LEVEL SECURITY;
ALTER TABLE communication_conversations DISABLE ROW LEVEL SECURITY;

DROP TABLE IF EXISTS communication_messages;
DROP TABLE IF EXISTS communication_participants;
DROP TABLE IF EXISTS communication_conversations;
