package domain

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/etkan/server/internal/shared/domain/event"
	"github.com/google/uuid"
)

type SessionStatus string
type AttendanceStatus string

const (
	SessionStatusScheduled SessionStatus = "scheduled"
	SessionStatusLive      SessionStatus = "live"
	SessionStatusCompleted SessionStatus = "completed"
	SessionStatusCancelled SessionStatus = "cancelled"

	AttendanceScheduled AttendanceStatus = "scheduled"
	AttendancePresent   AttendanceStatus = "present"
	AttendanceAbsent    AttendanceStatus = "absent"
	AttendanceExcused   AttendanceStatus = "excused"
	AttendanceCancelled AttendanceStatus = "cancelled"

	DefaultTimezone    = "Africa/Cairo"
	MaxSessionDuration = 8 * time.Hour
)

var (
	ErrInvalidSessionWindow      = errors.New("session ends_at must be after starts_at and at most 8 hours")
	ErrInvalidTimezone           = errors.New("invalid IANA timezone")
	ErrInvalidAttendanceStatus   = errors.New("attendance status must be scheduled, present, absent, or excused")
	ErrSessionNotFound           = errors.New("session not found")
	ErrSessionCancelled          = errors.New("cannot update attendance on a cancelled session")
	ErrSessionAlreadyClosed      = errors.New("session is already completed or cancelled")
	ErrTeacherOverlap            = errors.New("teacher already has a conflicting session in this time window")
	ErrStudentOverlap            = errors.New("an enrolled student already has a conflicting session in this time window")
	ErrAttendanceNotFound        = errors.New("student is not enrolled in this session")
	ErrForbiddenScope            = errors.New("forbidden: session is outside your assigned scope")
	ErrClassGroupInactive        = errors.New("cannot schedule session for an inactive class group")
	ErrClassGroupNotFound        = errors.New("class group not found")
	ErrCorruptClassGroupSnapshot = errors.New("class group snapshot contains invalid identifiers")
	ErrDuplicateIdempotency      = errors.New("duplicate idempotency key")
	ErrIdempotencyConflict       = errors.New("idempotency key already used for a different session payload")
	ErrInvalidSessionTransition  = errors.New("invalid session status transition")
)

// Session is a single scheduled live occurrence of a ClassGroup stored in UTC.
type Session struct {
	ID                uuid.UUID
	AcademyID         uuid.UUID
	ClassGroupID      uuid.UUID
	TeacherID         uuid.UUID
	StartsAt          time.Time
	EndsAt            time.Time
	Status            SessionStatus
	MeetingURL        string
	MeetingProvider   string
	MeetingExternalID string
	IdempotencyKey    string
	CreatedAt         time.Time
	UpdatedAt         time.Time
	events            []event.Event
}

// AttendanceRecord tracks one enrolled Student's status inside a Session.
type AttendanceRecord struct {
	AcademyID uuid.UUID
	SessionID uuid.UUID
	StudentID uuid.UUID
	Status    AttendanceStatus
	Notes     string
	MarkedBy  *uuid.UUID
	MarkedAt  *time.Time
}

// ValidateSessionWindow enforces endsAt > startsAt and duration <= MaxSessionDuration.
func ValidateSessionWindow(startsAt, endsAt time.Time) error {
	dur := endsAt.UTC().Sub(startsAt.UTC())
	if dur <= 0 || dur > MaxSessionDuration {
		return ErrInvalidSessionWindow
	}
	return nil
}

// NewSession constructs a UTC-normalized Session with validated time window.
func NewSession(
	academyID, classGroupID, teacherID uuid.UUID,
	startsAt, endsAt time.Time,
	meetingURL, idempotencyKey string,
	now time.Time,
) (*Session, error) {
	sUTC := startsAt.UTC()
	eUTC := endsAt.UTC()
	if err := ValidateSessionWindow(sUTC, eUTC); err != nil {
		return nil, err
	}
	if academyID == uuid.Nil || classGroupID == uuid.Nil || teacherID == uuid.Nil {
		return nil, ErrInvalidSessionWindow
	}
	cleanURL, err := ValidateMeetingURL(meetingURL)
	if err != nil {
		return nil, err
	}
	ts := now.UTC()
	sess := &Session{
		ID:              uuid.Must(uuid.NewV7()),
		AcademyID:       academyID,
		ClassGroupID:    classGroupID,
		TeacherID:       teacherID,
		StartsAt:        sUTC,
		EndsAt:          eUTC,
		Status:          SessionStatusScheduled,
		MeetingURL:      cleanURL,
		MeetingProvider: MeetingProviderManual,
		IdempotencyKey:  strings.TrimSpace(idempotencyKey),
		CreatedAt:       ts,
		UpdatedAt:       ts,
	}
	sess.events = append(sess.events, NewSessionScheduled(academyID, sess.ID, classGroupID, teacherID, sUTC, eUTC, ts))
	return sess, nil
}

// NormalizeTimezone validates an IANA timezone string or falls back to DefaultTimezone when blank.
func NormalizeTimezone(raw string) (string, *time.Location, error) {
	tz := strings.TrimSpace(raw)
	if tz == "" {
		tz = DefaultTimezone
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return "", nil, ErrInvalidTimezone
	}
	return tz, loc, nil
}

// FormatInTimezone renders a UTC instant into a DST-accurate RFC3339 string in the target IANA timezone.
func FormatInTimezone(utcTime time.Time, ianaTZ string) (formatted string, resolvedTZ string, err error) {
	resolvedTZ, loc, err := NormalizeTimezone(ianaTZ)
	if err != nil {
		return "", "", err
	}
	return utcTime.UTC().In(loc).Format(time.RFC3339), resolvedTZ, nil
}

// ValidateAttendanceUpdate enforces that only active (scheduled or live) sessions accept valid per-student attendance statuses.
func (s *Session) ValidateAttendanceUpdate(status AttendanceStatus) error {
	if s.Status == SessionStatusCancelled {
		return ErrSessionCancelled
	}
	if s.Status == SessionStatusCompleted {
		return ErrSessionAlreadyClosed
	}
	switch status {
	case AttendanceScheduled, AttendancePresent, AttendanceAbsent, AttendanceExcused:
		return nil
	default:
		return ErrInvalidAttendanceStatus
	}
}

// MatchesIdempotencyInput reports whether an idempotent retry targets the same ClassGroup and UTC slot.
func (s *Session) MatchesIdempotencyInput(classGroupID uuid.UUID, startsAt, endsAt time.Time) bool {
	return s.ClassGroupID == classGroupID &&
		s.StartsAt.Equal(startsAt.UTC()) &&
		s.EndsAt.Equal(endsAt.UTC())
}

// Start transitions a scheduled Session to live.
func (s *Session) Start(now time.Time) error {
	if s.Status != SessionStatusScheduled {
		return ErrInvalidSessionTransition
	}
	ts := now.UTC()
	s.Status = SessionStatusLive
	s.UpdatedAt = ts
	s.events = append(s.events, NewSessionStarted(s.ID, s.AcademyID, s.ClassGroupID, ts))
	return nil
}

// Complete transitions a live Session to completed.
func (s *Session) Complete(now time.Time) error {
	if s.Status != SessionStatusLive {
		return ErrInvalidSessionTransition
	}
	ts := now.UTC()
	s.Status = SessionStatusCompleted
	s.UpdatedAt = ts
	s.events = append(s.events, NewSessionCompleted(s.ID, s.AcademyID, s.ClassGroupID, ts))
	return nil
}

// Cancel transitions a scheduled or live Session to cancelled.
func (s *Session) Cancel(now time.Time) error {
	if s.Status == SessionStatusCancelled || s.Status == SessionStatusCompleted {
		return ErrSessionAlreadyClosed
	}
	ts := now.UTC()
	s.Status = SessionStatusCancelled
	s.UpdatedAt = ts
	s.events = append(s.events, NewSessionCancelled(s.AcademyID, s.ID, s.ClassGroupID, ts))
	return nil
}

func (s *Session) PullEvents() []event.Event {
	out := s.events
	s.events = nil
	return out
}

// Repository is the persistence port owned by the Teaching Bounded Context.
type Repository interface {
	CreateSessionWithAttendance(ctx context.Context, sess *Session, studentIDs []uuid.UUID) error
	GetSessionByID(ctx context.Context, academyID, sessionID uuid.UUID) (*Session, error)
	GetSessionByIDForUpdate(ctx context.Context, academyID, sessionID uuid.UUID) (*Session, error)
	GetSessionByIdempotencyKey(ctx context.Context, academyID uuid.UUID, key string) (*Session, error)
	ListSessionsByAcademy(ctx context.Context, academyID uuid.UUID) ([]*Session, error)
	ListSessionsByTeacher(ctx context.Context, academyID, teacherID uuid.UUID) ([]*Session, error)
	ListSessionsByStudent(ctx context.Context, academyID, studentID uuid.UUID) ([]*Session, error)
	ListSessionsByParticipant(ctx context.Context, academyID, userID uuid.UUID) ([]*Session, error)
	ListSessionAttendance(ctx context.Context, academyID, sessionID uuid.UUID) ([]AttendanceRecord, error)
	UpdateStudentAttendance(ctx context.Context, academyID, sessionID, studentID, markedBy uuid.UUID, status AttendanceStatus, notes string, markedAt time.Time) error
	UpdateSessionStatus(ctx context.Context, academyID, sessionID uuid.UUID, status SessionStatus, updatedAt time.Time) error
	CancelSession(ctx context.Context, academyID, sessionID uuid.UUID, updatedAt time.Time) error
	GetUserTimezone(ctx context.Context, academyID, userID uuid.UUID) (string, error)
	UpdateUserTimezone(ctx context.Context, academyID, userID uuid.UUID, tz string, updatedAt time.Time) error
}
