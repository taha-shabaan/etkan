-- name: CreateConversation :exec
INSERT INTO communication_conversations (
  id, org_id, kind, title, class_group_id, direct_key, created_by, created_at, updated_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: GetConversationByID :one
SELECT id, org_id, kind, title, class_group_id, direct_key, created_by, created_at, updated_at
FROM communication_conversations
WHERE org_id = $1 AND id = $2;

-- name: GetConversationByDirectKey :one
SELECT id, org_id, kind, title, class_group_id, direct_key, created_by, created_at, updated_at
FROM communication_conversations
WHERE org_id = $1 AND direct_key = $2;

-- name: GetConversationByClassGroupID :one
SELECT id, org_id, kind, title, class_group_id, direct_key, created_by, created_at, updated_at
FROM communication_conversations
WHERE org_id = $1 AND class_group_id = $2;

-- name: ListConversationsForUsers :many
SELECT DISTINCT c.id, c.org_id, c.kind, c.title, c.class_group_id, c.direct_key, c.created_by, c.created_at, c.updated_at
FROM communication_conversations c
LEFT JOIN communication_participants p
  ON p.org_id = c.org_id AND p.conversation_id = c.id
WHERE c.org_id = $1
  AND (
    c.kind = 'announcement'
    OR p.user_id = ANY(sqlc.arg(user_ids)::uuid[])
  )
ORDER BY c.updated_at DESC;

-- name: ListAllConversationsByAcademy :many
SELECT id, org_id, kind, title, class_group_id, direct_key, created_by, created_at, updated_at
FROM communication_conversations
WHERE org_id = $1
ORDER BY updated_at DESC;

-- name: UpsertParticipant :exec
INSERT INTO communication_participants (org_id, conversation_id, user_id, role, joined_at)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (org_id, conversation_id, user_id) DO UPDATE
SET role = CASE
  WHEN communication_participants.role = 'member' THEN 'member'
  ELSE EXCLUDED.role
END;

-- name: ListParticipants :many
SELECT org_id, conversation_id, user_id, role, joined_at
FROM communication_participants
WHERE org_id = $1 AND conversation_id = $2
ORDER BY joined_at ASC;

-- name: CreateMessage :exec
INSERT INTO communication_messages (
  id, org_id, conversation_id, sender_id, message_type, body,
  attachment_key, attachment_url, attachment_content_type, attachment_size_bytes, duration_seconds, created_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12);

-- name: ListMessages :many
SELECT id, org_id, conversation_id, sender_id, message_type, body,
       attachment_key, attachment_url, attachment_content_type, attachment_size_bytes, duration_seconds, created_at
FROM (
  SELECT id, org_id, conversation_id, sender_id, message_type, body,
         attachment_key, attachment_url, attachment_content_type, attachment_size_bytes, duration_seconds, created_at
  FROM communication_messages
  WHERE org_id = $1 AND conversation_id = $2
  ORDER BY created_at DESC, id DESC
  LIMIT $3
) recent
ORDER BY created_at ASC, id ASC;

-- name: TouchConversation :exec
UPDATE communication_conversations
SET updated_at = $3
WHERE org_id = $1 AND id = $2;
