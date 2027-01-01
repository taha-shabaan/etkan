package domain

import (
	"time"

	"github.com/etkan/server/internal/shared/domain/event"
	"github.com/google/uuid"
)

const (
	EventTypeAcademyRegistered           = "academy.registered"
	EventTypeAcademyGraceStarted         = "academy.subscription.grace_period_started"
	EventTypeAcademySoftLocked           = "academy.subscription.soft_locked"
	EventTypeAcademyReactivated          = "academy.subscription.reactivated"
	EventTypeTeacherDeactivated          = "academy.teacher.deactivated"
	EventTypeClassGroupTeacherReassigned = "academy.class_group.teacher_reassigned"
)

type AcademyRegistered struct {
	event.Base
	Name          string `json:"name"`
	Slug          string `json:"slug"`
	DefaultLocale string `json:"default_locale"`
}

func NewAcademyRegistered(academyID uuid.UUID, name, slug, locale string, now time.Time) AcademyRegistered {
	base := event.NewBase(EventTypeAcademyRegistered, academyID, academyID)
	base.Timestamp = now.UTC()
	return AcademyRegistered{
		Base:          base,
		Name:          name,
		Slug:          slug,
		DefaultLocale: locale,
	}
}

type AcademyGraceStarted struct {
	event.Base
	GraceEndsAt time.Time `json:"grace_ends_at"`
}

func NewAcademyGraceStarted(academyID uuid.UUID, endsAt, now time.Time) AcademyGraceStarted {
	base := event.NewBase(EventTypeAcademyGraceStarted, academyID, academyID)
	base.Timestamp = now.UTC()
	return AcademyGraceStarted{
		Base:        base,
		GraceEndsAt: endsAt.UTC(),
	}
}

type AcademySoftLocked struct {
	event.Base
}

func NewAcademySoftLocked(academyID uuid.UUID, now time.Time) AcademySoftLocked {
	base := event.NewBase(EventTypeAcademySoftLocked, academyID, academyID)
	base.Timestamp = now.UTC()
	return AcademySoftLocked{Base: base}
}

type AcademyReactivated struct {
	event.Base
}

func NewAcademyReactivated(academyID uuid.UUID, now time.Time) AcademyReactivated {
	base := event.NewBase(EventTypeAcademyReactivated, academyID, academyID)
	base.Timestamp = now.UTC()
	return AcademyReactivated{Base: base}
}

type TeacherDeactivated struct {
	event.Base
	TeacherID        uuid.UUID `json:"teacher_id"`
	DeactivatedBy    uuid.UUID `json:"deactivated_by"`
	ActiveGroupCount int       `json:"active_group_count"`
}

func NewTeacherDeactivated(academyID, teacherID, actorID uuid.UUID, activeGroupCount int, now time.Time) TeacherDeactivated {
	base := event.NewBase(EventTypeTeacherDeactivated, academyID, teacherID)
	base.Timestamp = now.UTC()
	return TeacherDeactivated{
		Base:             base,
		TeacherID:        teacherID,
		DeactivatedBy:    actorID,
		ActiveGroupCount: activeGroupCount,
	}
}

type ClassGroupTeacherReassigned struct {
	event.Base
	ClassGroupID      uuid.UUID `json:"class_group_id"`
	PreviousTeacherID uuid.UUID `json:"previous_teacher_id"`
	NewTeacherID      uuid.UUID `json:"new_teacher_id"`
	ReassignedBy      uuid.UUID `json:"reassigned_by"`
	Reason            string    `json:"reason"`
}

func NewClassGroupTeacherReassigned(academyID, classGroupID, previousTeacherID, newTeacherID, actorID uuid.UUID, reason string, now time.Time) ClassGroupTeacherReassigned {
	base := event.NewBase(EventTypeClassGroupTeacherReassigned, academyID, classGroupID)
	base.Timestamp = now.UTC()
	return ClassGroupTeacherReassigned{
		Base:              base,
		ClassGroupID:      classGroupID,
		PreviousTeacherID: previousTeacherID,
		NewTeacherID:      newTeacherID,
		ReassignedBy:      actorID,
		Reason:            reason,
	}
}
