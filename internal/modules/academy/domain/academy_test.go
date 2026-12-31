package domain_test

import (
	"errors"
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
