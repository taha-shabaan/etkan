package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/etkan/server/internal/modules/identity/domain"
	"github.com/google/uuid"
)

func TestInvitationLifecycleAndValidation(t *testing.T) {
	t0 := time.Date(2026, 12, 31, 15, 0, 0, 0, time.UTC)
	academyID := uuid.New()
	creatorID := uuid.New()

	inv, err := domain.NewInvitation(academyID, creatorID, "hash_abc", "student", "parent@example.com", 2, t0.Add(24*time.Hour), t0)
	if err != nil {
		t.Fatalf("NewInvitation: %v", err)
	}

	// Wrong Academy rejected.
	if err := inv.CanRedeem(uuid.New(), "parent@example.com", t0.Add(time.Hour)); !errors.Is(err, domain.ErrInvitationAcademyMismatch) {
		t.Fatalf("expected ErrInvitationAcademyMismatch, got %v", err)
	}

	// Wrong email rejected when invitation is locked to an email.
	if err := inv.CanRedeem(academyID, "other@example.com", t0.Add(time.Hour)); !errors.Is(err, domain.ErrInvitationEmailMismatch) {
		t.Fatalf("expected ErrInvitationEmailMismatch, got %v", err)
	}

	// Expired invitation rejected at exact expiry boundary.
	if err := inv.CanRedeem(academyID, "parent@example.com", t0.Add(24*time.Hour)); !errors.Is(err, domain.ErrInvitationExpired) {
		t.Fatalf("expected ErrInvitationExpired at expiry, got %v", err)
	}

	// Valid redemptions up to max_uses (2), then rejected.
	if err := inv.Redeem(academyID, "PARENT@example.com", t0.Add(time.Hour)); err != nil {
		t.Fatalf("first redeem: %v", err)
	}
	if err := inv.Redeem(academyID, "parent@example.com", t0.Add(2*time.Hour)); err != nil {
		t.Fatalf("second redeem: %v", err)
	}
	if err := inv.Redeem(academyID, "parent@example.com", t0.Add(3*time.Hour)); !errors.Is(err, domain.ErrInvitationExhausted) {
		t.Fatalf("expected ErrInvitationExhausted on 3rd use, got %v", err)
	}

	// Revoked invitation rejected.
	inv2, err := domain.NewInvitation(academyID, creatorID, "hash_def", "guardian", "", 5, t0.Add(24*time.Hour), t0)
	if err != nil {
		t.Fatalf("NewInvitation 2: %v", err)
	}
	inv2.Revoke(t0.Add(time.Minute))
	if err := inv2.CanRedeem(academyID, "anyone@example.com", t0.Add(2*time.Minute)); !errors.Is(err, domain.ErrInvitationRevoked) {
		t.Fatalf("expected ErrInvitationRevoked, got %v", err)
	}
}

func TestChildProfileUsernameAndPINValidation(t *testing.T) {
	if _, err := domain.NormalizeChildUsername("ab"); !errors.Is(err, domain.ErrInvalidChildUsername) {
		t.Fatalf("expected ErrInvalidChildUsername for 2-char username, got %v", err)
	}
	if _, err := domain.NormalizeChildUsername("bad user!"); !errors.Is(err, domain.ErrInvalidChildUsername) {
		t.Fatalf("expected ErrInvalidChildUsername for spaces/symbols, got %v", err)
	}
	got, err := domain.NormalizeChildUsername("  Youssef_01  ")
	if err != nil || got != "youssef_01" {
		t.Fatalf("expected normalized youssef_01, got %q err=%v", got, err)
	}

	for _, badPIN := range []string{"123", "1234567", "12ab", "    "} {
		if err := domain.ValidateChildPIN(badPIN); !errors.Is(err, domain.ErrInvalidChildPIN) {
			t.Fatalf("bad PIN %q: expected ErrInvalidChildPIN, got %v", badPIN, err)
		}
	}
	for _, goodPIN := range []string{"1234", "04829", "987654"} {
		if err := domain.ValidateChildPIN(goodPIN); err != nil {
			t.Fatalf("good PIN %q rejected: %v", goodPIN, err)
		}
	}
}
