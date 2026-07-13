package application

import (
	"context"
	"fmt"

	"github.com/etkan/server/internal/modules/user/contracts"
	"github.com/etkan/server/internal/modules/user/domain"
)

type Repository interface {
	GetByID(ctx context.Context, orgID, userID string) (domain.User, error)
	GetByEmail(ctx context.Context, email string) (domain.User, error)
	Save(ctx context.Context, user domain.User) error
}

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) GetUser(ctx context.Context, orgID string, userID string) (contracts.UserView, error) {
	user, err := s.repo.GetByID(ctx, orgID, userID)
	if err != nil {
		return contracts.UserView{}, err
	}
	return contracts.UserView{ID: user.ID, OrgID: user.OrgID, Email: user.Email, FirstName: user.FirstName, LastName: user.LastName, Status: user.Status}, nil
}

func (s *Service) FindByEmail(ctx context.Context, email string) (contracts.UserView, error) {
	user, err := s.repo.GetByEmail(ctx, email)
	if err != nil {
		return contracts.UserView{}, err
	}
	return contracts.UserView{ID: user.ID, OrgID: user.OrgID, Email: user.Email, FirstName: user.FirstName, LastName: user.LastName, Status: user.Status}, nil
}

func (s *Service) EnsureTeacher(ctx context.Context, orgID string, userID string) error {
	_ = ctx
	if userID == "" || orgID == "" {
		return fmt.Errorf("invalid input")
	}
	return nil
}
