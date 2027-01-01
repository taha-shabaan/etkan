package domain

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/etkan/server/internal/shared/domain/event"
	"github.com/google/uuid"
)

type ClassGroupStatus string

const (
	ClassGroupStatusActive   ClassGroupStatus = "active"
	ClassGroupStatusArchived ClassGroupStatus = "archived"

	DefaultSubjectCode = "quran"
	MaxClassGroupSize  = 50
)

var (
	ErrInvalidClassGroupName = errors.New("class group name is required")
	ErrInvalidTeacherID      = errors.New("valid teacher id is required")
	ErrInvalidStudentID      = errors.New("valid student id is required")
	ErrInvalidMaxStudents    = errors.New("max_students must be between 1 and 50")
	ErrClassGroupNotFound    = errors.New("class group not found")
	ErrClassGroupArchived    = errors.New("archived class group cannot be reassigned")
	ErrClassGroupFull        = errors.New("class group has reached maximum student capacity")
	ErrSameTeacher           = errors.New("class group is already assigned to this teacher")
	ErrTeacherNotFound       = errors.New("teacher not found in academy")
	ErrTargetTeacherInvalid  = errors.New("target teacher must be an active teacher or owner in this academy")
	ErrStudentNotFound       = errors.New("student not found in academy")
	ErrForbiddenScope        = errors.New("forbidden: resource is outside your assigned scope")
)

// ClassGroup is the Academy-scoped teaching group aggregate (1-on-1 or small group).
type ClassGroup struct {
	ID          uuid.UUID
	AcademyID   uuid.UUID
	Name        string
	SubjectCode string
	TeacherID   uuid.UUID
	MaxStudents int
	Status      ClassGroupStatus
	CreatedAt   time.Time
	UpdatedAt   time.Time
	events      []event.Event
}

// NewClassGroup constructs a validated active ClassGroup.
func NewClassGroup(academyID uuid.UUID, name, subjectCode string, teacherID uuid.UUID, maxStudents int, now time.Time) (*ClassGroup, error) {
	trimmedName := strings.TrimSpace(name)
	if trimmedName == "" {
		return nil, ErrInvalidClassGroupName
	}
	if teacherID == uuid.Nil {
		return nil, ErrInvalidTeacherID
	}
	if maxStudents < 1 || maxStudents > MaxClassGroupSize {
		return nil, ErrInvalidMaxStudents
	}
	subject := strings.ToLower(strings.TrimSpace(subjectCode))
	if subject == "" {
		subject = DefaultSubjectCode
	}
	ts := now.UTC()
	return &ClassGroup{
		ID:          uuid.Must(uuid.NewV7()),
		AcademyID:   academyID,
		Name:        trimmedName,
		SubjectCode: subject,
		TeacherID:   teacherID,
		MaxStudents: maxStudents,
		Status:      ClassGroupStatusActive,
		CreatedAt:   ts,
		UpdatedAt:   ts,
	}, nil
}

// CanEnroll enforces status and capacity invariants before enrolling another active student.
func (cg *ClassGroup) CanEnroll(activeCount int) error {
	if cg.Status != ClassGroupStatusActive {
		return ErrClassGroupArchived
	}
	if activeCount >= cg.MaxStudents {
		return ErrClassGroupFull
	}
	return nil
}

// ReassignTeacher transfers ownership of an active ClassGroup while producing an immutable audit record.
func (cg *ClassGroup) ReassignTeacher(newTeacherID, actorID uuid.UUID, reason string, now time.Time) (ClassGroupReassignment, error) {
	if cg.Status != ClassGroupStatusActive {
		return ClassGroupReassignment{}, ErrClassGroupArchived
	}
	if newTeacherID == uuid.Nil {
		return ClassGroupReassignment{}, ErrInvalidTeacherID
	}
	if newTeacherID == cg.TeacherID {
		return ClassGroupReassignment{}, ErrSameTeacher
	}
	ts := now.UTC()
	trimmedReason := strings.TrimSpace(reason)
	prev := cg.TeacherID
	cg.TeacherID = newTeacherID
	cg.UpdatedAt = ts

	rec := ClassGroupReassignment{
		ID:                uuid.Must(uuid.NewV7()),
		AcademyID:         cg.AcademyID,
		ClassGroupID:      cg.ID,
		PreviousTeacherID: prev,
		NewTeacherID:      newTeacherID,
		ReassignedBy:      actorID,
		Reason:            trimmedReason,
		ReassignedAt:      ts,
	}
	cg.events = append(cg.events, NewClassGroupTeacherReassigned(cg.AcademyID, cg.ID, prev, newTeacherID, actorID, trimmedReason, ts))
	return rec, nil
}

// PullEvents returns and clears uncommitted domain events raised by this aggregate.
func (cg *ClassGroup) PullEvents() []event.Event {
	out := cg.events
	cg.events = nil
	return out
}

// ClassGroupReassignment captures an immutable ownership transfer for historical traceability.
type ClassGroupReassignment struct {
	ID                uuid.UUID
	AcademyID         uuid.UUID
	ClassGroupID      uuid.UUID
	PreviousTeacherID uuid.UUID
	NewTeacherID      uuid.UUID
	ReassignedBy      uuid.UUID
	Reason            string
	ReassignedAt      time.Time
}

// TeacherSummary projects a Teacher inside an Academy roster.
type TeacherSummary struct {
	UserID                uuid.UUID
	FirstName             string
	LastName              string
	Email                 string
	Status                string
	ActiveClassGroupCount int
	JoinedAt              time.Time
}

// StudentSummary projects a Student inside an Academy or Teacher-isolated roster.
type StudentSummary struct {
	UserID    uuid.UUID
	FirstName string
	LastName  string
	Email     string
	Username  string
	IsChild   bool
	Status    string
	JoinedAt  time.Time
}

// RosterRepository is the persistence port for ClassGroups, teacher isolation queries,
// reassignment audit logs, and history-preserving teacher deactivation.
type RosterRepository interface {
	CreateClassGroup(ctx context.Context, cg *ClassGroup) error
	GetClassGroupByID(ctx context.Context, academyID, groupID uuid.UUID) (*ClassGroup, error)
	GetClassGroupForUpdate(ctx context.Context, academyID, groupID uuid.UUID) (*ClassGroup, error)
	ListClassGroupsByAcademy(ctx context.Context, academyID uuid.UUID) ([]*ClassGroup, error)
	ListClassGroupsByTeacher(ctx context.Context, academyID, teacherID uuid.UUID) ([]*ClassGroup, error)
	ListActiveClassGroupsByTeacher(ctx context.Context, academyID, teacherID uuid.UUID) ([]*ClassGroup, error)
	UpdateClassGroupTeacher(ctx context.Context, academyID, groupID, newTeacherID uuid.UUID, updatedAt time.Time) error
	RecordReassignment(ctx context.Context, rec ClassGroupReassignment) error
	ListReassignments(ctx context.Context, academyID, groupID uuid.UUID) ([]ClassGroupReassignment, error)
	EnrollStudent(ctx context.Context, academyID, groupID, studentID uuid.UUID, enrolledAt time.Time) error
	CountActiveStudentsInGroup(ctx context.Context, academyID, groupID uuid.UUID) (int, error)
	IsStudentEnrolledInGroup(ctx context.Context, academyID, groupID, studentID uuid.UUID) (bool, error)
	ListGroupStudentIDs(ctx context.Context, academyID, groupID uuid.UUID) ([]uuid.UUID, error)
	IsStudentAssignedToTeacher(ctx context.Context, academyID, teacherID, studentID uuid.UUID) (bool, error)
	ListTeachers(ctx context.Context, academyID uuid.UUID) ([]TeacherSummary, error)
	GetTeacherByID(ctx context.Context, academyID, teacherID uuid.UUID) (TeacherSummary, error)
	IsActiveMemberWithAnyRole(ctx context.Context, academyID, userID uuid.UUID, roleCodes []string) (bool, error)
	IsActiveOwner(ctx context.Context, academyID, userID uuid.UUID) (bool, error)
	CountActiveOwners(ctx context.Context, academyID uuid.UUID) (int, error)
	DisableMembership(ctx context.Context, academyID, userID uuid.UUID) error
	ListAllStudents(ctx context.Context, academyID uuid.UUID) ([]StudentSummary, error)
	ListTeacherStudents(ctx context.Context, academyID, teacherID uuid.UUID) ([]StudentSummary, error)
	GetStudentByID(ctx context.Context, academyID, studentID uuid.UUID) (StudentSummary, error)
}
