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

// Facade is the narrow read-only cross-context interface of the Academy Bounded Context.
// Cross-context writes never cross this Facade; they flow via domain events in outbox_events.
type Facade interface {
	GetByID(ctx context.Context, academyID string) (AcademyView, error)
	ResolveSlug(ctx context.Context, slug string) (AcademyView, error)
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
