package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/etkan/server/internal/modules/academy/domain"
)

func TestAcademyAggregateLifecycleInvariants(t *testing.T) {
	t0 := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)

	a, err := domain.NewAcademy("Al-Noor Academy", "AlNoor", "", t0)
	if err != nil {
		t.Fatalf("NewAcademy: %v", err)
	}
	if a.Slug != "alnoor" || a.DefaultLocale != "ar" || a.DefaultLocale.Direction() != "rtl" {
		t.Fatalf("unexpected defaults: slug=%s locale=%s", a.Slug, a.DefaultLocale)
	}
	if err := a.EnsureWritable(); err != nil {
		t.Fatalf("active academy should be writable: %v", err)
	}
	evts := a.PullEvents()
	if len(evts) != 1 || evts[0].EventType() != domain.EventTypeAcademyRegistered {
		t.Fatalf("expected 1 AcademyRegistered event, got %d", len(evts))
	}

	// Entering 7-day Grace Period keeps academy writable.
	if err := a.EnterGracePeriod(t0); err != nil {
		t.Fatalf("EnterGracePeriod: %v", err)
	}
	if a.Status != domain.StatusGracePeriod {
		t.Fatalf("expected grace_period, got %s", a.Status)
	}
	if err := a.EnsureWritable(); err != nil {
		t.Fatalf("academy in grace period should still be writable: %v", err)
	}

	// Cannot enforce Read-Only Soft-Lock before 7 days elapse.
	if err := a.EnforceSoftLock(t0.Add(6 * 24 * time.Hour)); !errors.Is(err, domain.ErrGracePeriodNotEnded) {
		t.Fatalf("expected ErrGracePeriodNotEnded at day 6, got %v", err)
	}

	// After 7 days, Read-Only Soft-Lock engages and blocks mutations.
	if err := a.EnforceSoftLock(t0.Add(7 * 24 * time.Hour)); err != nil {
		t.Fatalf("EnforceSoftLock at day 7: %v", err)
	}
	if a.Status != domain.StatusReadOnlyLock {
		t.Fatalf("expected read_only_lock, got %s", a.Status)
	}
	if err := a.EnsureWritable(); !errors.Is(err, domain.ErrReadOnlySoftLock) {
		t.Fatalf("expected ErrReadOnlySoftLock, got %v", err)
	}

	// Renewal reactivates full write access.
	a.Reactivate(t0.Add(8 * 24 * time.Hour))
	if a.Status != domain.StatusActive || a.GraceEndsAt != nil {
		t.Fatalf("expected active with cleared GraceEndsAt, got %s / %v", a.Status, a.GraceEndsAt)
	}
	if err := a.EnsureWritable(); err != nil {
		t.Fatalf("reactivated academy should be writable: %v", err)
	}
}

func TestNewAcademyInputAndBoundaryEdgeCases(t *testing.T) {
	t0 := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name           string
		academyName    string
		slug           string
		locale         string
		wantErr        error
		wantSlug       domain.Slug
		wantLocale     domain.Locale
		wantDirection  string
	}{
		{
			name:        "whitespace-only name rejected",
			academyName: "   \t\n ",
			slug:        "alnoor",
			wantErr:     domain.ErrInvalidName,
		},
		{
			name:        "slug shorter than 3 chars rejected",
			academyName: "Al-Noor",
			slug:        "ab",
			wantErr:     domain.ErrInvalidSlug,
		},
		{
			name:          "slug exactly 3 chars accepted",
			academyName:   "Al-Noor",
			slug:          "abc",
			wantSlug:      "abc",
			wantLocale:    "ar",
			wantDirection: "rtl",
		},
		{
			name:          "slug exactly 48 chars accepted",
			academyName:   "Al-Noor",
			slug:          strings.Repeat("a", 48),
			wantSlug:      domain.Slug(strings.Repeat("a", 48)),
			wantLocale:    "ar",
			wantDirection: "rtl",
		},
		{
			name:        "slug 49 chars rejected",
			academyName: "Al-Noor",
			slug:        strings.Repeat("a", 49),
			wantErr:     domain.ErrInvalidSlug,
		},
		{
			name:        "leading hyphen rejected",
			academyName: "Al-Noor",
			slug:        "-alnoor",
			wantErr:     domain.ErrInvalidSlug,
		},
		{
			name:        "trailing hyphen rejected",
			academyName: "Al-Noor",
			slug:        "alnoor-",
			wantErr:     domain.ErrInvalidSlug,
		},
		{
			name:        "underscore in slug rejected",
			academyName: "Al-Noor",
			slug:        "al_noor",
			wantErr:     domain.ErrInvalidSlug,
		},
		{
			name:        "unicode arabic slug rejected",
			academyName: "أكاديمية النور",
			slug:        "النور",
			wantErr:     domain.ErrInvalidSlug,
		},
		{
			name:          "uppercase and surrounding whitespace normalized",
			academyName:   "  Al-Noor Academy  ",
			slug:          "  Al-Noor-1  ",
			locale:        " EN ",
			wantSlug:      "al-noor-1",
			wantLocale:    "en",
			wantDirection: "ltr",
		},
		{
			name:        "unsupported locale rejected",
			academyName: "Al-Noor",
			slug:        "alnoor",
			locale:      "fr",
			wantErr:     domain.ErrInvalidLocale,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a, err := domain.NewAcademy(tc.academyName, tc.slug, tc.locale, t0)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("expected error %v, got %v", tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if a.Slug != tc.wantSlug || a.DefaultLocale != tc.wantLocale || a.DefaultLocale.Direction() != tc.wantDirection {
				t.Fatalf("got slug=%q locale=%q dir=%q, want %q %q %q",
					a.Slug, a.DefaultLocale, a.DefaultLocale.Direction(),
					tc.wantSlug, tc.wantLocale, tc.wantDirection)
			}
		})
	}

	for _, reserved := range []string{"www", "admin", "api", "auth", "app", "mail", "static", "assets", "cdn"} {
		if _, err := domain.NewAcademy("Test", reserved, "ar", t0); !errors.Is(err, domain.ErrReservedSlug) {
			t.Fatalf("reserved slug %q: expected ErrReservedSlug, got %v", reserved, err)
		}
	}
}

func TestAcademyLifecycleEdgeCases(t *testing.T) {
	t0 := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	expectedGraceEnd := time.Date(2027, 1, 7, 12, 0, 0, 0, time.UTC) // Independent 7-day spec literal

	a, err := domain.NewAcademy("Huda Academy", "huda-academy", "ar", t0)
	if err != nil {
		t.Fatalf("NewAcademy: %v", err)
	}
	_ = a.PullEvents()

	// Illegal transition: cannot soft-lock an active Academy directly.
	if err := a.EnforceSoftLock(expectedGraceEnd); !errors.Is(err, domain.ErrGracePeriodNotActive) {
		t.Fatalf("expected ErrGracePeriodNotActive on active academy, got %v", err)
	}

	// Entering Grace Period sets exact 7-day deadline and emits 1 event.
	if err := a.EnterGracePeriod(t0); err != nil {
		t.Fatalf("EnterGracePeriod: %v", err)
	}
	if a.GraceEndsAt == nil || !a.GraceEndsAt.Equal(expectedGraceEnd) {
		t.Fatalf("expected GraceEndsAt=%s, got %v", expectedGraceEnd, a.GraceEndsAt)
	}
	if evts := a.PullEvents(); len(evts) != 1 {
		t.Fatalf("expected 1 grace started event, got %d", len(evts))
	}

	// Idempotency: calling EnterGracePeriod again 2 days later must NOT extend deadline or emit duplicate event.
	if err := a.EnterGracePeriod(t0.Add(48 * time.Hour)); err != nil {
		t.Fatalf("second EnterGracePeriod: %v", err)
	}
	if !a.GraceEndsAt.Equal(expectedGraceEnd) {
		t.Fatalf("second EnterGracePeriod mutated deadline to %v", a.GraceEndsAt)
	}
	if evts := a.PullEvents(); len(evts) != 0 {
		t.Fatalf("expected 0 duplicate events on repeat EnterGracePeriod, got %d", len(evts))
	}

	// Boundary: 1 nanosecond before 7-day deadline must still reject soft-lock.
	if err := a.EnforceSoftLock(expectedGraceEnd.Add(-time.Nanosecond)); !errors.Is(err, domain.ErrGracePeriodNotEnded) {
		t.Fatalf("expected ErrGracePeriodNotEnded 1ns before deadline, got %v", err)
	}

	// Exact boundary: at 2027-01-07T12:00:00Z soft-lock succeeds and repeat call is idempotent.
	if err := a.EnforceSoftLock(expectedGraceEnd); err != nil {
		t.Fatalf("EnforceSoftLock at exact boundary: %v", err)
	}
	if evts := a.PullEvents(); len(evts) != 1 {
		t.Fatalf("expected 1 soft locked event, got %d", len(evts))
	}
	if err := a.EnforceSoftLock(expectedGraceEnd.Add(time.Hour)); err != nil {
		t.Fatalf("repeat EnforceSoftLock should be idempotent, got %v", err)
	}
	if evts := a.PullEvents(); len(evts) != 0 {
		t.Fatalf("expected 0 duplicate events on repeat EnforceSoftLock, got %d", len(evts))
	}

	// Suspended Academy must block mutating operations via EnsureWritable.
	a.Status = domain.StatusSuspended
	if err := a.EnsureWritable(); !errors.Is(err, domain.ErrAcademySuspended) {
		t.Fatalf("expected ErrAcademySuspended when suspended, got %v", err)
	}
}
