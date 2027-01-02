// Package domain holds the pure Academy Bounded Context model with zero infrastructure imports.
package domain

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/etkan/server/internal/shared/domain/event"
	"github.com/google/uuid"
)

const GracePeriodDuration = 7 * 24 * time.Hour

// Status represents the Academy operational & billing lifecycle.
type Status string

const (
	StatusActive       Status = "active"
	StatusGracePeriod  Status = "grace_period"
	StatusReadOnlyLock Status = "read_only_lock"
	StatusSuspended    Status = "suspended"
)

var (
	ErrInvalidSlug          = errors.New("invalid academy slug")
	ErrReservedSlug         = errors.New("academy slug is reserved")
	ErrSlugTaken            = errors.New("academy slug is already taken")
	ErrNotFound             = errors.New("academy not found")
	ErrInvalidName          = errors.New("academy name is required")
	ErrInvalidLocale        = errors.New("unsupported academy locale")
	ErrReadOnlySoftLock     = errors.New("academy is in read-only soft-lock")
	ErrAcademySuspended     = errors.New("academy is suspended")
	ErrGracePeriodNotActive = errors.New("academy is not in grace period")
	ErrGracePeriodNotEnded  = errors.New("grace period has not elapsed yet")

	slugPattern       = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{1,46}[a-z0-9])$`)
	reservedSubdomain = map[string]struct{}{
		"www":    {},
		"admin":  {},
		"api":    {},
		"auth":   {},
		"app":    {},
		"mail":   {},
		"static": {},
		"assets": {},
		"cdn":    {},
	}
)

// Slug is a validated, lowercase Academy subdomain identifier (Value Object).
type Slug string

func NewSlug(raw string) (Slug, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if !slugPattern.MatchString(s) {
		return "", ErrInvalidSlug
	}
	if _, reserved := reservedSubdomain[s]; reserved {
		return "", ErrReservedSlug
	}
	return Slug(s), nil
}

func (s Slug) String() string { return string(s) }

// Locale is a supported Academy default locale ("ar" or "en") (Value Object).
type Locale string

func NewLocale(raw string) (Locale, error) {
	loc := strings.ToLower(strings.TrimSpace(raw))
	if loc == "" {
		return Locale("ar"), nil
	}
	if loc != "ar" && loc != "en" {
		return "", ErrInvalidLocale
	}
	return Locale(loc), nil
}

func (l Locale) String() string { return string(l) }

func (l Locale) Direction() string {
	return DirectionForLocale(string(l))
}

// DirectionForLocale returns HTML text direction for any locale string.
func DirectionForLocale(loc string) string {
	if strings.EqualFold(strings.TrimSpace(loc), "en") {
		return "ltr"
	}
	return "rtl"
}

// Academy is the Aggregate Root for the Academy Bounded Context (ADR-0001, ADR-0008).
type Academy struct {
	ID                    uuid.UUID
	Name                  string
	Slug                  Slug
	Plan                  string
	Status                Status
	DefaultLocale         Locale
	AllowSelfRegistration bool
	GraceEndsAt           *time.Time
	CreatedAt             time.Time
	UpdatedAt             time.Time
	uncommittedEvts       []event.Event
}

// NewAcademy constructs a valid Academy Aggregate and records AcademyRegistered.
func NewAcademy(name, rawSlug, rawLocale string, now time.Time) (*Academy, error) {
	trimmedName := strings.TrimSpace(name)
	if trimmedName == "" {
		return nil, ErrInvalidName
	}

	slug, err := NewSlug(rawSlug)
	if err != nil {
		return nil, err
	}

	loc, err := NewLocale(rawLocale)
	if err != nil {
		return nil, err
	}

	id := uuid.Must(uuid.NewV7())
	ts := now.UTC()
	a := &Academy{
		ID:                    id,
		Name:                  trimmedName,
		Slug:                  slug,
		Plan:                  "free_solo",
		Status:                StatusActive,
		DefaultLocale:         loc,
		AllowSelfRegistration: true,
		CreatedAt:             ts,
		UpdatedAt:             ts,
	}
	a.record(NewAcademyRegistered(id, trimmedName, slug.String(), loc.String(), ts))
	return a, nil
}

// SetSelfRegistration enables or disables public Student/Guardian self-registration on the Academy subdomain.
func (a *Academy) SetSelfRegistration(allowed bool, now time.Time) {
	a.AllowSelfRegistration = allowed
	a.UpdatedAt = now.UTC()
}

// EnterGracePeriod starts the 7-day Grace Period following a missed/expired SaaS Subscription renewal.
func (a *Academy) EnterGracePeriod(now time.Time) error {
	if a.Status == StatusGracePeriod || a.Status == StatusReadOnlyLock {
		return nil
	}
	ts := now.UTC()
	endsAt := ts.Add(GracePeriodDuration)
	a.Status = StatusGracePeriod
	a.GraceEndsAt = &endsAt
	a.UpdatedAt = ts
	a.record(NewAcademyGraceStarted(a.ID, endsAt, ts))
	return nil
}

// EnforceSoftLock transitions the Academy from grace_period to read_only_lock once 7 days elapse.
func (a *Academy) EnforceSoftLock(now time.Time) error {
	if a.Status == StatusReadOnlyLock {
		return nil
	}
	if a.Status != StatusGracePeriod || a.GraceEndsAt == nil {
		return ErrGracePeriodNotActive
	}
	ts := now.UTC()
	if ts.Before(*a.GraceEndsAt) {
		return ErrGracePeriodNotEnded
	}
	a.Status = StatusReadOnlyLock
	a.UpdatedAt = ts
	a.record(NewAcademySoftLocked(a.ID, ts))
	return nil
}

// Reactivate restores full write access after a SaaS Subscription renewal.
func (a *Academy) Reactivate(now time.Time) {
	ts := now.UTC()
	a.Status = StatusActive
	a.GraceEndsAt = nil
	a.UpdatedAt = ts
	a.record(NewAcademyReactivated(a.ID, ts))
}

// EnsureWritable guards mutating operations against Read-Only Soft-Lock and Suspension.
func (a *Academy) EnsureWritable() error {
	switch a.Status {
	case StatusReadOnlyLock:
		return ErrReadOnlySoftLock
	case StatusSuspended:
		return ErrAcademySuspended
	default:
		return nil
	}
}

// PullEvents returns and clears uncommitted domain events raised by this Aggregate.
func (a *Academy) PullEvents() []event.Event {
	evts := a.uncommittedEvts
	a.uncommittedEvts = nil
	return evts
}

func (a *Academy) record(evt event.Event) {
	a.uncommittedEvts = append(a.uncommittedEvts, evt)
}

// Repository is the persistence port owned by the Academy domain.
type Repository interface {
	Create(ctx context.Context, a *Academy) error
	Save(ctx context.Context, a *Academy) error
	GetByID(ctx context.Context, id uuid.UUID) (*Academy, error)
	GetBySlug(ctx context.Context, slug Slug) (*Academy, error)
}
