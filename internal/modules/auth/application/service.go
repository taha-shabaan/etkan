package application

import (
	"context"
	"fmt"
	"time"

	"github.com/etkan/server/internal/modules/auth/contracts"
	"github.com/etkan/server/internal/modules/auth/domain"
)

type SessionRepository interface {
	Create(ctx context.Context, session domain.Session) error
	FindActiveByRefreshHash(ctx context.Context, hash string) (domain.Session, error)
	Revoke(ctx context.Context, sessionID string) error
}

type UserDirectory interface {
	FindLoginIdentity(ctx context.Context, email string) (LoginIdentity, error)
}

type TokenIssuer interface {
	Issue(ctx context.Context, userID, orgID string, roles []string) (contracts.TokenPair, error)
	Verify(ctx context.Context, rawToken string) (contracts.Principal, error)
}

type LoginIdentity struct {
	ID           string
	OrgID        string
	Email        string
	PasswordHash string
	Roles        []string
}

type Service struct {
	sessions SessionRepository
	users    UserDirectory
	tokens   TokenIssuer
}

func NewService(sessions SessionRepository, users UserDirectory, tokens TokenIssuer) *Service {
	return &Service{sessions: sessions, users: users, tokens: tokens}
}

func (s *Service) VerifyAccessToken(ctx context.Context, rawToken string) (contracts.Principal, error) {
	return s.tokens.Verify(ctx, rawToken)
}

func (s *Service) Can(ctx context.Context, principal contracts.Principal, permission string, resourceOrgID string) error {
	if resourceOrgID != "" && principal.OrgID != resourceOrgID {
		return fmt.Errorf("tenant mismatch")
	}
	_ = ctx
	for _, role := range principal.Roles {
		if role == "admin" {
			return nil
		}
	}
	if permission == "read" {
		return nil
	}
	return fmt.Errorf("forbidden")
}

func (s *Service) IssueForUser(ctx context.Context, userID string, orgID string) (contracts.TokenPair, error) {
	return s.tokens.Issue(ctx, userID, orgID, []string{"student"})
}

func (s *Service) Login(ctx context.Context, email, password string) (contracts.TokenPair, error) {
	identity, err := s.users.FindLoginIdentity(ctx, email)
	if err != nil {
		return contracts.TokenPair{}, err
	}
	if identity.PasswordHash != password {
		return contracts.TokenPair{}, fmt.Errorf("invalid credentials")
	}
	pair, err := s.tokens.Issue(ctx, identity.ID, identity.OrgID, identity.Roles)
	if err != nil {
		return contracts.TokenPair{}, err
	}
	_ = time.Now()
	return pair, nil
}
