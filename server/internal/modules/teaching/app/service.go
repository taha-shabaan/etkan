package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	academycontracts "github.com/etkan/server/internal/modules/academy/contracts"
	"github.com/etkan/server/internal/modules/teaching/domain"
	"github.com/etkan/server/internal/platform/events/outbox"
	"github.com/etkan/server/internal/shared/contracts/clock"
	"github.com/etkan/server/internal/shared/contracts/unitofwork"
	"github.com/google/uuid"
)

const (
	permGroupsManage       = "groups.manage"
	permGroupsViewAll      = "groups.view_all"
	permGroupsViewOwn      = "groups.view_own"
	permSessionsConduct    = "sessions.conduct"
	permSessionsAttendance = "sessions.attendance"
	roleStudent            = "student"
)

type CallerScope struct {
	UserID      uuid.UUID
	Roles       []string
	Permissions []string
}

func (c CallerScope) Has(perm string) bool {
	return slices.Contains(c.Permissions, perm)
}

func (c CallerScope) canConduct(teacherID uuid.UUID) bool {
	return c.Has(permGroupsManage) || (c.Has(permSessionsConduct) && teacherID == c.UserID)
}

func (c CallerScope) canMarkAttendance(teacherID uuid.UUID) bool {
	return c.Has(permGroupsManage) || (c.Has(permSessionsAttendance) && teacherID == c.UserID)
}

type SessionView struct {
	ID              string    `json:"id"`
	AcademyID       string    `json:"academy_id"`
	ClassGroupID    string    `json:"class_group_id"`
	TeacherID       string    `json:"teacher_id"`
	StartsAt        time.Time `json:"starts_at"`
	EndsAt          time.Time `json:"ends_at"`
	StartsAtLocal   string    `json:"starts_at_local"`
	EndsAtLocal     string    `json:"ends_at_local"`
	Timezone        string    `json:"timezone"`
	Status          string    `json:"status"`
	MeetingURL      string    `json:"meeting_url,omitempty"`
	MeetingProvider string    `json:"meeting_provider,omitempty"`
}

type AttendanceView struct {
	StudentID string     `json:"student_id"`
	Status    string     `json:"status"`
	Notes     string     `json:"notes,omitempty"`
	MarkedBy  string     `json:"marked_by,omitempty"`
	MarkedAt  *time.Time `json:"marked_at,omitempty"`
}

type SessionDetailView struct {
	SessionView
	Attendance []AttendanceView `json:"attendance"`
}

type ScheduleSessionInput struct {
	ClassGroupID    uuid.UUID
	StartsAt        time.Time
	EndsAt          time.Time
	MeetingURL      string
	MeetingProvider string
	IdempotencyKey  string
}

type Service struct {
	repo          domain.Repository
	txManager     unitofwork.TxManager
	academyFacade academycontracts.Facade
	outbox        outbox.Writer
	clock         clock.Clock
	meetings      MeetingDeps
}

func NewService(
	repo domain.Repository,
	txManager unitofwork.TxManager,
	academyFacade academycontracts.Facade,
	outboxWriter outbox.Writer,
	clk clock.Clock,
	meetingDeps MeetingDeps,
) *Service {
	return &Service{
		repo:          repo,
		txManager:     txManager,
		academyFacade: academyFacade,
		outbox:        outboxWriter,
		clock:         clk,
		meetings:      meetingDeps,
	}
}

func (s *Service) withinTx(ctx context.Context, fn func(context.Context) error) error {
	if s.txManager != nil {
		return s.txManager.WithinTx(ctx, fn)
	}
	return fn(ctx)
}

func (s *Service) ScheduleSession(ctx context.Context, academyID uuid.UUID, caller CallerScope, input ScheduleSessionInput) (SessionDetailView, error) {
	snap, err := s.academyFacade.GetClassGroupSnapshot(ctx, academyID.String(), input.ClassGroupID.String())
	if err != nil {
		if errors.Is(err, academycontracts.ErrClassGroupNotFound) {
			return SessionDetailView{}, domain.ErrClassGroupNotFound
		}
		return SessionDetailView{}, err
	}
	if snap.Status != "active" {
		return SessionDetailView{}, domain.ErrClassGroupInactive
	}
	teacherID, err := uuid.Parse(snap.TeacherID)
	if err != nil {
		return SessionDetailView{}, domain.ErrCorruptClassGroupSnapshot
	}
	if !caller.canConduct(teacherID) {
		return SessionDetailView{}, domain.ErrForbiddenScope
	}

	studentIDs := make([]uuid.UUID, 0, len(snap.StudentIDs))
	for _, raw := range snap.StudentIDs {
		sid, parseErr := uuid.Parse(raw)
		if parseErr != nil {
			return SessionDetailView{}, domain.ErrCorruptClassGroupSnapshot
		}
		studentIDs = append(studentIDs, sid)
	}

	idem := strings.TrimSpace(input.IdempotencyKey)
	if err := domain.ValidateSessionWindow(input.StartsAt, input.EndsAt); err != nil {
		return SessionDetailView{}, err
	}
	if _, err := domain.ValidateMeetingURL(input.MeetingURL); err != nil {
		return SessionDetailView{}, err
	}

	if idem != "" {
		var existingDetail SessionDetailView
		var found bool
		err := s.withinTx(ctx, func(txCtx context.Context) error {
			existing, lookupErr := s.repo.GetSessionByIdempotencyKey(txCtx, academyID, idem)
			if lookupErr != nil {
				if errors.Is(lookupErr, domain.ErrSessionNotFound) {
					return nil
				}
				return lookupErr
			}
			if !existing.MatchesIdempotencyInput(input.ClassGroupID, input.StartsAt, input.EndsAt) {
				return domain.ErrIdempotencyConflict
			}
			existingDetail, lookupErr = s.loadDetailView(txCtx, academyID, caller.UserID, existing)
			if lookupErr == nil {
				found = true
			}
			return lookupErr
		})
		if err != nil {
			return SessionDetailView{}, err
		}
		if found {
			return existingDetail, nil
		}
	}

	meetingURL, resolvedProvider, externalID, err := s.resolveMeetingForSession(
		ctx,
		academyID,
		teacherID,
		snap.Name,
		input.StartsAt,
		input.EndsAt,
		input.MeetingProvider,
		input.MeetingURL,
	)
	if err != nil {
		return SessionDetailView{}, err
	}

	sess, err := domain.NewSession(
		academyID,
		input.ClassGroupID,
		teacherID,
		input.StartsAt,
		input.EndsAt,
		meetingURL,
		idem,
		s.clock.Now(),
	)
	if err != nil {
		return SessionDetailView{}, err
	}
	sess.MeetingProvider = resolvedProvider
	sess.MeetingExternalID = externalID

	var detail SessionDetailView
	err = s.withinTx(ctx, func(txCtx context.Context) error {
		if idem != "" {
			existing, lookupErr := s.repo.GetSessionByIdempotencyKey(txCtx, academyID, idem)
			if lookupErr == nil && existing != nil {
				if !existing.MatchesIdempotencyInput(input.ClassGroupID, input.StartsAt, input.EndsAt) {
					return domain.ErrIdempotencyConflict
				}
				detail, lookupErr = s.loadDetailView(txCtx, academyID, caller.UserID, existing)
				return lookupErr
			}
			if lookupErr != nil && !errors.Is(lookupErr, domain.ErrSessionNotFound) {
				return lookupErr
			}
		}
		if err := s.repo.CreateSessionWithAttendance(txCtx, sess, studentIDs); err != nil {
			return err
		}
		if s.outbox != nil {
			if err := s.outbox.Append(txCtx, "teaching", sess.PullEvents()...); err != nil {
				return err
			}
		}
		var loadErr error
		detail, loadErr = s.loadDetailView(txCtx, academyID, caller.UserID, sess)
		return loadErr
	})
	if (errors.Is(err, domain.ErrDuplicateIdempotency) || errors.Is(err, domain.ErrTeacherOverlap) || errors.Is(err, domain.ErrStudentOverlap)) && idem != "" {
		var recovered SessionDetailView
		recErr := s.withinTx(ctx, func(txCtx context.Context) error {
			existing, lookupErr := s.repo.GetSessionByIdempotencyKey(txCtx, academyID, idem)
			if lookupErr != nil {
				return lookupErr
			}
			if !existing.MatchesIdempotencyInput(input.ClassGroupID, input.StartsAt, input.EndsAt) {
				return domain.ErrIdempotencyConflict
			}
			recovered, lookupErr = s.loadDetailView(txCtx, academyID, caller.UserID, existing)
			return lookupErr
		})
		if recErr == nil {
			return recovered, nil
		}
		if errors.Is(recErr, domain.ErrIdempotencyConflict) {
			return SessionDetailView{}, recErr
		}
	}
	if err != nil {
		return SessionDetailView{}, err
	}
	return detail, nil
}

func (s *Service) ListSessions(ctx context.Context, academyID uuid.UUID, caller CallerScope) ([]SessionView, error) {
	var (
		sessions []*domain.Session
		tz       string
	)
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		var err error
		tz, err = s.repo.GetUserTimezone(txCtx, academyID, caller.UserID)
		if err != nil {
			return err
		}
		switch {
		case caller.Has(permGroupsViewAll):
			sessions, err = s.repo.ListSessionsByAcademy(txCtx, academyID)
		case (caller.Has(permSessionsConduct) || caller.Has(permGroupsViewOwn)) && slices.Contains(caller.Roles, roleStudent):
			sessions, err = s.repo.ListSessionsByParticipant(txCtx, academyID, caller.UserID)
		case caller.Has(permSessionsConduct) || caller.Has(permGroupsViewOwn):
			sessions, err = s.repo.ListSessionsByTeacher(txCtx, academyID, caller.UserID)
		default:
			sessions, err = s.repo.ListSessionsByStudent(txCtx, academyID, caller.UserID)
		}
		return err
	}); err != nil {
		return nil, err
	}

	out := make([]SessionView, 0, len(sessions))
	for _, sess := range sessions {
		out = append(out, toSessionView(sess, tz))
	}
	return out, nil
}

func (s *Service) GetSession(ctx context.Context, academyID, sessionID uuid.UUID, caller CallerScope) (SessionDetailView, error) {
	var (
		sess   *domain.Session
		detail SessionDetailView
	)
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		var err error
		sess, err = s.repo.GetSessionByID(txCtx, academyID, sessionID)
		if err != nil {
			return err
		}
		detail, err = s.loadDetailView(txCtx, academyID, caller.UserID, sess)
		return err
	}); err != nil {
		return SessionDetailView{}, err
	}

	if !caller.Has(permGroupsViewAll) && sess.TeacherID != caller.UserID {
		isEnrolled := false
		for _, a := range detail.Attendance {
			if a.StudentID == caller.UserID.String() {
				isEnrolled = true
				break
			}
		}
		if !isEnrolled {
			return SessionDetailView{}, domain.ErrForbiddenScope
		}
	}

	return detail, nil
}

func (s *Service) MarkStudentAttendance(
	ctx context.Context,
	academyID, sessionID, studentID uuid.UUID,
	status domain.AttendanceStatus,
	notes string,
	caller CallerScope,
) (SessionDetailView, error) {
	var detail SessionDetailView
	now := s.clock.Now().UTC()
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		sess, err := s.repo.GetSessionByIDForUpdate(txCtx, academyID, sessionID)
		if err != nil {
			return err
		}
		if !caller.canMarkAttendance(sess.TeacherID) {
			return domain.ErrForbiddenScope
		}
		if err := sess.ValidateAttendanceUpdate(status); err != nil {
			return err
		}
		if err := s.repo.UpdateStudentAttendance(txCtx, academyID, sessionID, studentID, caller.UserID, status, strings.TrimSpace(notes), now); err != nil {
			return err
		}
		if s.outbox != nil {
			evt := domain.NewAttendanceMarked(academyID, sessionID, studentID, status, now)
			if err := s.outbox.Append(txCtx, "teaching", evt); err != nil {
				return err
			}
		}
		detail, err = s.loadDetailView(txCtx, academyID, caller.UserID, sess)
		return err
	}); err != nil {
		return SessionDetailView{}, err
	}
	return detail, nil
}

func (s *Service) StartSession(ctx context.Context, academyID, sessionID uuid.UUID, caller CallerScope) (SessionView, error) {
	return s.transitionSessionStatus(ctx, academyID, sessionID, caller, func(sess *domain.Session, now time.Time) error {
		return sess.Start(now)
	})
}

func (s *Service) CompleteSession(ctx context.Context, academyID, sessionID uuid.UUID, caller CallerScope) (SessionView, error) {
	return s.transitionSessionStatus(ctx, academyID, sessionID, caller, func(sess *domain.Session, now time.Time) error {
		return sess.Complete(now)
	})
}

func (s *Service) transitionSessionStatus(
	ctx context.Context,
	academyID, sessionID uuid.UUID,
	caller CallerScope,
	apply func(*domain.Session, time.Time) error,
) (SessionView, error) {
	var (
		sess *domain.Session
		tz   string
	)
	now := s.clock.Now().UTC()
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		var err error
		sess, err = s.repo.GetSessionByIDForUpdate(txCtx, academyID, sessionID)
		if err != nil {
			return err
		}
		if !caller.canConduct(sess.TeacherID) {
			return domain.ErrForbiddenScope
		}
		if err := apply(sess, now); err != nil {
			return err
		}
		if err := s.repo.UpdateSessionStatus(txCtx, academyID, sessionID, sess.Status, now); err != nil {
			return err
		}
		if s.outbox != nil {
			if err := s.outbox.Append(txCtx, "teaching", sess.PullEvents()...); err != nil {
				return err
			}
		}
		tz, err = s.repo.GetUserTimezone(txCtx, academyID, caller.UserID)
		return err
	}); err != nil {
		return SessionView{}, err
	}
	return toSessionView(sess, tz), nil
}

func (s *Service) CancelSession(ctx context.Context, academyID, sessionID uuid.UUID, caller CallerScope) (SessionView, error) {
	var (
		sess *domain.Session
		tz   string
	)
	now := s.clock.Now().UTC()
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		var err error
		sess, err = s.repo.GetSessionByIDForUpdate(txCtx, academyID, sessionID)
		if err != nil {
			return err
		}
		if !caller.canConduct(sess.TeacherID) {
			return domain.ErrForbiddenScope
		}
		if err := sess.Cancel(now); err != nil {
			return err
		}
		if err := s.repo.CancelSession(txCtx, academyID, sessionID, now); err != nil {
			return err
		}
		if s.outbox != nil {
			if err := s.outbox.Append(txCtx, "teaching", sess.PullEvents()...); err != nil {
				return err
			}
		}
		tz, err = s.repo.GetUserTimezone(txCtx, academyID, caller.UserID)
		return err
	}); err != nil {
		return SessionView{}, err
	}
	return toSessionView(sess, tz), nil
}

func (s *Service) UpdateTimezone(ctx context.Context, academyID, userID uuid.UUID, rawTZ string) (string, error) {
	resolved, _, err := domain.NormalizeTimezone(rawTZ)
	if err != nil {
		return "", err
	}
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		return s.repo.UpdateUserTimezone(txCtx, academyID, userID, resolved, s.clock.Now())
	}); err != nil {
		return "", err
	}
	return resolved, nil
}

func (s *Service) loadDetailView(ctx context.Context, academyID, userID uuid.UUID, sess *domain.Session) (SessionDetailView, error) {
	att, err := s.repo.ListSessionAttendance(ctx, academyID, sess.ID)
	if err != nil {
		return SessionDetailView{}, err
	}
	tz, err := s.repo.GetUserTimezone(ctx, academyID, userID)
	if err != nil {
		return SessionDetailView{}, err
	}
	return toDetailView(sess, att, tz), nil
}

func toSessionView(sess *domain.Session, tz string) SessionView {
	startLocal, resolvedTZ, err := domain.FormatInTimezone(sess.StartsAt, tz)
	if err != nil {
		startLocal, resolvedTZ, _ = domain.FormatInTimezone(sess.StartsAt, domain.DefaultTimezone)
	}
	endLocal, _, err := domain.FormatInTimezone(sess.EndsAt, resolvedTZ)
	if err != nil {
		endLocal = sess.EndsAt.UTC().Format(time.RFC3339)
	}
	return SessionView{
		ID:              sess.ID.String(),
		AcademyID:       sess.AcademyID.String(),
		ClassGroupID:    sess.ClassGroupID.String(),
		TeacherID:       sess.TeacherID.String(),
		StartsAt:        sess.StartsAt,
		EndsAt:          sess.EndsAt,
		StartsAtLocal:   startLocal,
		EndsAtLocal:     endLocal,
		Timezone:        resolvedTZ,
		Status:          string(sess.Status),
		MeetingURL:      sess.MeetingURL,
		MeetingProvider: sess.MeetingProvider,
	}
}

func toDetailView(sess *domain.Session, att []domain.AttendanceRecord, tz string) SessionDetailView {
	views := make([]AttendanceView, 0, len(att))
	for _, a := range att {
		markedBy := ""
		if a.MarkedBy != nil {
			markedBy = a.MarkedBy.String()
		}
		views = append(views, AttendanceView{
			StudentID: a.StudentID.String(),
			Status:    string(a.Status),
			Notes:     a.Notes,
			MarkedBy:  markedBy,
			MarkedAt:  a.MarkedAt,
		})
	}
	return SessionDetailView{
		SessionView: toSessionView(sess, tz),
		Attendance:  views,
	}
}
