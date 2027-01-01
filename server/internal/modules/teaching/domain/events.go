package domain

import (
	"time"

	"github.com/etkan/server/internal/shared/domain/event"
	"github.com/google/uuid"
)

const (
	EventTypeSessionScheduled = "teaching.session.scheduled"
	EventTypeSessionCancelled = "teaching.session.cancelled"
	EventTypeAttendanceMarked = "teaching.attendance.marked"
)

type SessionScheduled struct {
	event.Base
	SessionID    uuid.UUID `json:"session_id"`
	ClassGroupID uuid.UUID `json:"class_group_id"`
	TeacherID    uuid.UUID `json:"teacher_id"`
	StartsAt     time.Time `json:"starts_at"`
	EndsAt       time.Time `json:"ends_at"`
}

func NewSessionScheduled(academyID, sessionID, groupID, teacherID uuid.UUID, startsAt, endsAt, now time.Time) SessionScheduled {
	base := event.NewBase(EventTypeSessionScheduled, sessionID, academyID)
	base.Timestamp = now.UTC()
	return SessionScheduled{
		Base:         base,
		SessionID:    sessionID,
		ClassGroupID: groupID,
		TeacherID:    teacherID,
		StartsAt:     startsAt.UTC(),
		EndsAt:       endsAt.UTC(),
	}
}

type SessionCancelled struct {
	event.Base
	SessionID    uuid.UUID `json:"session_id"`
	ClassGroupID uuid.UUID `json:"class_group_id"`
}

func NewSessionCancelled(academyID, sessionID, groupID uuid.UUID, now time.Time) SessionCancelled {
	base := event.NewBase(EventTypeSessionCancelled, sessionID, academyID)
	base.Timestamp = now.UTC()
	return SessionCancelled{
		Base:         base,
		SessionID:    sessionID,
		ClassGroupID: groupID,
	}
}

type AttendanceMarked struct {
	event.Base
	SessionID uuid.UUID        `json:"session_id"`
	StudentID uuid.UUID        `json:"student_id"`
	Status    AttendanceStatus `json:"status"`
}

func NewAttendanceMarked(academyID, sessionID, studentID uuid.UUID, status AttendanceStatus, now time.Time) AttendanceMarked {
	base := event.NewBase(EventTypeAttendanceMarked, sessionID, academyID)
	base.Timestamp = now.UTC()
	return AttendanceMarked{
		Base:      base,
		SessionID: sessionID,
		StudentID: studentID,
		Status:    status,
	}
}
