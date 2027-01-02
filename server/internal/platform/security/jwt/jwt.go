// Package jwt provides JWT token signing and verification.
package jwt

import (
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/etkan/server/internal/shared/contracts/security"
)

const (
	tokenUseAccess          = "access"
	tokenUseRefresh         = "refresh"
	tokenUseTenantSelection = "tenant_selection"
	tokenUseWS              = "ws"
	wsTokenTTL              = 60 * time.Second
)

// AccessClaims are embedded in access tokens.
type AccessClaims struct {
	jwt.RegisteredClaims
	TenantID      uuid.UUID `json:"tid"`
	Type          string    `json:"type"`
	Roles         []string  `json:"roles"`
	TokenUse      string    `json:"token_use"`
	EmailVerified bool      `json:"email_verified"`
}

// RefreshClaims are embedded in refresh tokens.
type RefreshClaims struct {
	jwt.RegisteredClaims
	TenantID     uuid.UUID `json:"tid"`
	Type         string    `json:"type"`
	TokenVersion int       `json:"token_version"`
	TokenUse     string    `json:"token_use"`
}

// TenantSelectionClaims are embedded in short-lived post-login tenant picker tokens.
type TenantSelectionClaims struct {
	jwt.RegisteredClaims
	TokenVersion int    `json:"token_version"`
	TokenUse     string `json:"token_use"`
}

// Manager handles JWT signing and verification.
type Manager struct {
	secret                  []byte
	accessTokenTTL          time.Duration
	refreshTokenTTL         time.Duration
	tenantSelectionTokenTTL time.Duration
}

// Compile-time check that Manager implements security.TokenManager.
var _ security.TokenManager = (*Manager)(nil)

// NewManager creates a new JWT manager.
func NewManager(secret string, accessTTL, refreshTTL time.Duration) *Manager {
	selTTL := 10 * time.Minute
	if accessTTL > 0 && accessTTL < selTTL {
		selTTL = accessTTL
	}
	return &Manager{
		secret:                  []byte(secret),
		accessTokenTTL:          accessTTL,
		refreshTokenTTL:         refreshTTL,
		tenantSelectionTokenTTL: selTTL,
	}
}

// IssueAccessToken creates a signed access token.
// Implements security.TokenManager.
func (m *Manager) IssueAccessToken(p security.AccessTokenParams) (string, error) {
	now := time.Now()
	claims := AccessClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   p.UserID.String(),
			ExpiresAt: jwt.NewNumericDate(now.Add(m.accessTokenTTL)),
			IssuedAt:  jwt.NewNumericDate(now),
		},
		TenantID:      p.TenantID,
		Type:          p.UserType,
		Roles:         p.Roles,
		TokenUse:      tokenUseAccess,
		EmailVerified: p.EmailVerified,
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(m.secret)
}

// IssueRefreshToken creates a signed refresh token.
// Implements security.TokenManager.
func (m *Manager) IssueRefreshToken(p security.RefreshTokenParams) (string, error) {
	now := time.Now()
	claims := RefreshClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   p.UserID.String(),
			ExpiresAt: jwt.NewNumericDate(now.Add(m.refreshTokenTTL)),
			IssuedAt:  jwt.NewNumericDate(now),
		},
		TenantID:     p.TenantID,
		Type:         p.UserType,
		TokenVersion: p.TokenVersion,
		TokenUse:     tokenUseRefresh,
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(m.secret)
}

// VerifyAccessToken parses and validates an access token string.
// Implements security.TokenManager.
func (m *Manager) VerifyAccessToken(tokenStr string) (*security.AccessClaims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &AccessClaims{}, func(_ *jwt.Token) (any, error) {
		return m.secret, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	if err != nil {
		return nil, fmt.Errorf("invalid access token: %w", err)
	}

	claims, ok := token.Claims.(*AccessClaims)
	if !ok {
		return nil, fmt.Errorf("unexpected claims type")
	}
	if claims.TokenUse != tokenUseAccess {
		return nil, fmt.Errorf("token is not an access token")
	}

	userID, err := uuid.Parse(claims.Subject)
	if err != nil {
		return nil, fmt.Errorf("invalid user ID in token: %w", err)
	}

	return &security.AccessClaims{
		UserID:        userID,
		TenantID:      claims.TenantID,
		UserType:      claims.Type,
		Roles:         claims.Roles,
		EmailVerified: claims.EmailVerified,
	}, nil
}

// VerifyRefreshToken parses and validates a refresh token string.
// Implements security.TokenManager.
func (m *Manager) VerifyRefreshToken(tokenStr string) (*security.RefreshClaims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &RefreshClaims{}, func(_ *jwt.Token) (any, error) {
		return m.secret, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	if err != nil {
		return nil, fmt.Errorf("invalid refresh token: %w", err)
	}

	claims, ok := token.Claims.(*RefreshClaims)
	if !ok {
		return nil, fmt.Errorf("unexpected claims type")
	}
	if claims.TokenUse != tokenUseRefresh {
		return nil, fmt.Errorf("token is not a refresh token")
	}

	// Parse the user ID from the subject claim
	userID, err := uuid.Parse(claims.Subject)
	if err != nil {
		return nil, fmt.Errorf("invalid user ID in token: %w", err)
	}

	return &security.RefreshClaims{
		UserID:       userID,
		TenantID:     claims.TenantID,
		UserType:     claims.Type,
		TokenVersion: claims.TokenVersion,
	}, nil
}

// IssueTenantSelectionToken creates a short-lived JWT after login when the user must pick a tenant.
func (m *Manager) IssueTenantSelectionToken(p security.TenantSelectionTokenParams) (string, error) {
	now := time.Now()
	claims := TenantSelectionClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   p.UserID.String(),
			ExpiresAt: jwt.NewNumericDate(now.Add(m.tenantSelectionTokenTTL)),
			IssuedAt:  jwt.NewNumericDate(now),
		},
		TokenVersion: p.TokenVersion,
		TokenUse:     tokenUseTenantSelection,
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(m.secret)
}

// VerifyTenantSelectionToken parses and validates a tenant-selection JWT.
func (m *Manager) VerifyTenantSelectionToken(tokenStr string) (*security.TenantSelectionClaims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &TenantSelectionClaims{}, func(_ *jwt.Token) (any, error) {
		return m.secret, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	if err != nil {
		return nil, fmt.Errorf("invalid tenant selection token: %w", err)
	}

	claims, ok := token.Claims.(*TenantSelectionClaims)
	if !ok {
		return nil, fmt.Errorf("unexpected claims type")
	}
	if claims.TokenUse != tokenUseTenantSelection {
		return nil, fmt.Errorf("token is not a tenant selection token")
	}

	userID, err := uuid.Parse(claims.Subject)
	if err != nil {
		return nil, fmt.Errorf("invalid user ID in token: %w", err)
	}

	return &security.TenantSelectionClaims{
		UserID:       userID,
		TokenVersion: claims.TokenVersion,
	}, nil
}

// IssueWSToken creates a short-lived (60s) JWT strictly scoped to WebSocket upgrades.
func (m *Manager) IssueWSToken(p security.AccessTokenParams) (string, error) {
	now := time.Now()
	claims := AccessClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   p.UserID.String(),
			ExpiresAt: jwt.NewNumericDate(now.Add(wsTokenTTL)),
			IssuedAt:  jwt.NewNumericDate(now),
		},
		TenantID:      p.TenantID,
		Type:          p.UserType,
		Roles:         p.Roles,
		TokenUse:      tokenUseWS,
		EmailVerified: p.EmailVerified,
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(m.secret)
}

// VerifyWSToken parses and validates a WebSocket upgrade ticket.
func (m *Manager) VerifyWSToken(tokenStr string) (*security.AccessClaims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &AccessClaims{}, func(_ *jwt.Token) (any, error) {
		return m.secret, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	if err != nil {
		return nil, fmt.Errorf("invalid ws ticket: %w", err)
	}

	claims, ok := token.Claims.(*AccessClaims)
	if !ok {
		return nil, fmt.Errorf("unexpected claims type")
	}
	if claims.TokenUse != tokenUseWS {
		return nil, fmt.Errorf("token is not a ws ticket")
	}

	userID, err := uuid.Parse(claims.Subject)
	if err != nil {
		return nil, fmt.Errorf("invalid user ID in ws ticket: %w", err)
	}

	return &security.AccessClaims{
		UserID:        userID,
		TenantID:      claims.TenantID,
		UserType:      claims.Type,
		Roles:         claims.Roles,
		EmailVerified: claims.EmailVerified,
	}, nil
}
