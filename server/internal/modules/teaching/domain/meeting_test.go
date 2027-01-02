package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/etkan/server/internal/modules/teaching/domain"
	"github.com/google/uuid"
)

func TestValidateMeetingURL(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		want    string
		wantErr bool
	}{
		{"empty allowed", "   ", "", false},
		{"https zoom allowed", "  https://zoom.us/j/123456  ", "https://zoom.us/j/123456", false},
		{"https meet allowed", "https://meet.google.com/abc-defg-hij", "https://meet.google.com/abc-defg-hij", false},
		{"http localhost allowed", "http://localhost:8000/room", "http://localhost:8000/room", false},
		{"javascript rejected", "javascript:alert(1)", "", true},
		{"data uri rejected", "data:text/html,<script>alert(1)</script>", "", true},
		{"ftp rejected", "ftp://zoom.us/j/1", "", true},
		{"missing host rejected", "https://", "", true},
		{"relative path rejected", "/zoom/room", "", true},
		{"exact max length 2048 allowed", "https://zoom.us/" + strings.Repeat("a", 2048-len("https://zoom.us/")), "https://zoom.us/" + strings.Repeat("a", 2048-len("https://zoom.us/")), false},
		{"over max length 2049 rejected", "https://zoom.us/" + strings.Repeat("a", 2049-len("https://zoom.us/")), "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := domain.ValidateMeetingURL(tc.raw)
			if tc.wantErr {
				if !errors.Is(err, domain.ErrInvalidMeetingURL) {
					t.Fatalf("expected ErrInvalidMeetingURL for %q, got %v", tc.raw, err)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("expected (%q, nil), got (%q, %v)", tc.want, got, err)
			}
		})
	}
}

func TestNewSession_RejectsUnsafeMeetingURL(t *testing.T) {
	now := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	_, err := domain.NewSession(
		uuid.Must(uuid.NewV7()),
		uuid.Must(uuid.NewV7()),
		uuid.Must(uuid.NewV7()),
		now.Add(time.Hour),
		now.Add(2*time.Hour),
		"javascript:alert(1)",
		"",
		now,
	)
	if !errors.Is(err, domain.ErrInvalidMeetingURL) {
		t.Fatalf("expected ErrInvalidMeetingURL, got %v", err)
	}
}

func TestValidateSessionWindow_Boundaries(t *testing.T) {
	base := time.Date(2027, 1, 15, 15, 0, 0, 0, time.UTC)
	if err := domain.ValidateSessionWindow(base, base); !errors.Is(err, domain.ErrInvalidSessionWindow) {
		t.Fatalf("expected zero window rejected, got %v", err)
	}
	if err := domain.ValidateSessionWindow(base, base.Add(-time.Second)); !errors.Is(err, domain.ErrInvalidSessionWindow) {
		t.Fatalf("expected negative window rejected, got %v", err)
	}
	if err := domain.ValidateSessionWindow(base, base.Add(8*time.Hour)); err != nil {
		t.Fatalf("expected exact 8h window allowed, got %v", err)
	}
	if err := domain.ValidateSessionWindow(base, base.Add(8*time.Hour+time.Nanosecond)); !errors.Is(err, domain.ErrInvalidSessionWindow) {
		t.Fatalf("expected 8h+1ns rejected, got %v", err)
	}
}
