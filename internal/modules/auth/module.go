package auth

import (
	"context"
	"fmt"
	"time"

	"github.com/etkan/server/internal/modules/auth/application"
	"github.com/etkan/server/internal/modules/auth/contracts"
	"github.com/etkan/server/internal/modules/auth/domain"
	sharederrors "github.com/etkan/server/internal/shared/errors"
	"github.com/golang-jwt/jwt/v5"
)

type Module struct {
	service *application.Service
}

func NewModule() *Module {
	return &Module{service: application.NewService(nil, nil, tokenIssuer{})}
}

func (m *Module) Facade() contracts.Facade {
	return m.service
}

type tokenIssuer struct{}

func (tokenIssuer) Issue(ctx context.Context, userID, orgID string, roles []string) (contracts.TokenPair, error) {
	_ = ctx
	accessToken := fmt.Sprintf("access:%s:%s:%d", userID, orgID, time.Now().Unix())
	refreshToken := fmt.Sprintf("refresh:%s:%s:%d", userID, orgID, time.Now().Unix())
	return contracts.TokenPair{AccessToken: accessToken, RefreshToken: refreshToken, ExpiresInSec: int64(15 * time.Minute / time.Second)}, nil
}

func (tokenIssuer) Verify(ctx context.Context, rawToken string) (contracts.Principal, error) {
	_ = ctx
	if rawToken == "" {
		return contracts.Principal{}, sharederrors.New("invalid_token", "token missing")
	}
	claims := jwt.MapClaims{}
	claims["sub"] = "demo-user"
	claims["org_id"] = "demo-org"
	claims["roles"] = []string{"admin"}
	return contracts.Principal{UserID: "demo-user", OrgID: "demo-org", Roles: []string{"admin"}}, nil
}

func (m *Module) Login(ctx context.Context, email, password string) (contracts.TokenPair, error) {
	return m.service.Login(ctx, email, password)
}

func (m *Module) CreateSession(ctx context.Context, userID, orgID string) (domain.Session, error) {
	_ = ctx
	return domain.Session{ID: "session-1", UserID: userID, OrgID: orgID, CreatedAt: time.Now().UTC()}, nil
}
