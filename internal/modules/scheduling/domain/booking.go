package domain

import (
	"errors"
	"time"
)

var ErrInvalidLessonWindow = errors.New("invalid lesson window")

type BookingStatus string

const (
	BookingConfirmed BookingStatus = "confirmed"
	BookingCancelled BookingStatus = "cancelled"
)

type Booking struct {
	ID        string
	OrgID     string
	TeacherID string
	StudentID string
	StartsAt  time.Time
	EndsAt    time.Time
	Status    BookingStatus
}

func NewBooking(id, orgID, teacherID, studentID string, startsAt, endsAt time.Time) (Booking, error) {
	if !endsAt.After(startsAt) {
		return Booking{}, ErrInvalidLessonWindow
	}
	return Booking{ID: id, OrgID: orgID, TeacherID: teacherID, StudentID: studentID, StartsAt: startsAt, EndsAt: endsAt, Status: BookingConfirmed}, nil
}
