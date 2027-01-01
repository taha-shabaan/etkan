package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/etkan/server/internal/modules/communication/domain"
	"github.com/google/uuid"
)

func TestCanInitiateDirectMessage_ChildSafetyPolicy(t *testing.T) {
	// Student-to-Student DM MUST be blocked.
	if err := domain.ValidateDirectMessagePair([]string{"student"}, []string{"student"}); !errors.Is(err, domain.ErrStudentToStudentDMForbidden) {
		t.Fatalf("expected ErrStudentToStudentDMForbidden for student->student, got %v", err)
	}
	// Teacher <-> Student allowed.
	if err := domain.ValidateDirectMessagePair([]string{"teacher"}, []string{"student"}); err != nil {
		t.Fatalf("expected teacher->student allowed, got %v", err)
	}
	if err := domain.ValidateDirectMessagePair([]string{"student"}, []string{"teacher"}); err != nil {
		t.Fatalf("expected student->teacher allowed, got %v", err)
	}
	// Dual-role (teacher + student) <-> student allowed.
	if err := domain.ValidateDirectMessagePair([]string{"teacher", "student"}, []string{"student"}); err != nil {
		t.Fatalf("expected teacher+student->student allowed, got %v", err)
	}
	// Guardian <-> Teacher allowed.
	if err := domain.ValidateDirectMessagePair([]string{"guardian"}, []string{"teacher"}); err != nil {
		t.Fatalf("expected guardian->teacher allowed, got %v", err)
	}
}

func TestDirectKey_CanonicalOrder(t *testing.T) {
	a := uuid.MustParse("01950000-0000-7000-8000-000000000001")
	b := uuid.MustParse("01950000-0000-7000-8000-000000000002")
	k1, err := domain.DirectKey(a, b)
	if err != nil {
		t.Fatalf("direct key ab: %v", err)
	}
	k2, err := domain.DirectKey(b, a)
	if err != nil {
		t.Fatalf("direct key ba: %v", err)
	}
	if k1 != k2 || k1 != a.String()+":"+b.String() {
		t.Fatalf("expected symmetric canonical key, got %q vs %q", k1, k2)
	}
	if _, err := domain.DirectKey(a, a); !errors.Is(err, domain.ErrSelfDirectMessage) {
		t.Fatalf("expected ErrSelfDirectMessage, got %v", err)
	}
}

func TestValidateAttachment_TypesAndSizeLimits(t *testing.T) {
	if err := domain.ValidateAttachment(domain.MessageTypeVoiceNote, "audio/webm", 1024, 30); err != nil {
		t.Fatalf("expected valid voice note, got %v", err)
	}
	if err := domain.ValidateAttachment(domain.MessageTypeImage, "image/png", 2048, 0); err != nil {
		t.Fatalf("expected valid png image, got %v", err)
	}
	if err := domain.ValidateAttachment(domain.MessageTypeFile, "application/pdf", 4096, 0); err != nil {
		t.Fatalf("expected valid pdf file, got %v", err)
	}
	if err := domain.ValidateAttachment(domain.MessageTypeVoiceNote, "text/html", 100, 5); !errors.Is(err, domain.ErrUnsupportedAttachmentType) {
		t.Fatalf("expected ErrUnsupportedAttachmentType for html voice note, got %v", err)
	}
	if err := domain.ValidateAttachment(domain.MessageTypeFile, "application/pdf", 10485761, 0); !errors.Is(err, domain.ErrAttachmentTooLarge) {
		t.Fatalf("expected ErrAttachmentTooLarge, got %v", err)
	}
	if err := domain.ValidateAttachment(domain.MessageTypeFile, "application/pdf", 0, 0); !errors.Is(err, domain.ErrEmptyMessage) {
		t.Fatalf("expected ErrEmptyMessage for 0-byte upload, got %v", err)
	}
	if _, err := domain.ValidateTextBody("   "); !errors.Is(err, domain.ErrEmptyMessage) {
		t.Fatalf("expected ErrEmptyMessage for blank text, got %v", err)
	}
	if _, err := domain.ValidateTextBody(strings.Repeat("a", 4001)); !errors.Is(err, domain.ErrMessageTooLong) {
		t.Fatalf("expected ErrMessageTooLong, got %v", err)
	}
}
