package domain

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	SubjectQuran  = "quran"
	SubjectArabic = "arabic"

	AssignmentAssigned  = "assigned"
	AssignmentSubmitted = "submitted"
	AssignmentCompleted = "completed"
	AssignmentCancelled = "cancelled"

	TrackStatusActive   = "active"
	TrackStatusArchived = "archived"
)

var (
	ErrUnknownSubject        = errors.New("unknown or unsupported subject code")
	ErrInvalidTrackTitle     = errors.New("curriculum track title is required")
	ErrInvalidAssignment     = errors.New("assignment title and valid student are required")
	ErrInvalidEvaluation     = errors.New("evaluation rating must be between 1 and 5")
	ErrInvalidVoiceNoteRef   = errors.New("voice note reference must be a relative path or http(s) URL")
	ErrInvalidExtensionData  = errors.New("invalid subject extension payload")
	ErrInvalidQuranRange     = errors.New("invalid Quran Surah/Ayah range")
	ErrInvalidQuranTrackMode = errors.New("invalid Quran track mode")
	ErrInvalidArabicLog      = errors.New("arabic progress log requires level, unit, and lesson")
	ErrInvalidSkillScore     = errors.New("arabic skill score must be between 0 and 100")
	ErrInvalidVocabItem      = errors.New("arabic vocabulary item requires word and meaning")
	ErrForbiddenCurriculum   = errors.New("forbidden: you do not have access to this curriculum resource")
	ErrStudentNotFound       = errors.New("student is not an active member of this academy")
	ErrTrackNotFound         = errors.New("curriculum track not found")
	ErrAssignmentNotFound    = errors.New("curriculum assignment not found")
)

type Subject struct {
	Code      string    `json:"code"`
	NameAR    string    `json:"name_ar"`
	NameEN    string    `json:"name_en"`
	IsActive  bool      `json:"is_active"`
	SortOrder int       `json:"sort_order"`
	CreatedAt time.Time `json:"created_at"`
}

type Track struct {
	ID          uuid.UUID `json:"id"`
	AcademyID   uuid.UUID `json:"academy_id"`
	SubjectCode string    `json:"subject_code"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	TrackKind   string    `json:"track_kind"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Assignment struct {
	ID           uuid.UUID  `json:"id"`
	AcademyID    uuid.UUID  `json:"academy_id"`
	SubjectCode  string     `json:"subject_code"`
	TrackID      *uuid.UUID `json:"track_id,omitempty"`
	ClassGroupID *uuid.UUID `json:"class_group_id,omitempty"`
	StudentID    uuid.UUID  `json:"student_id"`
	TeacherID    uuid.UUID  `json:"teacher_id"`
	Title        string     `json:"title"`
	Instructions string     `json:"instructions"`
	DueAt        *time.Time `json:"due_at,omitempty"`
	Status       string     `json:"status"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// ProgressLog is the subject-agnostic Core LMS progress entry.
// Subject-specific fields live exclusively in ExtensionPayload (persisted in pluggable extension tables).
type ProgressLog struct {
	ID               uuid.UUID       `json:"id"`
	AcademyID        uuid.UUID       `json:"academy_id"`
	SubjectCode      string          `json:"subject_code"`
	TrackID          *uuid.UUID      `json:"track_id,omitempty"`
	ClassGroupID     *uuid.UUID      `json:"class_group_id,omitempty"`
	SessionID        *uuid.UUID      `json:"session_id,omitempty"`
	AssignmentID     *uuid.UUID      `json:"assignment_id,omitempty"`
	StudentID        uuid.UUID       `json:"student_id"`
	TeacherID        uuid.UUID       `json:"teacher_id"`
	EvaluationRating *int            `json:"evaluation_rating,omitempty"`
	Notes            string          `json:"notes"`
	VoiceNoteRef     string          `json:"voice_note_ref,omitempty"`
	LoggedAt         time.Time       `json:"logged_at"`
	CreatedAt        time.Time       `json:"created_at"`
	Extension        json.RawMessage `json:"extension,omitempty"`
}

func NormalizeSubjectCode(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

func ValidateEvaluationRating(rating *int) error {
	if rating == nil {
		return nil
	}
	if *rating < 1 || *rating > 5 {
		return ErrInvalidEvaluation
	}
	return nil
}

func ValidateVoiceNoteRef(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") ||
		(strings.HasPrefix(trimmed, "/") && !strings.HasPrefix(trimmed, "//")) {
		return trimmed, nil
	}
	return "", ErrInvalidVoiceNoteRef
}

type ProgressLogFilter struct {
	AcademyID   uuid.UUID
	StudentIDs  []uuid.UUID // empty = no student filter (used only for view_all)
	TeacherID   *uuid.UUID  // non-nil = restrict to logs authored by this teacher
	SubjectCode string
	Limit       int32
}

type AssignmentFilter struct {
	AcademyID   uuid.UUID
	StudentIDs  []uuid.UUID
	TeacherID   *uuid.UUID
	SubjectCode string
	Limit       int32
}

type Repository interface {
	ListSubjects(ctx context.Context) ([]Subject, error)
	CreateTrack(ctx context.Context, track *Track) error
	ListTracks(ctx context.Context, academyID uuid.UUID, subjectCode string) ([]Track, error)
	CreateAssignment(ctx context.Context, a *Assignment) error
	ListAssignments(ctx context.Context, filter AssignmentFilter) ([]Assignment, error)
	CreateProgressLog(ctx context.Context, log *ProgressLog) error
	ListProgressLogs(ctx context.Context, filter ProgressLogFilter) ([]ProgressLog, error)
	SaveQuranExtension(ctx context.Context, academyID, progressLogID uuid.UUID, payload QuranRecitationPayload) error
	SaveArabicExtension(ctx context.Context, academyID, progressLogID uuid.UUID, payload ArabicProgressPayload) error
}
