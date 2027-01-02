// Package contracts exposes the narrow read-only Facade and event type constants
// for other Bounded Contexts to depend on (ADR-0008).
package contracts

import (
	"context"
	"errors"
)

var (
	ErrClassGroupNotFound = errors.New("class group not found")
	ErrInvalidAcademy     = errors.New("invalid academy details")
	ErrAcademySlugTaken   = errors.New("academy subdomain already taken")
)

const (
	EventAcademyRegistered   = "academy.registered"
	EventAcademyGraceStarted = "academy.subscription.grace_period_started"
	EventAcademySoftLocked   = "academy.subscription.soft_locked"
	EventAcademyReactivated  = "academy.subscription.reactivated"
)

// Facade is the narrow read-only cross-context interface of the Academy Bounded Context.
// Cross-context writes never cross this Facade; they flow via domain events in outbox_events.
type Facade interface {
	GetByID(ctx context.Context, academyID string) (AcademyView, error)
	ResolveSlug(ctx context.Context, slug string) (AcademyView, error)
	GetClassGroupSnapshot(ctx context.Context, academyID, groupID string) (ClassGroupSnapshot, error)
}

type ClassGroupSnapshot struct {
	ID         string   `json:"id"`
	AcademyID  string   `json:"academy_id"`
	Name       string   `json:"name"`
	Subject    string   `json:"subject"`
	TeacherID  string   `json:"teacher_id"`
	Status     string   `json:"status"`
	StudentIDs []string `json:"student_ids"`
}

type AcademyView struct {
	ID                    string `json:"id"`
	Name                  string `json:"name"`
	Slug                  string `json:"slug"`
	Subdomain             string `json:"subdomain"`
	Plan                  string `json:"plan"`
	Status                string `json:"status"`
	DefaultLocale         string `json:"default_locale"`
	Direction             string `json:"direction"`
	AllowSelfRegistration bool   `json:"allow_self_registration"`
}
