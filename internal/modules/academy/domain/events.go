package domain

import (
	"time"

	"github.com/etkan/server/internal/shared/domain/event"
	"github.com/google/uuid"
)

const (
	EventTypeAcademyRegistered   = "academy.registered"
	EventTypeAcademyGraceStarted = "academy.subscription.grace_period_started"
	EventTypeAcademySoftLocked   = "academy.subscription.soft_locked"
	EventTypeAcademyReactivated  = "academy.subscription.reactivated"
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
