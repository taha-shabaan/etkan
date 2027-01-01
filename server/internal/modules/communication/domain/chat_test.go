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
	// Case-insensitive and whitespace-padded student roles MUST still be blocked.
	if err := domain.ValidateDirectMessagePair([]string{" Student "}, []string{"STUDENT"}); !errors.Is(err, domain.ErrStudentToStudentDMForbidden) {
		t.Fatalf("expected ErrStudentToStudentDMForbidden for normalized student roles, got %v", err)
	}
	// Empty or blank role lists are not treated as student-only pairs.
	if err := domain.ValidateDirectMessagePair([]string{}, []string{"student"}); err != nil {
		t.Fatalf("expected empty sender roles not treated as student-only, got %v", err)
	}
	if err := domain.ValidateDirectMessagePair([]string{"", "student"}, []string{"student", "   "}); !errors.Is(err, domain.ErrStudentToStudentDMForbidden) {
		t.Fatalf("expected blank entries ignored so student-only remains blocked, got %v", err)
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
	if _, err := domain.DirectKey(uuid.Nil, a); !errors.Is(err, domain.ErrSelfDirectMessage) {
		t.Fatalf("expected ErrSelfDirectMessage for nil sender, got %v", err)
	}
	if _, err := domain.DirectKey(a, uuid.Nil); !errors.Is(err, domain.ErrSelfDirectMessage) {
		t.Fatalf("expected ErrSelfDirectMessage for nil recipient, got %v", err)
	}
}

func TestValidateAttachment_TypesAndSizeLimits(t *testing.T) {
	if err := domain.ValidateAttachment(domain.MessageTypeVoiceNote, "audio/webm", 1024, 30); err != nil {
		t.Fatalf("expected valid voice note, got %v", err)
	}
	if err := domain.ValidateAttachment(domain.MessageTypeVoiceNote, "audio/webm; codecs=opus", 1024, 30); err != nil {
		t.Fatalf("expected codec-parameterized voice note allowed, got %v", err)
	}
	if err := domain.ValidateAttachment(domain.MessageTypeVoiceNote, "AUDIO/MP4", 1024, 15); err != nil {
		t.Fatalf("expected uppercase audio/mp4 allowed, got %v", err)
	}
	if err := domain.ValidateAttachment(domain.MessageTypeImage, "image/png", 2048, 0); err != nil {
		t.Fatalf("expected valid png image, got %v", err)
	}
	if err := domain.ValidateAttachment(domain.MessageTypeFile, "application/pdf", 10485760, 0); err != nil {
		t.Fatalf("expected exact 10 MiB (10485760 bytes) attachment allowed, got %v", err)
	}
	if err := domain.ValidateAttachment(domain.MessageTypeVoiceNote, "text/html", 100, 5); !errors.Is(err, domain.ErrUnsupportedAttachmentType) {
		t.Fatalf("expected ErrUnsupportedAttachmentType for html voice note, got %v", err)
	}
	if err := domain.ValidateAttachment(domain.MessageTypeVoiceNote, "image/png", 100, 5); !errors.Is(err, domain.ErrUnsupportedAttachmentType) {
		t.Fatalf("expected ErrUnsupportedAttachmentType for image MIME on voice_note, got %v", err)
	}
	if err := domain.ValidateAttachment(domain.MessageTypeImage, "application/pdf", 100, 0); !errors.Is(err, domain.ErrUnsupportedAttachmentType) {
		t.Fatalf("expected ErrUnsupportedAttachmentType for pdf MIME on image, got %v", err)
	}
	if err := domain.ValidateAttachment(domain.MessageTypeText, "text/plain", 100, 0); !errors.Is(err, domain.ErrUnsupportedAttachmentType) {
		t.Fatalf("expected ErrUnsupportedAttachmentType for text message type as attachment, got %v", err)
	}
	if err := domain.ValidateAttachment(domain.MessageType("video"), "video/mp4", 100, 0); !errors.Is(err, domain.ErrUnsupportedAttachmentType) {
		t.Fatalf("expected ErrUnsupportedAttachmentType for unknown attachment kind, got %v", err)
	}
	if err := domain.ValidateAttachment(domain.MessageTypeVoiceNote, "audio/webm", 100, -1); !errors.Is(err, domain.ErrUnsupportedAttachmentType) {
		t.Fatalf("expected ErrUnsupportedAttachmentType for negative duration, got %v", err)
	}
	if err := domain.ValidateAttachment(domain.MessageTypeFile, "application/pdf", 10485761, 0); !errors.Is(err, domain.ErrAttachmentTooLarge) {
		t.Fatalf("expected ErrAttachmentTooLarge, got %v", err)
	}
	if err := domain.ValidateAttachment(domain.MessageTypeFile, "application/pdf", 0, 0); !errors.Is(err, domain.ErrEmptyMessage) {
		t.Fatalf("expected ErrEmptyMessage for 0-byte upload, got %v", err)
	}
	if err := domain.ValidateAttachment(domain.MessageTypeFile, "application/pdf", -5, 0); !errors.Is(err, domain.ErrEmptyMessage) {
		t.Fatalf("expected ErrEmptyMessage for negative size upload, got %v", err)
	}
	if _, err := domain.ValidateTextBody("   "); !errors.Is(err, domain.ErrEmptyMessage) {
		t.Fatalf("expected ErrEmptyMessage for blank text, got %v", err)
	}
	arabicMax := strings.Repeat("ق", 4000)
	got, err := domain.ValidateTextBody("  " + arabicMax + "  ")
	if err != nil || got != arabicMax {
		t.Fatalf("expected 4000 Arabic runes trimmed cleanly, got len=%d err=%v", len([]rune(got)), err)
	}
	if _, err := domain.ValidateTextBody(strings.Repeat("ق", 4001)); !errors.Is(err, domain.ErrMessageTooLong) {
		t.Fatalf("expected ErrMessageTooLong for 4001 Arabic runes, got %v", err)
	}
}
