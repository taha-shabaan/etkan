package domain

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

type ConversationKind string
type ParticipantRole string
type MessageType string

const (
	ConversationDirect       ConversationKind = "direct"
	ConversationClassGroup   ConversationKind = "class_group"
	ConversationAnnouncement ConversationKind = "announcement"

	ParticipantMember   ParticipantRole = "member"
	ParticipantObserver ParticipantRole = "observer"

	MessageTypeText      MessageType = "text"
	MessageTypeVoiceNote MessageType = "voice_note"
	MessageTypeImage     MessageType = "image"
	MessageTypeFile      MessageType = "file"

	MaxMessageBodyLength = 4000
	MaxAttachmentBytes   = 10 * 1024 * 1024 // 10 MiB
)

var (
	ErrStudentToStudentDMForbidden = errors.New("forbidden: direct student-to-student messages are disabled for child safety")
	ErrSelfDirectMessage           = errors.New("cannot start a direct conversation with yourself")
	ErrConversationNotFound        = errors.New("conversation not found")
	ErrForbiddenConversation       = errors.New("forbidden: you do not have access to this conversation")
	ErrObserverReadOnly            = errors.New("forbidden: observers have read-only access to this conversation")
	ErrAnnouncementReadOnly        = errors.New("forbidden: announcements are one-way and read-only for students and guardians")
	ErrEmptyMessage                = errors.New("message content or attachment is required")
	ErrMessageTooLong              = errors.New("message body exceeds 4000 characters")
	ErrUnsupportedAttachmentType   = errors.New("unsupported attachment content type")
	ErrAttachmentTooLarge          = errors.New("attachment exceeds maximum size of 10 MiB")
	ErrInvalidConversationKind     = errors.New("invalid conversation kind")
	ErrInvalidTitle                = errors.New("announcement title is required")
	ErrRecipientNotInAcademy       = errors.New("recipient is not an active member of this academy")
)

type Conversation struct {
	ID           uuid.UUID
	AcademyID    uuid.UUID
	Kind         ConversationKind
	Title        string
	ClassGroupID *uuid.UUID
	DirectKey    *string
	CreatedBy    uuid.UUID
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type Participant struct {
	AcademyID      uuid.UUID
	ConversationID uuid.UUID
	UserID         uuid.UUID
	Role           ParticipantRole
	JoinedAt       time.Time
}

type Message struct {
	ID                    uuid.UUID
	AcademyID             uuid.UUID
	ConversationID        uuid.UUID
	SenderID              uuid.UUID
	MessageType           MessageType
	Body                  string
	AttachmentKey         string
	AttachmentURL         string
	AttachmentContentType string
	AttachmentSizeBytes   int64
	DurationSeconds       int
	CreatedAt             time.Time
}

// isStudentOnly reports whether a member holds only the student role (no teacher/guardian/staff/owner role).
func isStudentOnly(roles []string) bool {
	if len(roles) == 0 {
		return false
	}
	hasStudent := false
	for _, r := range roles {
		norm := strings.ToLower(strings.TrimSpace(r))
		if norm == "student" {
			hasStudent = true
			continue
		}
		if norm != "" {
			return false
		}
	}
	return hasStudent
}

// ValidateDirectMessagePair enforces child safety: two student-only members cannot DM each other.
func ValidateDirectMessagePair(senderRoles, targetRoles []string) error {
	if isStudentOnly(senderRoles) && isStudentOnly(targetRoles) {
		return ErrStudentToStudentDMForbidden
	}
	return nil
}

// DirectKey computes a canonical symmetric key for a 1-on-1 conversation between two distinct users.
func DirectKey(a, b uuid.UUID) (string, error) {
	if a == uuid.Nil || b == uuid.Nil || a == b {
		return "", ErrSelfDirectMessage
	}
	sa, sb := a.String(), b.String()
	if sa < sb {
		return sa + ":" + sb, nil
	}
	return sb + ":" + sa, nil
}

func ValidateTextBody(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ErrEmptyMessage
	}
	if len([]rune(trimmed)) > MaxMessageBodyLength {
		return "", ErrMessageTooLong
	}
	return trimmed, nil
}

func ValidateAttachment(msgType MessageType, contentType string, sizeBytes int64, durationSeconds int) error {
	if sizeBytes <= 0 {
		return ErrEmptyMessage
	}
	if sizeBytes > MaxAttachmentBytes {
		return ErrAttachmentTooLarge
	}
	if durationSeconds < 0 {
		return ErrUnsupportedAttachmentType
	}
	ct := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	switch msgType {
	case MessageTypeVoiceNote:
		switch ct {
		case "audio/webm", "audio/ogg", "audio/mpeg", "audio/mp4", "audio/wav", "audio/x-wav", "audio/aac", "audio/mp3":
			return nil
		default:
			return ErrUnsupportedAttachmentType
		}
	case MessageTypeImage:
		switch ct {
		case "image/jpeg", "image/png", "image/webp", "image/gif":
			return nil
		default:
			return ErrUnsupportedAttachmentType
		}
	case MessageTypeFile:
		switch ct {
		case "application/pdf", "text/plain", "application/msword",
			"application/vnd.openxmlformats-officedocument.wordprocessingml.document":
			return nil
		default:
			return ErrUnsupportedAttachmentType
		}
	default:
		return ErrUnsupportedAttachmentType
	}
}

type Repository interface {
	CreateConversation(ctx context.Context, conv *Conversation) error
	GetConversationByID(ctx context.Context, academyID, conversationID uuid.UUID) (*Conversation, error)
	GetConversationByDirectKey(ctx context.Context, academyID uuid.UUID, directKey string) (*Conversation, error)
	GetConversationByClassGroupID(ctx context.Context, academyID, classGroupID uuid.UUID) (*Conversation, error)
	ListConversationsForUsers(ctx context.Context, academyID uuid.UUID, userIDs []uuid.UUID) ([]*Conversation, error)
	ListAllConversationsByAcademy(ctx context.Context, academyID uuid.UUID) ([]*Conversation, error)
	UpsertParticipant(ctx context.Context, p Participant) error
	ListParticipants(ctx context.Context, academyID, conversationID uuid.UUID) ([]Participant, error)
	CreateMessage(ctx context.Context, msg *Message) error
	ListMessages(ctx context.Context, academyID, conversationID uuid.UUID, limit int32) ([]*Message, error)
	TouchConversation(ctx context.Context, academyID, conversationID uuid.UUID, updatedAt time.Time) error
}
