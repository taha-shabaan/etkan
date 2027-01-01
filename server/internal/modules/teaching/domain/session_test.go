package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/etkan/server/internal/modules/teaching/domain"
	"github.com/google/uuid"
)

func TestNewSession_ValidationAndUTCNormalization(t *testing.T) {
	academyID := uuid.Must(uuid.NewV7())
	groupID := uuid.Must(uuid.NewV7())
	teacherID := uuid.Must(uuid.NewV7())
	now := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)

	cairoLoc, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		t.Fatalf("load cairo loc: %v", err)
	}
	localStart := time.Date(2027, 1, 15, 17, 0, 0, 0, cairoLoc) // 15:00 UTC
	localEnd := localStart.Add(45 * time.Minute)

	sess, err := domain.NewSession(academyID, groupID, teacherID, localStart, localEnd, "https://zoom.us/j/123", "idem-1", now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sess.StartsAt.Location() != time.UTC || sess.StartsAt.Hour() != 15 {
		t.Fatalf("expected UTC 15:00, got %v (%v)", sess.StartsAt, sess.StartsAt.Location())
	}
	if sess.Status != domain.SessionStatusScheduled {
		t.Fatalf("expected scheduled status, got %q", sess.Status)
	}

	// Reject inverted / zero / >8h time windows
	if _, err := domain.NewSession(academyID, groupID, teacherID, localStart, localStart, "", "", now); !errors.Is(err, domain.ErrInvalidSessionWindow) {
		t.Fatalf("expected ErrInvalidSessionWindow for zero duration, got %v", err)
	}
	if _, err := domain.NewSession(academyID, groupID, teacherID, localStart, localStart.Add(-time.Minute), "", "", now); !errors.Is(err, domain.ErrInvalidSessionWindow) {
		t.Fatalf("expected ErrInvalidSessionWindow for negative duration, got %v", err)
	}
	if _, err := domain.NewSession(academyID, groupID, teacherID, localStart, localStart.Add(9*time.Hour), "", "", now); !errors.Is(err, domain.ErrInvalidSessionWindow) {
		t.Fatalf("expected ErrInvalidSessionWindow for >8h duration, got %v", err)
	}
}

func TestFormatInTimezone_DSTTransitions(t *testing.T) {
	winterUTC := time.Date(2027, 1, 15, 15, 0, 0, 0, time.UTC)
	summerUTC := time.Date(2027, 7, 15, 15, 0, 0, 0, time.UTC)

	winterLocal, tz, err := domain.FormatInTimezone(winterUTC, "America/New_York")
	if err != nil {
		t.Fatalf("winter format: %v", err)
	}
	if tz != "America/New_York" || winterLocal != "2027-01-15T10:00:00-05:00" {
		t.Fatalf("expected EST 10:00-05:00, got tz=%q local=%q", tz, winterLocal)
	}

	summerLocal, _, err := domain.FormatInTimezone(summerUTC, "America/New_York")
	if err != nil {
		t.Fatalf("summer format: %v", err)
	}
	if summerLocal != "2027-07-15T11:00:00-04:00" {
		t.Fatalf("expected EDT 11:00-04:00, got %q", summerLocal)
	}

	if _, _, err := domain.FormatInTimezone(winterUTC, "Mars/Olympus"); !errors.Is(err, domain.ErrInvalidTimezone) {
		t.Fatalf("expected ErrInvalidTimezone, got %v", err)
	}

	defaultLocal, defaultTZ, err := domain.FormatInTimezone(winterUTC, "  ")
	if err != nil || defaultTZ != domain.DefaultTimezone || defaultLocal == "" {
		t.Fatalf("expected default %q, got tz=%q err=%v", domain.DefaultTimezone, defaultTZ, err)
	}
}

func TestSession_PerStudentAttendanceAndCancel(t *testing.T) {
	academyID := uuid.Must(uuid.NewV7())
	groupID := uuid.Must(uuid.NewV7())
	teacherID := uuid.Must(uuid.NewV7())
	now := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)

	sess, err := domain.NewSession(academyID, groupID, teacherID, now.Add(time.Hour), now.Add(2*time.Hour), "", "", now)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	if err := sess.ValidateAttendanceUpdate(domain.AttendanceAbsent); err != nil {
		t.Fatalf("expected absent valid on scheduled session, got %v", err)
	}
	if err := sess.ValidateAttendanceUpdate("late_maybe"); !errors.Is(err, domain.ErrInvalidAttendanceStatus) {
		t.Fatalf("expected ErrInvalidAttendanceStatus, got %v", err)
	}
	// Marking one student absent does NOT cancel the parent group Session.
	if sess.Status != domain.SessionStatusScheduled {
		t.Fatalf("expected session to remain scheduled, got %q", sess.Status)
	}

	if err := sess.Cancel(now.Add(10 * time.Minute)); err != nil {
		t.Fatalf("cancel session: %v", err)
	}
	if sess.Status != domain.SessionStatusCancelled {
		t.Fatalf("expected cancelled status, got %q", sess.Status)
	}
	if err := sess.ValidateAttendanceUpdate(domain.AttendancePresent); !errors.Is(err, domain.ErrSessionCancelled) {
		t.Fatalf("expected ErrSessionCancelled on cancelled session, got %v", err)
	}
	if err := sess.Cancel(now.Add(20 * time.Minute)); !errors.Is(err, domain.ErrSessionAlreadyClosed) {
		t.Fatalf("expected ErrSessionAlreadyClosed on repeat cancel, got %v", err)
	}
}
