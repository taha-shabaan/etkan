package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/etkan/server/internal/modules/academy/domain"
	"github.com/google/uuid"
)

func TestNewClassGroup_ValidationAndDefaults(t *testing.T) {
	academyID := uuid.Must(uuid.NewV7())
	teacherID := uuid.Must(uuid.NewV7())
	now := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)

	tests := []struct {
		name        string
		groupName   string
		subjectCode string
		teacherID   uuid.UUID
		maxStudents int
		wantErr     error
		wantSubject string
		wantMax     int
	}{
		{
			name:        "valid small group defaults subject to quran",
			groupName:   "حلقة الفجر",
			subjectCode: "   ",
			teacherID:   teacherID,
			maxStudents: 5,
			wantSubject: "quran",
			wantMax:     5,
		},
		{
			name:        "normalizes uppercase subject code",
			groupName:   "Arabic Foundations",
			subjectCode: "  ARABIC ",
			teacherID:   teacherID,
			maxStudents: 1,
			wantSubject: "arabic",
			wantMax:     1,
		},
		{
			name:        "rejects blank name",
			groupName:   "   ",
			subjectCode: "quran",
			teacherID:   teacherID,
			maxStudents: 1,
			wantErr:     domain.ErrInvalidClassGroupName,
		},
		{
			name:        "rejects nil teacher",
			groupName:   "Halaqah A",
			subjectCode: "quran",
			teacherID:   uuid.Nil,
			maxStudents: 1,
			wantErr:     domain.ErrInvalidTeacherID,
		},
		{
			name:        "rejects zero max students",
			groupName:   "Halaqah A",
			subjectCode: "quran",
			teacherID:   teacherID,
			maxStudents: 0,
			wantErr:     domain.ErrInvalidMaxStudents,
		},
		{
			name:        "rejects max students above 50",
			groupName:   "Halaqah A",
			subjectCode: "quran",
			teacherID:   teacherID,
			maxStudents: 51,
			wantErr:     domain.ErrInvalidMaxStudents,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cg, err := domain.NewClassGroup(academyID, tc.groupName, tc.subjectCode, tc.teacherID, tc.maxStudents, now)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("expected error %v, got %v", tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if cg.AcademyID != academyID || cg.TeacherID != teacherID {
				t.Fatalf("unexpected ownership IDs: academy=%s teacher=%s", cg.AcademyID, cg.TeacherID)
			}
			if cg.SubjectCode != tc.wantSubject {
				t.Fatalf("expected subject %q, got %q", tc.wantSubject, cg.SubjectCode)
			}
			if cg.MaxStudents != tc.wantMax {
				t.Fatalf("expected max_students %d, got %d", tc.wantMax, cg.MaxStudents)
			}
			if cg.Status != domain.ClassGroupStatusActive {
				t.Fatalf("expected active status, got %q", cg.Status)
			}
		})
	}
}

func TestClassGroup_ReassignTeacher_AuditAndGuards(t *testing.T) {
	academyID := uuid.Must(uuid.NewV7())
	teacherA := uuid.Must(uuid.NewV7())
	teacherB := uuid.Must(uuid.NewV7())
	managerID := uuid.Must(uuid.NewV7())
	t0 := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	t1 := time.Date(2027, 1, 1, 10, 30, 0, 0, time.UTC)

	cg, err := domain.NewClassGroup(academyID, "حلقة النور", "quran", teacherA, 4, t0)
	if err != nil {
		t.Fatalf("create class group: %v", err)
	}

	if _, err := cg.ReassignTeacher(uuid.Nil, managerID, "leave", t1); !errors.Is(err, domain.ErrInvalidTeacherID) {
		t.Fatalf("expected ErrInvalidTeacherID for nil teacher, got %v", err)
	}
	if _, err := cg.ReassignTeacher(teacherA, managerID, "noop", t1); !errors.Is(err, domain.ErrSameTeacher) {
		t.Fatalf("expected ErrSameTeacher when reassigning to current teacher, got %v", err)
	}

	rec, err := cg.ReassignTeacher(teacherB, managerID, "Teacher A deactivated", t1)
	if err != nil {
		t.Fatalf("reassign teacher: %v", err)
	}
	if cg.TeacherID != teacherB || !cg.UpdatedAt.Equal(t1) {
		t.Fatalf("expected teacher %s at %v, got %s at %v", teacherB, t1, cg.TeacherID, cg.UpdatedAt)
	}
	if rec.PreviousTeacherID != teacherA || rec.NewTeacherID != teacherB || rec.ReassignedBy != managerID {
		t.Fatalf("unexpected reassignment audit record: %+v", rec)
	}
	if rec.Reason != "Teacher A deactivated" || !rec.ReassignedAt.Equal(t1) {
		t.Fatalf("unexpected reassignment metadata: %+v", rec)
	}

	events := cg.PullEvents()
	if len(events) != 1 || events[0].EventType() != domain.EventTypeClassGroupTeacherReassigned {
		t.Fatalf("expected single %q event, got %+v", domain.EventTypeClassGroupTeacherReassigned, events)
	}

	// Archived ClassGroup cannot be reassigned.
	cg.Status = domain.ClassGroupStatusArchived
	if _, err := cg.ReassignTeacher(teacherA, managerID, "after archive", t1); !errors.Is(err, domain.ErrClassGroupArchived) {
		t.Fatalf("expected ErrClassGroupArchived, got %v", err)
	}
}
