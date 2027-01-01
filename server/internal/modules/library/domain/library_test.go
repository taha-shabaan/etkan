package domain_test

import (
	"errors"
	"testing"

	"github.com/etkan/server/internal/modules/library/domain"
)

func TestLibraryAudienceAndPDFValidation(t *testing.T) {
	if domain.CanViewTeachersOnly([]string{"student"}, []string{"library.read"}) {
		t.Fatal("student must NOT see teachers_only items")
	}
	if domain.CanViewTeachersOnly([]string{"guardian"}, []string{"library.read"}) {
		t.Fatal("guardian must NOT see teachers_only items")
	}
	if !domain.CanViewTeachersOnly([]string{"teacher"}, []string{"library.read"}) {
		t.Fatal("teacher MUST see teachers_only items")
	}
	if !domain.CanViewTeachersOnly([]string{"custom_editor"}, []string{"library.publish"}) {
		t.Fatal("member with library.publish MUST see teachers_only items")
	}

	if err := domain.ValidatePDFUpload("application/pdf", 1024); err != nil {
		t.Fatalf("expected valid pdf, got %v", err)
	}
	if err := domain.ValidatePDFUpload("application/pdf; charset=binary", 26214400); err != nil {
		t.Fatalf("expected exact 25 MiB pdf allowed, got %v", err)
	}
	if err := domain.ValidatePDFUpload("application/pdf", 26214401); !errors.Is(err, domain.ErrInvalidPDFFile) {
		t.Fatalf("expected >25 MiB pdf rejected, got %v", err)
	}
	if err := domain.ValidatePDFUpload("text/html", 100); !errors.Is(err, domain.ErrInvalidPDFFile) {
		t.Fatalf("expected non-pdf rejected, got %v", err)
	}
	if err := domain.ValidatePDFUpload("application/pdf", 0); !errors.Is(err, domain.ErrInvalidPDFFile) {
		t.Fatalf("expected 0-byte pdf rejected, got %v", err)
	}
	if _, err := domain.NormalizeAudience("vip_only"); !errors.Is(err, domain.ErrInvalidAudience) {
		t.Fatalf("expected invalid audience rejected, got %v", err)
	}
	if got, err := domain.NormalizeAudience(""); err != nil || got != domain.AudienceAllMembers {
		t.Fatalf("expected empty audience default to all_members, got %q %v", got, err)
	}
}
