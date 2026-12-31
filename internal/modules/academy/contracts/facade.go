// Package contracts exposes the narrow read-only Facade and event type constants
// for other Bounded Contexts to depend on (ADR-0008).
package contracts

import "context"

const (
	EventAcademyRegistered   = "academy.registered"
	EventAcademyGraceStarted = "academy.subscription.grace_period_started"
	EventAcademySoftLocked   = "academy.subscription.soft_locked"
	EventAcademyReactivated  = "academy.subscription.reactivated"
)

// Facade is the public cross-context interface of the Academy Bounded Context.
type Facade interface {
	RegisterAcademy(ctx context.Context, input RegisterAcademyInput) (AcademyView, error)
	GetByID(ctx context.Context, academyID string) (AcademyView, error)
	ResolveSlug(ctx context.Context, slug string) (AcademyView, error)
}

type RegisterAcademyInput struct {
	Name          string
	Slug          string
	DefaultLocale string
}

type AcademyView struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Slug          string `json:"slug"`
	Subdomain     string `json:"subdomain"`
	Plan          string `json:"plan"`
	Status        string `json:"status"`
	DefaultLocale string `json:"default_locale"`
	Direction     string `json:"direction"`
}
