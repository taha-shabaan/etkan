// Package domain holds the pure Identity Bounded Context model with zero infrastructure imports.
package domain

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	UserTypeTenantUser   = "tenant_user"
	UserTypeChildProfile = "child_profile"
	UserStatusActive     = "active"
)

var (
	ErrInvitationNotFound          = errors.New("invitation not found")
	ErrInvitationExpired           = errors.New("invitation has expired")
	ErrInvitationRevoked           = errors.New("invitation has been revoked")
	ErrInvitationExhausted         = errors.New("invitation has reached its maximum uses")
	ErrInvitationAcademyMismatch   = errors.New("invitation does not belong to this academy")
	ErrInvitationEmailMismatch     = errors.New("invitation is restricted to a different email")
	ErrInvalidInvitationRole       = errors.New("invitation role code is required")
	ErrInvalidEmail                = errors.New("valid email is required")
	ErrWeakPassword                = errors.New("password must be at least 8 characters")
	ErrSelfRegistrationDisabled    = errors.New("self-registration is disabled for this academy")
	ErrInvalidSelfRegistrationRole = errors.New("self-registration only allows student or guardian roles")
	ErrInvalidName                 = errors.New("first and last name are required")
	ErrInvalidChildUsername        = errors.New("child username must be 3-32 lowercase letters, digits, underscores, or hyphens")
	ErrInvalidChildPIN             = errors.New("child PIN must be 4 to 6 numeric digits")
	ErrChildUsernameTaken          = errors.New("child username is already taken in this academy")
	ErrInvalidCredentials          = errors.New("invalid credentials")
	ErrAccountDisabled             = errors.New("account is disabled")
	ErrUserNotFound                = errors.New("user not found")
	ErrGuardianNotLinked           = errors.New("guardian is not linked to this child profile")
	ErrChildSettingsForbidden      = errors.New("child profiles cannot alter account settings or billing")

	childUsernamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{2,31}$`)
	childPINPattern      = regexp.MustCompile(`^[0-9]{4,6}$`)
	emailPattern         = regexp.MustCompile(`^[^\s@]+@[a-z0-9-]+(?:\.[a-z0-9-]+)+$`)
)

// NormalizeChildUsername validates and normalizes an Academy-scoped Child Profile username.
func NormalizeChildUsername(raw string) (string, error) {
	u := strings.ToLower(strings.TrimSpace(raw))
	if !childUsernamePattern.MatchString(u) {
		return "", ErrInvalidChildUsername
	}
	return u, nil
}

// ValidateChildPIN enforces 4-6 numeric digits for simplified Child Profile sign-in.
func ValidateChildPIN(raw string) error {
	if !childPINPattern.MatchString(strings.TrimSpace(raw)) {
		return ErrInvalidChildPIN
	}
	return nil
}

// NormalizeEmail validates basic email format and lowercases it.
func NormalizeEmail(raw string) (string, error) {
	e := strings.ToLower(strings.TrimSpace(raw))
	if !emailPattern.MatchString(e) {
		return "", ErrInvalidEmail
	}
	return e, nil
}

// User represents either an email-backed adult/Guardian/Teacher/Student or an email-less Child Profile (ADR-0005).
type User struct {
	ID                uuid.UUID
	Email             *string
	PasswordHash      *string
	FirstName         string
	LastName          string
	Status            string
	IsChild           bool
	ChildAcademyID    *uuid.UUID
	Username          *string
	PINHash           *string
	PrimaryGuardianID *uuid.UUID
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// IsActive reports whether the user identity is permitted to authenticate.
func (u *User) IsActive() bool {
	return u != nil && u.Status == UserStatusActive
}

// Invitation is an Academy-scoped BYOS invite link/code allowing a user to join with a specific Role.
type Invitation struct {
	ID           uuid.UUID
	AcademyID    uuid.UUID
	CodeHash     string
	RoleCode     string
	InvitedEmail *string
	MaxUses      int
	UsedCount    int
	ExpiresAt    time.Time
	RevokedAt    *time.Time
	CreatedBy    uuid.UUID
	CreatedAt    time.Time
}

func NewInvitation(
	academyID, createdBy uuid.UUID,
	codeHash, roleCode, invitedEmail string,
	maxUses int,
	expiresAt, now time.Time,
) (*Invitation, error) {
	rc := strings.ToLower(strings.TrimSpace(roleCode))
	if rc == "" {
		return nil, ErrInvalidInvitationRole
	}
	if maxUses <= 0 {
		maxUses = 1
	}
	var emailPtr *string
	if trimmed := strings.ToLower(strings.TrimSpace(invitedEmail)); trimmed != "" {
		norm, err := NormalizeEmail(trimmed)
		if err != nil {
			return nil, err
		}
		emailPtr = &norm
	}
	return &Invitation{
		ID:           uuid.Must(uuid.NewV7()),
		AcademyID:    academyID,
		CodeHash:     codeHash,
		RoleCode:     rc,
		InvitedEmail: emailPtr,
		MaxUses:      maxUses,
		UsedCount:    0,
		ExpiresAt:    expiresAt.UTC(),
		CreatedBy:    createdBy,
		CreatedAt:    now.UTC(),
	}, nil
}

func (inv *Invitation) CanRedeem(academyID uuid.UUID, email string, now time.Time) error {
	if inv.AcademyID != academyID {
		return ErrInvitationAcademyMismatch
	}
	if inv.RevokedAt != nil {
		return ErrInvitationRevoked
	}
	if !now.UTC().Before(inv.ExpiresAt) {
		return ErrInvitationExpired
	}
	if inv.UsedCount >= inv.MaxUses {
		return ErrInvitationExhausted
	}
	if inv.InvitedEmail != nil {
		if strings.ToLower(strings.TrimSpace(email)) != *inv.InvitedEmail {
			return ErrInvitationEmailMismatch
		}
	}
	return nil
}

func (inv *Invitation) Redeem(academyID uuid.UUID, email string, now time.Time) error {
	if err := inv.CanRedeem(academyID, email, now); err != nil {
		return err
	}
	inv.UsedCount++
	return nil
}

func (inv *Invitation) Revoke(now time.Time) {
	ts := now.UTC()
	inv.RevokedAt = &ts
}

// AuthSession tracks an opaque refresh token hash inside an Academy for HttpOnly cookie rotation.
type AuthSession struct {
	ID          uuid.UUID
	AcademyID   uuid.UUID
	UserID      uuid.UUID
	RefreshHash string
	ExpiresAt   time.Time
	RevokedAt   *time.Time
	CreatedAt   time.Time
}

func (s *AuthSession) IsValid(now time.Time) bool {
	return s != nil && s.RevokedAt == nil && now.UTC().Before(s.ExpiresAt)
}

// Repository is the persistence port owned by the Identity domain.
type Repository interface {
	CreateInvitation(ctx context.Context, inv *Invitation) error
	GetInvitationByCodeHash(ctx context.Context, academyID uuid.UUID, codeHash string) (*Invitation, error)
	ListInvitations(ctx context.Context, academyID uuid.UUID) ([]*Invitation, error)
	RevokeInvitation(ctx context.Context, academyID, invitationID uuid.UUID, now time.Time) error
	IncrementInvitationUse(ctx context.Context, academyID, invitationID uuid.UUID) error
	GetUserByID(ctx context.Context, id uuid.UUID) (*User, error)
	GetUserByEmail(ctx context.Context, email string) (*User, error)
	CreateAdultUser(ctx context.Context, u *User) error
	CreateChildProfile(ctx context.Context, u *User) error
	GetChildByUsername(ctx context.Context, academyID uuid.UUID, username string) (*User, error)
	EnsureMembership(ctx context.Context, academyID, userID uuid.UUID) error
	HasActiveMembership(ctx context.Context, academyID, userID uuid.UUID) (bool, error)
	LinkGuardianChild(ctx context.Context, academyID, guardianID, childID uuid.UUID, relationship string) error
	IsGuardianOf(ctx context.Context, academyID, guardianID, childID uuid.UUID) (bool, error)
	ListGuardianChildren(ctx context.Context, academyID, guardianID uuid.UUID) ([]*User, error)
	ListChildGuardianIDs(ctx context.Context, academyID, childID uuid.UUID) ([]uuid.UUID, error)
	UpdateAccountProfile(ctx context.Context, userID uuid.UUID, firstName, lastName string, now time.Time) error
	CreateAuthSession(ctx context.Context, s *AuthSession) error
	GetAuthSessionByRefreshHash(ctx context.Context, academyID uuid.UUID, refreshHash string) (*AuthSession, error)
	RevokeAuthSessionByRefreshHash(ctx context.Context, academyID uuid.UUID, refreshHash string, now time.Time) error
}
