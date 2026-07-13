package contracts

import (
	"context"
	"time"
)

type Facade interface {
	CreateBooking(ctx context.Context, input CreateBookingInput) (BookingView, error)
	GetUpcomingForStudent(ctx context.Context, orgID string, studentID string, limit int32) ([]BookingView, error)
	CancelBooking(ctx context.Context, orgID string, bookingID string, actorID string) error
}

type CreateBookingInput struct {
	OrgID     string
	TeacherID string
	StudentID string
	StartsAt  time.Time
	EndsAt    time.Time
	IdemKey   string
}

type BookingView struct {
	ID        string
	OrgID     string
	TeacherID string
	StudentID string
	StartsAt  time.Time
	EndsAt    time.Time
	Status    string
}
