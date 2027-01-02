package security

import "github.com/google/uuid"

// AccessTokenParams are the inputs required to issue an access token.
type AccessTokenParams struct {
	UserID        uuid.UUID
	TenantID      uuid.UUID
	UserType      string
	Roles         []string
	EmailVerified bool
}

// RefreshTokenParams are the inputs required to issue a refresh token.
type RefreshTokenParams struct {
	UserID       uuid.UUID
	TenantID     uuid.UUID
	UserType     string
	TokenVersion int
}

// AccessClaims are the decoded claims from an access token.
type AccessClaims struct {
	UserID        uuid.UUID
	TenantID      uuid.UUID
	UserType      string
	Roles         []string
	EmailVerified bool
}

// RefreshClaims are the decoded claims from a refresh token.
type RefreshClaims struct {
	UserID       uuid.UUID
	TenantID     uuid.UUID
	UserType     string
	TokenVersion int
}

// TenantSelectionTokenParams issues a short-lived token after password login
// when the user must pick a tenant before receiving workspace tokens.
type TenantSelectionTokenParams struct {
	UserID       uuid.UUID
	TokenVersion int
}

// TenantSelectionClaims are decoded from a tenant-selection JWT.
type TenantSelectionClaims struct {
	UserID       uuid.UUID
	TokenVersion int
}

// TokenManager handles JWT token operations.
type TokenManager interface {
	// IssueAccessToken creates a signed access token.
	IssueAccessToken(p AccessTokenParams) (string, error)

	// IssueRefreshToken creates a signed refresh token.
	IssueRefreshToken(p RefreshTokenParams) (string, error)

	// VerifyAccessToken parses and validates an access token string.
	VerifyAccessToken(tokenStr string) (*AccessClaims, error)

	// VerifyRefreshToken parses and validates a refresh token string.
	VerifyRefreshToken(tokenStr string) (*RefreshClaims, error)

	// IssueTenantSelectionToken issues a JWT used only for POST /auth/select-tenant.
	IssueTenantSelectionToken(p TenantSelectionTokenParams) (string, error)

	// VerifyTenantSelectionToken validates a tenant-selection JWT.
	VerifyTenantSelectionToken(tokenStr string) (*TenantSelectionClaims, error)

	// IssueWSToken creates a short-lived single-purpose JWT for direct WebSocket upgrades.
	IssueWSToken(p AccessTokenParams) (string, error)

	// VerifyWSToken parses and validates a WebSocket upgrade ticket.
	VerifyWSToken(tokenStr string) (*AccessClaims, error)
}
