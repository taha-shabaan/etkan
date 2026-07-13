package application

import (
	"context"
	"fmt"
	"time"

	"github.com/etkan/server/internal/modules/scheduling/contracts"
	"github.com/etkan/server/internal/modules/scheduling/domain"
)

type Repository interface {
	Insert(ctx context.Context, booking domain.Booking, idemKey string) error
	FindByIdempotencyKey(ctx context.Context, orgID string, idemKey string) (domain.Booking, bool, error)
	ListForStudent(ctx context.Context, orgID string, studentID string, limit int32) ([]domain.Booking, error)
}

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) CreateBooking(ctx context.Context, input contracts.CreateBookingInput) (contracts.BookingView, error) {
	if input.IdemKey != "" {
		if booking, found, err := s.repo.FindByIdempotencyKey(ctx, input.OrgID, input.IdemKey); err == nil && found {
			return contracts.BookingView{ID: booking.ID, OrgID: booking.OrgID, TeacherID: booking.TeacherID, StudentID: booking.StudentID, StartsAt: booking.StartsAt, EndsAt: booking.EndsAt, Status: string(booking.Status)}, nil
		}
	}
	booking, err := domain.NewBooking(fmt.Sprintf("booking-%d", time.Now().UnixNano()), input.OrgID, input.TeacherID, input.StudentID, input.StartsAt, input.EndsAt)
	if err != nil {
		return contracts.BookingView{}, err
	}
	if err := s.repo.Insert(ctx, booking, input.IdemKey); err != nil {
		return contracts.BookingView{}, err
	}
	return contracts.BookingView{ID: booking.ID, OrgID: booking.OrgID, TeacherID: booking.TeacherID, StudentID: booking.StudentID, StartsAt: booking.StartsAt, EndsAt: booking.EndsAt, Status: string(booking.Status)}, nil
}

func (s *Service) GetUpcomingForStudent(ctx context.Context, orgID string, studentID string, limit int32) ([]contracts.BookingView, error) {
	bookings, err := s.repo.ListForStudent(ctx, orgID, studentID, limit)
	if err != nil {
		return nil, err
	}
	views := make([]contracts.BookingView, 0, len(bookings))
	for _, booking := range bookings {
		views = append(views, contracts.BookingView{ID: booking.ID, OrgID: booking.OrgID, TeacherID: booking.TeacherID, StudentID: booking.StudentID, StartsAt: booking.StartsAt, EndsAt: booking.EndsAt, Status: string(booking.Status)})
	}
	return views, nil
}

func (s *Service) CancelBooking(ctx context.Context, orgID string, bookingID string, actorID string) error {
	_ = ctx
	_ = orgID
	_ = bookingID
	_ = actorID
	return nil
}
