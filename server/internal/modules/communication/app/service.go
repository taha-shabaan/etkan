package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"

	academycontracts "github.com/etkan/server/internal/modules/academy/contracts"
	"github.com/etkan/server/internal/modules/communication/domain"
	identitycontracts "github.com/etkan/server/internal/modules/identity/contracts"
	"github.com/etkan/server/internal/shared/contracts/clock"
	"github.com/etkan/server/internal/shared/contracts/iamreader"
	"github.com/etkan/server/internal/shared/contracts/storage"
	"github.com/etkan/server/internal/shared/contracts/unitofwork"
	"github.com/google/uuid"
)

const (
	permChatOwn         = "chat.own"
	permChatModerateAll = "chat.moderate_all"
	permGroupsManage    = "groups.manage"
	permSessionsConduct = "sessions.conduct"
)

type CallerScope struct {
	UserID      uuid.UUID
	Roles       []string
	Permissions []string
}

func (c CallerScope) Has(perm string) bool {
	return slices.Contains(c.Permissions, perm)
}

func (c CallerScope) CanChat() bool {
	return c.Has(permChatOwn) || c.Has(permChatModerateAll)
}

func (c CallerScope) CanPostAnnouncement() bool {
	return c.Has(permChatModerateAll) || c.Has(permGroupsManage) || c.Has(permSessionsConduct)
}

type BroadcastMessage struct {
	Type             string
	AcademyID        uuid.UUID
	ConversationID   uuid.UUID
	BroadcastAcademy bool
	RecipientUserIDs []uuid.UUID
	Payload          json.RawMessage
}

type Broadcaster interface {
	Broadcast(ctx context.Context, msg BroadcastMessage) error
}

type ParticipantView struct {
	UserID string `json:"user_id"`
	Role   string `json:"role"`
}

type ConversationView struct {
	ID           string            `json:"id"`
	AcademyID    string            `json:"academy_id"`
	Kind         string            `json:"kind"`
	Title        string            `json:"title,omitempty"`
	ClassGroupID string            `json:"class_group_id,omitempty"`
	CreatedBy    string            `json:"created_by"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
	Participants []ParticipantView `json:"participants,omitempty"`
	ReadOnly     bool              `json:"read_only"`
}

type MessageView struct {
	ID                    string    `json:"id"`
	ConversationID        string    `json:"conversation_id"`
	SenderID              string    `json:"sender_id"`
	MessageType           string    `json:"message_type"`
	Body                  string    `json:"body,omitempty"`
	AttachmentKey         string    `json:"attachment_key,omitempty"`
	AttachmentURL         string    `json:"attachment_url,omitempty"`
	AttachmentContentType string    `json:"attachment_content_type,omitempty"`
	AttachmentSizeBytes   int64     `json:"attachment_size_bytes,omitempty"`
	DurationSeconds       int       `json:"duration_seconds,omitempty"`
	CreatedAt             time.Time `json:"created_at"`
}

type AttachmentUploadInput struct {
	MessageType     domain.MessageType
	Filename        string
	ContentType     string
	SizeBytes       int64
	DurationSeconds int
	Body            string
	Reader          io.Reader
}

type Service struct {
	repo           domain.Repository
	txManager      unitofwork.TxManager
	academyFacade  academycontracts.Facade
	identityFacade identitycontracts.Facade
	iamReader      iamreader.Reader
	storage        storage.Client
	broadcaster    Broadcaster
	clock          clock.Clock
}

func NewService(
	repo domain.Repository,
	txManager unitofwork.TxManager,
	academyFacade academycontracts.Facade,
	identityFacade identitycontracts.Facade,
	iamReader iamreader.Reader,
	storageClient storage.Client,
	broadcaster Broadcaster,
	clk clock.Clock,
) *Service {
	return &Service{
		repo:           repo,
		txManager:      txManager,
		academyFacade:  academyFacade,
		identityFacade: identityFacade,
		iamReader:      iamReader,
		storage:        storageClient,
		broadcaster:    broadcaster,
		clock:          clk,
	}
}

func (s *Service) withinTx(ctx context.Context, fn func(context.Context) error) error {
	if s.txManager != nil {
		return s.txManager.WithinTx(ctx, fn)
	}
	return fn(ctx)
}

func (s *Service) CreateDirectConversation(ctx context.Context, academyID, recipientID uuid.UUID, caller CallerScope) (ConversationView, error) {
	if !caller.CanChat() {
		return ConversationView{}, domain.ErrForbiddenConversation
	}
	directKey, err := domain.DirectKey(caller.UserID, recipientID)
	if err != nil {
		return ConversationView{}, err
	}

	targetAuth, err := s.iamReader.LoadUserAuth(ctx, academyID, recipientID)
	if err != nil || len(targetAuth.Roles) == 0 {
		return ConversationView{}, domain.ErrRecipientNotInAcademy
	}

	// Child-safety policy: block direct Student-to-Student DMs (403).
	if err := domain.ValidateDirectMessagePair(caller.Roles, targetAuth.Roles); err != nil {
		return ConversationView{}, err
	}

	now := s.clock.Now().UTC()
	var (
		conv         *domain.Conversation
		participants []domain.Participant
	)
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		existing, lookupErr := s.repo.GetConversationByDirectKey(txCtx, academyID, directKey)
		if lookupErr != nil && !errors.Is(lookupErr, domain.ErrConversationNotFound) {
			return lookupErr
		}
		if existing != nil {
			conv = existing
		} else {
			key := directKey
			conv = &domain.Conversation{
				ID:        uuid.Must(uuid.NewV7()),
				AcademyID: academyID,
				Kind:      domain.ConversationDirect,
				DirectKey: &key,
				CreatedBy: caller.UserID,
				CreatedAt: now,
				UpdatedAt: now,
			}
			if err := s.repo.CreateConversation(txCtx, conv); err != nil {
				return err
			}
		}
		for _, uid := range []uuid.UUID{caller.UserID, recipientID} {
			if err := s.repo.UpsertParticipant(txCtx, domain.Participant{
				AcademyID:      academyID,
				ConversationID: conv.ID,
				UserID:         uid,
				Role:           domain.ParticipantMember,
				JoinedAt:       now,
			}); err != nil {
				return err
			}
		}
		var listErr error
		participants, listErr = s.repo.ListParticipants(txCtx, academyID, conv.ID)
		return listErr
	}); err != nil {
		return ConversationView{}, err
	}

	return toConversationView(conv, participants, false), nil
}

func (s *Service) EnsureClassGroupConversation(ctx context.Context, academyID, classGroupID uuid.UUID, caller CallerScope) (ConversationView, error) {
	if !caller.CanChat() {
		return ConversationView{}, domain.ErrForbiddenConversation
	}
	snap, err := s.academyFacade.GetClassGroupSnapshot(ctx, academyID.String(), classGroupID.String())
	if err != nil {
		if errors.Is(err, academycontracts.ErrClassGroupNotFound) {
			return ConversationView{}, domain.ErrConversationNotFound
		}
		return ConversationView{}, err
	}
	teacherID, err := uuid.Parse(snap.TeacherID)
	if err != nil {
		return ConversationView{}, domain.ErrConversationNotFound
	}
	memberIDs := []uuid.UUID{teacherID}
	for _, raw := range snap.StudentIDs {
		if sid, parseErr := uuid.Parse(raw); parseErr == nil && !slices.Contains(memberIDs, sid) {
			memberIDs = append(memberIDs, sid)
		}
	}

	observerIDs, err := s.resolveObserverGuardians(ctx, academyID, memberIDs)
	if err != nil {
		return ConversationView{}, err
	}
	isMember := slices.Contains(memberIDs, caller.UserID)
	isObserver := slices.Contains(observerIDs, caller.UserID)
	if !isMember && !isObserver && !caller.Has(permChatModerateAll) && !caller.Has(permGroupsManage) {
		return ConversationView{}, domain.ErrForbiddenConversation
	}

	now := s.clock.Now().UTC()
	var (
		conv         *domain.Conversation
		participants []domain.Participant
	)
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		existing, lookupErr := s.repo.GetConversationByClassGroupID(txCtx, academyID, classGroupID)
		if lookupErr != nil && !errors.Is(lookupErr, domain.ErrConversationNotFound) {
			return lookupErr
		}
		if existing != nil {
			conv = existing
		} else {
			gid := classGroupID
			conv = &domain.Conversation{
				ID:           uuid.Must(uuid.NewV7()),
				AcademyID:    academyID,
				Kind:         domain.ConversationClassGroup,
				Title:        snap.Name,
				ClassGroupID: &gid,
				CreatedBy:    caller.UserID,
				CreatedAt:    now,
				UpdatedAt:    now,
			}
			if err := s.repo.CreateConversation(txCtx, conv); err != nil {
				return err
			}
		}
		for _, uid := range memberIDs {
			if err := s.repo.UpsertParticipant(txCtx, domain.Participant{
				AcademyID:      academyID,
				ConversationID: conv.ID,
				UserID:         uid,
				Role:           domain.ParticipantMember,
				JoinedAt:       now,
			}); err != nil {
				return err
			}
		}
		var listErr error
		participants, listErr = s.repo.ListParticipants(txCtx, academyID, conv.ID)
		return listErr
	}); err != nil {
		return ConversationView{}, err
	}

	return toConversationView(conv, participants, !isMember), nil
}

func (s *Service) CreateAnnouncementConversation(ctx context.Context, academyID uuid.UUID, title string, caller CallerScope) (ConversationView, error) {
	if !caller.CanPostAnnouncement() {
		return ConversationView{}, domain.ErrAnnouncementReadOnly
	}
	cleanTitle := strings.TrimSpace(title)
	if cleanTitle == "" {
		return ConversationView{}, domain.ErrInvalidTitle
	}
	now := s.clock.Now().UTC()
	conv := &domain.Conversation{
		ID:        uuid.Must(uuid.NewV7()),
		AcademyID: academyID,
		Kind:      domain.ConversationAnnouncement,
		Title:     cleanTitle,
		CreatedBy: caller.UserID,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		if err := s.repo.CreateConversation(txCtx, conv); err != nil {
			return err
		}
		return s.repo.UpsertParticipant(txCtx, domain.Participant{
			AcademyID:      academyID,
			ConversationID: conv.ID,
			UserID:         caller.UserID,
			Role:           domain.ParticipantMember,
			JoinedAt:       now,
		})
	}); err != nil {
		return ConversationView{}, err
	}
	return toConversationView(conv, nil, false), nil
}

func (s *Service) ListConversations(ctx context.Context, academyID uuid.UUID, scope string, caller CallerScope) ([]ConversationView, error) {
	if !caller.CanChat() {
		return nil, domain.ErrForbiddenConversation
	}
	allScope := strings.EqualFold(strings.TrimSpace(scope), "all")
	if allScope && !caller.Has(permChatModerateAll) {
		return nil, domain.ErrForbiddenConversation
	}

	lookupIDs := []uuid.UUID{caller.UserID}
	if !allScope && s.identityFacade != nil {
		childIDs, err := s.identityFacade.ListChildIDsByGuardian(ctx, academyID, caller.UserID)
		if err != nil {
			return nil, err
		}
		for _, cid := range childIDs {
			if !slices.Contains(lookupIDs, cid) {
				lookupIDs = append(lookupIDs, cid)
			}
		}
	}

	var convs []*domain.Conversation
	partsByConv := make(map[uuid.UUID][]domain.Participant)
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		var err error
		if allScope {
			convs, err = s.repo.ListAllConversationsByAcademy(txCtx, academyID)
		} else {
			convs, err = s.repo.ListConversationsForUsers(txCtx, academyID, lookupIDs)
		}
		if err != nil {
			return err
		}
		for _, c := range convs {
			parts, pErr := s.repo.ListParticipants(txCtx, academyID, c.ID)
			if pErr != nil {
				return pErr
			}
			partsByConv[c.ID] = parts
		}
		return nil
	}); err != nil {
		return nil, err
	}

	out := make([]ConversationView, 0, len(convs))
	for _, c := range convs {
		parts := partsByConv[c.ID]
		readOnly := isConversationReadOnlyForCaller(c, parts, caller)
		out = append(out, toConversationView(c, parts, readOnly))
	}
	return out, nil
}

func (s *Service) ListMessages(ctx context.Context, academyID, conversationID uuid.UUID, limit int32, caller CallerScope) ([]MessageView, error) {
	if !caller.CanChat() {
		return nil, domain.ErrForbiddenConversation
	}
	var msgs []*domain.Message
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		conv, parts, err := s.loadAndAuthorizeRead(txCtx, academyID, conversationID, caller)
		if err != nil {
			return err
		}
		_ = conv
		_ = parts
		msgs, err = s.repo.ListMessages(txCtx, academyID, conversationID, limit)
		return err
	}); err != nil {
		return nil, err
	}
	out := make([]MessageView, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, toMessageView(m))
	}
	return out, nil
}

func (s *Service) SendTextMessage(ctx context.Context, academyID, conversationID uuid.UUID, rawBody string, caller CallerScope) (MessageView, error) {
	body, err := domain.ValidateTextBody(rawBody)
	if err != nil {
		return MessageView{}, err
	}
	now := s.clock.Now().UTC()
	msg := &domain.Message{
		ID:             uuid.Must(uuid.NewV7()),
		AcademyID:      academyID,
		ConversationID: conversationID,
		SenderID:       caller.UserID,
		MessageType:    domain.MessageTypeText,
		Body:           body,
		CreatedAt:      now,
	}
	return s.persistAndBroadcastMessage(ctx, academyID, conversationID, msg, caller)
}

func (s *Service) UploadAttachmentMessage(ctx context.Context, academyID, conversationID uuid.UUID, input AttachmentUploadInput, caller CallerScope) (MessageView, error) {
	if err := domain.ValidateAttachment(input.MessageType, input.ContentType, input.SizeBytes, input.DurationSeconds); err != nil {
		return MessageView{}, err
	}
	caption := strings.TrimSpace(input.Body)
	if len([]rune(caption)) > domain.MaxMessageBodyLength {
		return MessageView{}, domain.ErrMessageTooLong
	}

	// Verify write authorization BEFORE uploading bytes to object storage.
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		_, _, err := s.loadAndAuthorizeWrite(txCtx, academyID, conversationID, caller)
		return err
	}); err != nil {
		return MessageView{}, err
	}

	purpose := storage.PurposeDocuments
	if input.MessageType == domain.MessageTypeVoiceNote || input.MessageType == domain.MessageTypeImage {
		purpose = storage.PurposeMedia
	}
	msgID := uuid.Must(uuid.NewV7())
	safeFilename := filepath.Base(strings.TrimSpace(input.Filename))
	if safeFilename == "" || safeFilename == "." || safeFilename == "/" {
		safeFilename = "attachment"
	}

	var uploaded storage.UploadResult
	if s.storage != nil {
		var err error
		uploaded, err = s.storage.Upload(ctx, storage.UploadInput{
			Purpose: purpose,
			Key: storage.KeyParams{
				TenantID:   academyID,
				EntityType: "chat_messages",
				EntityID:   msgID,
				Filename:   safeFilename,
			},
			Body:        input.Reader,
			ContentType: input.ContentType,
			Size:        input.SizeBytes,
		})
		if err != nil {
			return MessageView{}, err
		}
	}

	now := s.clock.Now().UTC()
	msg := &domain.Message{
		ID:                    msgID,
		AcademyID:             academyID,
		ConversationID:        conversationID,
		SenderID:              caller.UserID,
		MessageType:           input.MessageType,
		Body:                  caption,
		AttachmentKey:         uploaded.Key,
		AttachmentURL:         uploaded.URL,
		AttachmentContentType: input.ContentType,
		AttachmentSizeBytes:   input.SizeBytes,
		DurationSeconds:       input.DurationSeconds,
		CreatedAt:             now,
	}
	view, err := s.persistAndBroadcastMessage(ctx, academyID, conversationID, msg, caller)
	if err != nil && s.storage != nil && uploaded.Key != "" {
		_ = s.storage.Delete(ctx, purpose, uploaded.Key)
	}
	return view, err
}

func (s *Service) resolveObserverGuardians(ctx context.Context, academyID uuid.UUID, memberIDs []uuid.UUID) ([]uuid.UUID, error) {
	if s.identityFacade == nil {
		return nil, nil
	}
	out := make([]uuid.UUID, 0)
	for _, uid := range memberIDs {
		gids, err := s.identityFacade.ListGuardianIDsByChild(ctx, academyID, uid)
		if err != nil {
			return nil, err
		}
		for _, gid := range gids {
			if !slices.Contains(memberIDs, gid) && !slices.Contains(out, gid) {
				out = append(out, gid)
			}
		}
	}
	return out, nil
}

func (s *Service) persistAndBroadcastMessage(
	ctx context.Context,
	academyID, conversationID uuid.UUID,
	msg *domain.Message,
	caller CallerScope,
) (MessageView, error) {
	var (
		conv  *domain.Conversation
		parts []domain.Participant
	)
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		var err error
		conv, parts, err = s.loadAndAuthorizeWrite(txCtx, academyID, conversationID, caller)
		if err != nil {
			return err
		}
		if err := s.repo.CreateMessage(txCtx, msg); err != nil {
			return err
		}
		return s.repo.TouchConversation(txCtx, academyID, conversationID, msg.CreatedAt)
	}); err != nil {
		return MessageView{}, err
	}

	view := toMessageView(msg)
	if s.broadcaster != nil {
		memberIDs := make([]uuid.UUID, 0, len(parts))
		for _, p := range parts {
			if !slices.Contains(memberIDs, p.UserID) {
				memberIDs = append(memberIDs, p.UserID)
			}
		}
		recipients := append([]uuid.UUID(nil), memberIDs...)
		if conv.Kind != domain.ConversationAnnouncement {
			if gids, gErr := s.resolveObserverGuardians(ctx, academyID, memberIDs); gErr == nil {
				recipients = append(recipients, gids...)
			}
		}
		if payload, err := json.Marshal(view); err == nil {
			_ = s.broadcaster.Broadcast(ctx, BroadcastMessage{
				Type:             "chat.message.created",
				AcademyID:        academyID,
				ConversationID:   conversationID,
				BroadcastAcademy: conv.Kind == domain.ConversationAnnouncement,
				RecipientUserIDs: recipients,
				Payload:          payload,
			})
		}
	}
	return view, nil
}

func (s *Service) loadAndAuthorizeRead(txCtx context.Context, academyID, conversationID uuid.UUID, caller CallerScope) (*domain.Conversation, []domain.Participant, error) {
	conv, err := s.repo.GetConversationByID(txCtx, academyID, conversationID)
	if err != nil {
		return nil, nil, err
	}
	parts, err := s.repo.ListParticipants(txCtx, academyID, conversationID)
	if err != nil {
		return nil, nil, err
	}
	if conv.Kind == domain.ConversationAnnouncement || caller.Has(permChatModerateAll) {
		return conv, parts, nil
	}
	for _, p := range parts {
		if p.UserID == caller.UserID {
			return conv, parts, nil
		}
	}
	// Dynamic Guardian auto-visibility: if caller is a linked Guardian of any member in this conversation.
	if s.identityFacade != nil {
		for _, p := range parts {
			if p.Role != domain.ParticipantMember {
				continue
			}
			linked, lErr := s.identityFacade.IsGuardianOf(txCtx, academyID, caller.UserID, p.UserID)
			if lErr == nil && linked {
				return conv, parts, nil
			}
		}
	}
	return nil, nil, domain.ErrForbiddenConversation
}

func (s *Service) loadAndAuthorizeWrite(txCtx context.Context, academyID, conversationID uuid.UUID, caller CallerScope) (*domain.Conversation, []domain.Participant, error) {
	if !caller.CanChat() {
		return nil, nil, domain.ErrForbiddenConversation
	}
	conv, err := s.repo.GetConversationByID(txCtx, academyID, conversationID)
	if err != nil {
		return nil, nil, err
	}
	parts, err := s.repo.ListParticipants(txCtx, academyID, conversationID)
	if err != nil {
		return nil, nil, err
	}
	if conv.Kind == domain.ConversationAnnouncement {
		if !caller.CanPostAnnouncement() {
			return nil, nil, domain.ErrAnnouncementReadOnly
		}
		return conv, parts, nil
	}
	for _, p := range parts {
		if p.UserID == caller.UserID {
			if p.Role == domain.ParticipantObserver {
				return nil, nil, domain.ErrObserverReadOnly
			}
			return conv, parts, nil
		}
	}
	// Check if caller is an observing Guardian (explicitly return ErrObserverReadOnly).
	if s.identityFacade != nil {
		for _, p := range parts {
			if p.Role == domain.ParticipantMember {
				if linked, lErr := s.identityFacade.IsGuardianOf(txCtx, academyID, caller.UserID, p.UserID); lErr == nil && linked {
					return nil, nil, domain.ErrObserverReadOnly
				}
			}
		}
	}
	return nil, nil, domain.ErrForbiddenConversation
}

func isConversationReadOnlyForCaller(conv *domain.Conversation, parts []domain.Participant, caller CallerScope) bool {
	if conv.Kind == domain.ConversationAnnouncement {
		return !caller.CanPostAnnouncement()
	}
	for _, p := range parts {
		if p.UserID == caller.UserID {
			return p.Role == domain.ParticipantObserver
		}
	}
	return true
}

func toConversationView(conv *domain.Conversation, parts []domain.Participant, readOnly bool) ConversationView {
	v := ConversationView{
		ID:        conv.ID.String(),
		AcademyID: conv.AcademyID.String(),
		Kind:      string(conv.Kind),
		Title:     conv.Title,
		CreatedBy: conv.CreatedBy.String(),
		CreatedAt: conv.CreatedAt,
		UpdatedAt: conv.UpdatedAt,
		ReadOnly:  readOnly,
	}
	if conv.ClassGroupID != nil {
		v.ClassGroupID = conv.ClassGroupID.String()
	}
	if len(parts) > 0 {
		v.Participants = make([]ParticipantView, 0, len(parts))
		for _, p := range parts {
			v.Participants = append(v.Participants, ParticipantView{
				UserID: p.UserID.String(),
				Role:   string(p.Role),
			})
		}
	}
	return v
}

func toMessageView(m *domain.Message) MessageView {
	return MessageView{
		ID:                    m.ID.String(),
		ConversationID:        m.ConversationID.String(),
		SenderID:              m.SenderID.String(),
		MessageType:           string(m.MessageType),
		Body:                  m.Body,
		AttachmentKey:         m.AttachmentKey,
		AttachmentURL:         m.AttachmentURL,
		AttachmentContentType: m.AttachmentContentType,
		AttachmentSizeBytes:   m.AttachmentSizeBytes,
		DurationSeconds:       m.DurationSeconds,
		CreatedAt:             m.CreatedAt,
	}
}
