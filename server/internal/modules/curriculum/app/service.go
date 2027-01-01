package app

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/etkan/server/internal/modules/curriculum/domain"
	identitycontracts "github.com/etkan/server/internal/modules/identity/contracts"
	"github.com/etkan/server/internal/shared/contracts/clock"
	"github.com/etkan/server/internal/shared/contracts/iamreader"
	"github.com/etkan/server/internal/shared/contracts/unitofwork"
	"github.com/google/uuid"
)

const (
	permLogsRecitation  = "logs.recitation"
	permSessionsConduct = "sessions.conduct"
	permGroupsManage    = "groups.manage"
	permGroupsViewAll   = "groups.view_all"
	permStudentsViewAll = "students.view_all"
)

type CallerScope struct {
	UserID      uuid.UUID
	Roles       []string
	Permissions []string
}

func (c CallerScope) Has(perm string) bool {
	return slices.Contains(c.Permissions, perm)
}

func (c CallerScope) CanAuthorCurriculum() bool {
	return c.Has(permLogsRecitation) || c.Has(permSessionsConduct) || c.Has(permGroupsManage)
}

func (c CallerScope) CanViewAllStudents() bool {
	return c.Has(permStudentsViewAll) || c.Has(permGroupsViewAll)
}

type CreateTrackInput struct {
	SubjectCode string
	Title       string
	Description string
	TrackKind   string
}

type CreateAssignmentInput struct {
	SubjectCode  string
	TrackID      *uuid.UUID
	ClassGroupID *uuid.UUID
	StudentID    uuid.UUID
	Title        string
	Instructions string
	DueAt        *time.Time
}

type LogProgressInput struct {
	SubjectCode      string
	TrackID          *uuid.UUID
	ClassGroupID     *uuid.UUID
	SessionID        *uuid.UUID
	AssignmentID     *uuid.UUID
	StudentID        uuid.UUID
	EvaluationRating *int
	Notes            string
	VoiceNoteRef     string
	LoggedAt         *time.Time
	Extension        json.RawMessage
}

type ListQueryInput struct {
	StudentID   *uuid.UUID
	SubjectCode string
	Limit       int32
}

type Service struct {
	repo           domain.Repository
	txManager      unitofwork.TxManager
	identityFacade identitycontracts.Facade
	iamReader      iamreader.Reader
	registry       *domain.ExtensionRegistry
	clock          clock.Clock
}

func NewService(
	repo domain.Repository,
	txManager unitofwork.TxManager,
	identityFacade identitycontracts.Facade,
	iamReader iamreader.Reader,
	registry *domain.ExtensionRegistry,
	clk clock.Clock,
) *Service {
	if registry == nil {
		registry = domain.NewDefaultExtensionRegistry()
	}
	return &Service{
		repo:           repo,
		txManager:      txManager,
		identityFacade: identityFacade,
		iamReader:      iamReader,
		registry:       registry,
		clock:          clk,
	}
}

func (s *Service) withinTx(ctx context.Context, fn func(context.Context) error) error {
	if s.txManager != nil {
		return s.txManager.WithinTx(ctx, fn)
	}
	return fn(ctx)
}

func (s *Service) ListSubjects(ctx context.Context) ([]domain.Subject, error) {
	return s.repo.ListSubjects(ctx)
}

func (s *Service) CreateTrack(ctx context.Context, academyID uuid.UUID, in CreateTrackInput, caller CallerScope) (domain.Track, error) {
	if !caller.CanAuthorCurriculum() {
		return domain.Track{}, domain.ErrForbiddenCurriculum
	}
	subject := domain.NormalizeSubjectCode(in.SubjectCode)
	if _, ok := s.registry.Get(subject); !ok {
		return domain.Track{}, domain.ErrUnknownSubject
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return domain.Track{}, domain.ErrInvalidTrackTitle
	}
	kind := strings.TrimSpace(strings.ToLower(in.TrackKind))
	if kind == "" {
		kind = "standard"
	}
	now := s.clock.Now().UTC()
	track := domain.Track{
		ID:          uuid.Must(uuid.NewV7()),
		AcademyID:   academyID,
		SubjectCode: subject,
		Title:       title,
		Description: strings.TrimSpace(in.Description),
		TrackKind:   kind,
		Status:      domain.TrackStatusActive,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		return s.repo.CreateTrack(txCtx, &track)
	}); err != nil {
		return domain.Track{}, err
	}
	return track, nil
}

func (s *Service) ListTracks(ctx context.Context, academyID uuid.UUID, subjectCode string) ([]domain.Track, error) {
	var tracks []domain.Track
	subject := domain.NormalizeSubjectCode(subjectCode)
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		var err error
		tracks, err = s.repo.ListTracks(txCtx, academyID, subject)
		return err
	}); err != nil {
		return nil, err
	}
	return tracks, nil
}

func (s *Service) CreateAssignment(ctx context.Context, academyID uuid.UUID, in CreateAssignmentInput, caller CallerScope) (domain.Assignment, error) {
	if !caller.CanAuthorCurriculum() {
		return domain.Assignment{}, domain.ErrForbiddenCurriculum
	}
	subject := domain.NormalizeSubjectCode(in.SubjectCode)
	if _, ok := s.registry.Get(subject); !ok {
		return domain.Assignment{}, domain.ErrUnknownSubject
	}
	title := strings.TrimSpace(in.Title)
	if title == "" || in.StudentID == uuid.Nil {
		return domain.Assignment{}, domain.ErrInvalidAssignment
	}
	now := s.clock.Now().UTC()
	a := domain.Assignment{
		ID:           uuid.Must(uuid.NewV7()),
		AcademyID:    academyID,
		SubjectCode:  subject,
		TrackID:      in.TrackID,
		ClassGroupID: in.ClassGroupID,
		StudentID:    in.StudentID,
		TeacherID:    caller.UserID,
		Title:        title,
		Instructions: strings.TrimSpace(in.Instructions),
		DueAt:        in.DueAt,
		Status:       domain.AssignmentAssigned,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		if s.iamReader != nil {
			auth, err := s.iamReader.LoadUserAuth(txCtx, academyID, in.StudentID)
			if err != nil {
				return domain.ErrStudentNotFound
			}
			if len(auth.Roles) == 0 {
				return domain.ErrStudentNotFound
			}
		}
		return s.repo.CreateAssignment(txCtx, &a)
	}); err != nil {
		return domain.Assignment{}, err
	}
	return a, nil
}

func (s *Service) ListAssignments(ctx context.Context, academyID uuid.UUID, q ListQueryInput, caller CallerScope) ([]domain.Assignment, error) {
	var out []domain.Assignment
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		studentIDs, teacherID, err := s.resolveReadScope(txCtx, academyID, q.StudentID, caller)
		if err != nil {
			return err
		}
		out, err = s.repo.ListAssignments(txCtx, domain.AssignmentFilter{
			AcademyID:   academyID,
			StudentIDs:  studentIDs,
			TeacherID:   teacherID,
			SubjectCode: domain.NormalizeSubjectCode(q.SubjectCode),
			Limit:       q.Limit,
		})
		return err
	}); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) LogProgress(ctx context.Context, academyID uuid.UUID, in LogProgressInput, caller CallerScope) (domain.ProgressLog, error) {
	if !caller.CanAuthorCurriculum() {
		return domain.ProgressLog{}, domain.ErrForbiddenCurriculum
	}
	if in.StudentID == uuid.Nil {
		return domain.ProgressLog{}, domain.ErrStudentNotFound
	}
	subject := domain.NormalizeSubjectCode(in.SubjectCode)
	normalizedExt, err := s.registry.Validate(subject, in.Extension)
	if err != nil {
		return domain.ProgressLog{}, err
	}
	if err := domain.ValidateEvaluationRating(in.EvaluationRating); err != nil {
		return domain.ProgressLog{}, err
	}
	voiceRef, err := domain.ValidateVoiceNoteRef(in.VoiceNoteRef)
	if err != nil {
		return domain.ProgressLog{}, err
	}
	now := s.clock.Now().UTC()
	loggedAt := now
	if in.LoggedAt != nil && !in.LoggedAt.IsZero() {
		loggedAt = in.LoggedAt.UTC()
	}
	entry := domain.ProgressLog{
		ID:               uuid.Must(uuid.NewV7()),
		AcademyID:        academyID,
		SubjectCode:      subject,
		TrackID:          in.TrackID,
		ClassGroupID:     in.ClassGroupID,
		SessionID:        in.SessionID,
		AssignmentID:     in.AssignmentID,
		StudentID:        in.StudentID,
		TeacherID:        caller.UserID,
		EvaluationRating: in.EvaluationRating,
		Notes:            strings.TrimSpace(in.Notes),
		VoiceNoteRef:     voiceRef,
		LoggedAt:         loggedAt,
		CreatedAt:        now,
		Extension:        normalizedExt,
	}
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		if s.iamReader != nil {
			auth, loadErr := s.iamReader.LoadUserAuth(txCtx, academyID, in.StudentID)
			if loadErr != nil || len(auth.Roles) == 0 {
				return domain.ErrStudentNotFound
			}
		}
		if err := s.repo.CreateProgressLog(txCtx, &entry); err != nil {
			return err
		}
		switch subject {
		case domain.SubjectQuran:
			var q domain.QuranRecitationPayload
			if err := json.Unmarshal(normalizedExt, &q); err != nil {
				return err
			}
			return s.repo.SaveQuranExtension(txCtx, academyID, entry.ID, q)
		case domain.SubjectArabic:
			var a domain.ArabicProgressPayload
			if err := json.Unmarshal(normalizedExt, &a); err != nil {
				return err
			}
			return s.repo.SaveArabicExtension(txCtx, academyID, entry.ID, a)
		default:
			return nil
		}
	}); err != nil {
		return domain.ProgressLog{}, err
	}
	return entry, nil
}

func (s *Service) ListProgressLogs(ctx context.Context, academyID uuid.UUID, q ListQueryInput, caller CallerScope) ([]domain.ProgressLog, error) {
	var out []domain.ProgressLog
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		studentIDs, teacherID, err := s.resolveReadScope(txCtx, academyID, q.StudentID, caller)
		if err != nil {
			return err
		}
		out, err = s.repo.ListProgressLogs(txCtx, domain.ProgressLogFilter{
			AcademyID:   academyID,
			StudentIDs:  studentIDs,
			TeacherID:   teacherID,
			SubjectCode: domain.NormalizeSubjectCode(q.SubjectCode),
			Limit:       q.Limit,
		})
		return err
	}); err != nil {
		return nil, err
	}
	return out, nil
}

// resolveReadScope strictly enforces who can see which Students' progress logs/assignments:
// - Academy staff with students.view_all / groups.view_all: unrestricted (or filtered to requestedStudentID).
// - Teachers (CanAuthorCurriculum): restricted to logs/assignments authored by them.
// - Students & Guardians: strictly own user ID + live linked Child Profiles from identityFacade.
func (s *Service) resolveReadScope(ctx context.Context, academyID uuid.UUID, requestedStudentID *uuid.UUID, caller CallerScope) ([]uuid.UUID, *uuid.UUID, error) {
	if caller.CanViewAllStudents() {
		if requestedStudentID != nil && *requestedStudentID != uuid.Nil {
			return []uuid.UUID{*requestedStudentID}, nil, nil
		}
		return nil, nil, nil
	}
	if caller.CanAuthorCurriculum() {
		tid := caller.UserID
		if requestedStudentID != nil && *requestedStudentID != uuid.Nil {
			return []uuid.UUID{*requestedStudentID}, &tid, nil
		}
		return nil, &tid, nil
	}

	allowed := []uuid.UUID{caller.UserID}
	if s.identityFacade != nil {
		childIDs, err := s.identityFacade.ListChildIDsByGuardian(ctx, academyID, caller.UserID)
		if err != nil {
			return nil, nil, err
		}
		for _, cid := range childIDs {
			if !slices.Contains(allowed, cid) {
				allowed = append(allowed, cid)
			}
		}
	}
	if requestedStudentID != nil && *requestedStudentID != uuid.Nil {
		if !slices.Contains(allowed, *requestedStudentID) {
			return nil, nil, domain.ErrForbiddenCurriculum
		}
		return []uuid.UUID{*requestedStudentID}, nil, nil
	}
	return allowed, nil, nil
}
