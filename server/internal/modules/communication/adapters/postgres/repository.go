package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/etkan/server/internal/modules/communication/adapters/postgres/sqlcgen"
	"github.com/etkan/server/internal/modules/communication/domain"
	"github.com/etkan/server/internal/platform/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type Repository struct {
	q *sqlcgen.Queries
}

var _ domain.Repository = (*Repository)(nil)

func NewRepository(pool *database.Pool) *Repository {
	return &Repository{q: sqlcgen.New(pool)}
}

func (r *Repository) CreateConversation(ctx context.Context, conv *domain.Conversation) error {
	return r.q.CreateConversation(ctx, sqlcgen.CreateConversationParams{
		ID:           conv.ID,
		OrgID:        conv.AcademyID,
		Kind:         string(conv.Kind),
		Title:        conv.Title,
		ClassGroupID: conv.ClassGroupID,
		DirectKey:    conv.DirectKey,
		CreatedBy:    conv.CreatedBy,
		CreatedAt:    conv.CreatedAt.UTC(),
		UpdatedAt:    conv.UpdatedAt.UTC(),
	})
}

func (r *Repository) GetConversationByID(ctx context.Context, academyID, conversationID uuid.UUID) (*domain.Conversation, error) {
	row, err := r.q.GetConversationByID(ctx, sqlcgen.GetConversationByIDParams{
		OrgID: academyID,
		ID:    conversationID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrConversationNotFound
		}
		return nil, err
	}
	return toDomainConversation(row), nil
}

func (r *Repository) GetConversationByDirectKey(ctx context.Context, academyID uuid.UUID, directKey string) (*domain.Conversation, error) {
	row, err := r.q.GetConversationByDirectKey(ctx, sqlcgen.GetConversationByDirectKeyParams{
		OrgID:     academyID,
		DirectKey: &directKey,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrConversationNotFound
		}
		return nil, err
	}
	return toDomainConversation(row), nil
}

func (r *Repository) GetConversationByClassGroupID(ctx context.Context, academyID, classGroupID uuid.UUID) (*domain.Conversation, error) {
	row, err := r.q.GetConversationByClassGroupID(ctx, sqlcgen.GetConversationByClassGroupIDParams{
		OrgID:        academyID,
		ClassGroupID: &classGroupID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrConversationNotFound
		}
		return nil, err
	}
	return toDomainConversation(row), nil
}

func (r *Repository) ListConversationsForUsers(ctx context.Context, academyID uuid.UUID, userIDs []uuid.UUID) ([]*domain.Conversation, error) {
	rows, err := r.q.ListConversationsForUsers(ctx, sqlcgen.ListConversationsForUsersParams{
		OrgID:   academyID,
		UserIds: userIDs,
	})
	if err != nil {
		return nil, err
	}
	out := make([]*domain.Conversation, 0, len(rows))
	for _, row := range rows {
		out = append(out, toDomainConversation(row))
	}
	return out, nil
}

func (r *Repository) ListAllConversationsByAcademy(ctx context.Context, academyID uuid.UUID) ([]*domain.Conversation, error) {
	rows, err := r.q.ListAllConversationsByAcademy(ctx, academyID)
	if err != nil {
		return nil, err
	}
	out := make([]*domain.Conversation, 0, len(rows))
	for _, row := range rows {
		out = append(out, toDomainConversation(row))
	}
	return out, nil
}

func (r *Repository) UpsertParticipant(ctx context.Context, p domain.Participant) error {
	return r.q.UpsertParticipant(ctx, sqlcgen.UpsertParticipantParams{
		OrgID:          p.AcademyID,
		ConversationID: p.ConversationID,
		UserID:         p.UserID,
		Role:           string(p.Role),
		JoinedAt:       p.JoinedAt.UTC(),
	})
}

func (r *Repository) ListParticipants(ctx context.Context, academyID, conversationID uuid.UUID) ([]domain.Participant, error) {
	rows, err := r.q.ListParticipants(ctx, sqlcgen.ListParticipantsParams{
		OrgID:          academyID,
		ConversationID: conversationID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]domain.Participant, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.Participant{
			AcademyID:      row.OrgID,
			ConversationID: row.ConversationID,
			UserID:         row.UserID,
			Role:           domain.ParticipantRole(row.Role),
			JoinedAt:       row.JoinedAt.UTC(),
		})
	}
	return out, nil
}

func (r *Repository) CreateMessage(ctx context.Context, msg *domain.Message) error {
	return r.q.CreateMessage(ctx, sqlcgen.CreateMessageParams{
		ID:                    msg.ID,
		OrgID:                 msg.AcademyID,
		ConversationID:        msg.ConversationID,
		SenderID:              msg.SenderID,
		MessageType:           string(msg.MessageType),
		Body:                  msg.Body,
		AttachmentKey:         msg.AttachmentKey,
		AttachmentUrl:         msg.AttachmentURL,
		AttachmentContentType: msg.AttachmentContentType,
		AttachmentSizeBytes:   msg.AttachmentSizeBytes,
		DurationSeconds:       int32(msg.DurationSeconds),
		CreatedAt:             msg.CreatedAt.UTC(),
	})
}

func (r *Repository) ListMessages(ctx context.Context, academyID, conversationID uuid.UUID, limit int32) ([]*domain.Message, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := r.q.ListMessages(ctx, sqlcgen.ListMessagesParams{
		OrgID:          academyID,
		ConversationID: conversationID,
		Limit:          limit,
	})
	if err != nil {
		return nil, err
	}
	out := make([]*domain.Message, 0, len(rows))
	for _, row := range rows {
		out = append(out, &domain.Message{
			ID:                    row.ID,
			AcademyID:             row.OrgID,
			ConversationID:        row.ConversationID,
			SenderID:              row.SenderID,
			MessageType:           domain.MessageType(row.MessageType),
			Body:                  row.Body,
			AttachmentKey:         row.AttachmentKey,
			AttachmentURL:         row.AttachmentUrl,
			AttachmentContentType: row.AttachmentContentType,
			AttachmentSizeBytes:   row.AttachmentSizeBytes,
			DurationSeconds:       int(row.DurationSeconds),
			CreatedAt:             row.CreatedAt.UTC(),
		})
	}
	return out, nil
}

func (r *Repository) TouchConversation(ctx context.Context, academyID, conversationID uuid.UUID, updatedAt time.Time) error {
	return r.q.TouchConversation(ctx, sqlcgen.TouchConversationParams{
		OrgID:     academyID,
		ID:        conversationID,
		UpdatedAt: updatedAt.UTC(),
	})
}

func toDomainConversation(row sqlcgen.CommunicationConversation) *domain.Conversation {
	return &domain.Conversation{
		ID:           row.ID,
		AcademyID:    row.OrgID,
		Kind:         domain.ConversationKind(row.Kind),
		Title:        row.Title,
		ClassGroupID: row.ClassGroupID,
		DirectKey:    row.DirectKey,
		CreatedBy:    row.CreatedBy,
		CreatedAt:    row.CreatedAt.UTC(),
		UpdatedAt:    row.UpdatedAt.UTC(),
	}
}
