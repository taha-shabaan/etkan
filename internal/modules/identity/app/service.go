package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/etkan/server/internal/modules/identity/contracts"
	"github.com/etkan/server/internal/modules/identity/domain"
	"github.com/etkan/server/internal/shared/contracts/clock"
	"github.com/etkan/server/internal/shared/contracts/security"
	"github.com/etkan/server/internal/shared/contracts/unitofwork"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// RoleAssigner assigns a built-in Role by code to a member inside an Academy.
// Wired at the composition root so Identity never imports Academy internals.
type RoleAssigner interface {
	AssignRoleByCode(ctx context.Context, academyID, userID uuid.UUID, roleCode string) error
}

// Service implements Identity Bounded Context use cases and satisfies contracts.Facade.
type Service struct {
	repo         domain.Repository
	txManager    unitofwork.TxManager
	passwordHash security.PasswordHasher
	tokenHash    security.SecureTokenHasher
	tokenMgr     security.TokenManager
	roleAssigner RoleAssigner
	clock        clock.Clock
}

var _ contracts.Facade = (*Service)(nil)

func NewService(
	repo domain.Repository,
	txManager unitofwork.TxManager,
	passwordHash security.PasswordHasher,
	tokenHash security.SecureTokenHasher,
	tokenMgr security.TokenManager,
	roleAssigner RoleAssigner,
	clk clock.Clock,
) *Service {
	return &Service{
		repo:         repo,
		txManager:    txManager,
		passwordHash: passwordHash,
		tokenHash:    tokenHash,
		tokenMgr:     tokenMgr,
		roleAssigner: roleAssigner,
		clock:        clk,
	}
}

func (s *Service) withinTx(ctx context.Context, fn func(context.Context) error) error {
	if s.txManager != nil {
		return s.txManager.WithinTx(ctx, fn)
	}
	return fn(ctx)
}

type CreateInvitationInput struct {
	AcademyID    uuid.UUID
	AcademyHost  string
	CreatedBy    uuid.UUID
	RoleCode     string
	InvitedEmail string
	MaxUses      int
	ExpiresIn    time.Duration
}

type InvitationResult struct {
	ID        string    `json:"id"`
	Code      string    `json:"code"`
	JoinURL   string    `json:"join_url"`
	RoleCode  string    `json:"role_code"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (s *Service) CreateInvitation(ctx context.Context, input CreateInvitationInput) (InvitationResult, error) {
	rawCode, err := s.tokenHash.RandomHex(16)
	if err != nil {
		return InvitationResult{}, fmt.Errorf("generate invite code: %w", err)
	}
	codeHash := s.tokenHash.HashOpaqueToken(rawCode)
	ttl := input.ExpiresIn
	if ttl <= 0 {
		ttl = 7 * 24 * time.Hour
	}
	now := s.clock.Now()
	inv, err := domain.NewInvitation(
		input.AcademyID,
		input.CreatedBy,
		codeHash,
		input.RoleCode,
		input.InvitedEmail,
		input.MaxUses,
		now.Add(ttl),
		now,
	)
	if err != nil {
		return InvitationResult{}, err
	}
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		return s.repo.CreateInvitation(txCtx, inv)
	}); err != nil {
		return InvitationResult{}, err
	}
	return InvitationResult{
		ID:        inv.ID.String(),
		Code:      rawCode,
		JoinURL:   fmt.Sprintf("https://%s/join/%s", input.AcademyHost, rawCode),
		RoleCode:  inv.RoleCode,
		ExpiresAt: inv.ExpiresAt,
	}, nil
}

type JoinByInvitationInput struct {
	AcademyID uuid.UUID
	Code      string
	Email     string
	Password  string
	FirstName string
	LastName  string
}

type AuthResult struct {
	AccessToken string             `json:"access_token"`
	User        contracts.UserView `json:"user"`
}

func (s *Service) JoinByInvitation(ctx context.Context, input JoinByInvitationInput) (AuthResult, error) {
	email, err := domain.NormalizeEmail(input.Email)
	if err != nil {
		return AuthResult{}, err
	}
	codeHash := s.tokenHash.HashOpaqueToken(strings.TrimSpace(input.Code))
	now := s.clock.Now()

	var joinedUser *domain.User
	var roleCode string

	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		inv, err := s.repo.GetInvitationByCodeHash(txCtx, input.AcademyID, codeHash)
		if err != nil {
			return err
		}
		if err := inv.Redeem(input.AcademyID, email, now); err != nil {
			return err
		}
		roleCode = inv.RoleCode

		existing, err := s.repo.GetUserByEmail(txCtx, email)
		if err != nil {
			if !errors.Is(err, domain.ErrUserNotFound) {
				return err
			}
			firstName := strings.TrimSpace(input.FirstName)
			lastName := strings.TrimSpace(input.LastName)
			if firstName == "" || lastName == "" {
				return domain.ErrInvalidName
			}
			pwHash, err := s.passwordHash.Hash(input.Password)
			if err != nil {
				return err
			}
			newUser := &domain.User{
				ID:           uuid.Must(uuid.NewV7()),
				Email:        &email,
				PasswordHash: &pwHash,
				FirstName:    firstName,
				LastName:     lastName,
				Status:       domain.UserStatusActive,
				IsChild:      false,
				CreatedAt:    now.UTC(),
				UpdatedAt:    now.UTC(),
			}
			if err := s.repo.CreateAdultUser(txCtx, newUser); err != nil {
				return err
			}
			joinedUser = newUser
		} else {
			// Existing email identity joins another Academy (multi-Academy membership!).
			if !existing.IsActive() {
				return domain.ErrAccountDisabled
			}
			if existing.PasswordHash == nil || s.passwordHash.Verify(input.Password, *existing.PasswordHash) != nil {
				return domain.ErrInvalidCredentials
			}
			joinedUser = existing
		}

		if err := s.repo.EnsureMembership(txCtx, input.AcademyID, joinedUser.ID); err != nil {
			return err
		}
		if s.roleAssigner != nil {
			if err := s.roleAssigner.AssignRoleByCode(txCtx, input.AcademyID, joinedUser.ID, roleCode); err != nil {
				return err
			}
		}
		return s.repo.IncrementInvitationUse(txCtx, input.AcademyID, inv.ID)
	}); err != nil {
		return AuthResult{}, err
	}

	token, err := s.tokenMgr.IssueAccessToken(security.AccessTokenParams{
		UserID:   joinedUser.ID,
		TenantID: input.AcademyID,
		UserType: domain.UserTypeTenantUser,
		Roles:    []string{roleCode},
	})
	if err != nil {
		return AuthResult{}, err
	}
	return AuthResult{
		AccessToken: token,
		User:        toUserView(joinedUser),
	}, nil
}

type CreateChildProfileInput struct {
	AcademyID    uuid.UUID
	GuardianID   uuid.UUID
	FirstName    string
	LastName     string
	Username     string
	PIN          string
	Relationship string
}

func (s *Service) CreateChildProfile(ctx context.Context, input CreateChildProfileInput) (contracts.UserView, error) {
	firstName := strings.TrimSpace(input.FirstName)
	lastName := strings.TrimSpace(input.LastName)
	if firstName == "" || lastName == "" {
		return contracts.UserView{}, domain.ErrInvalidName
	}
	username, err := domain.NormalizeChildUsername(input.Username)
	if err != nil {
		return contracts.UserView{}, err
	}
	if err := domain.ValidateChildPIN(input.PIN); err != nil {
		return contracts.UserView{}, err
	}
	pinBytes, err := bcrypt.GenerateFromPassword([]byte(strings.TrimSpace(input.PIN)), bcrypt.DefaultCost)
	if err != nil {
		return contracts.UserView{}, err
	}
	pinHash := string(pinBytes)

	now := s.clock.Now().UTC()
	childAcademyID := input.AcademyID
	guardianID := input.GuardianID
	child := &domain.User{
		ID:                uuid.Must(uuid.NewV7()),
		FirstName:         firstName,
		LastName:          lastName,
		Status:            domain.UserStatusActive,
		IsChild:           true,
		ChildAcademyID:    &childAcademyID,
		Username:          &username,
		PINHash:           &pinHash,
		PrimaryGuardianID: &guardianID,
		CreatedAt:         now,
		UpdatedAt:         now,
	}

	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		guardian, err := s.repo.GetUserByID(txCtx, input.GuardianID)
		if err != nil {
			return err
		}
		if guardian.IsChild {
			return domain.ErrChildSettingsForbidden
		}
		if !guardian.IsActive() {
			return domain.ErrAccountDisabled
		}
		isMember, err := s.repo.HasActiveMembership(txCtx, input.AcademyID, input.GuardianID)
		if err != nil {
			return err
		}
		if !isMember {
			return domain.ErrGuardianNotLinked
		}
		if err := s.repo.CreateChildProfile(txCtx, child); err != nil {
			return err
		}
		if err := s.repo.EnsureMembership(txCtx, input.AcademyID, child.ID); err != nil {
			return err
		}
		if s.roleAssigner != nil {
			if err := s.roleAssigner.AssignRoleByCode(txCtx, input.AcademyID, child.ID, "student"); err != nil {
				return err
			}
		}
		return s.repo.LinkGuardianChild(txCtx, input.AcademyID, input.GuardianID, child.ID, input.Relationship)
	}); err != nil {
		return contracts.UserView{}, err
	}
	return toUserView(child), nil
}

func (s *Service) SignInChildWithPIN(ctx context.Context, academyID uuid.UUID, rawUsername, rawPIN string) (AuthResult, error) {
	username, err := domain.NormalizeChildUsername(rawUsername)
	if err != nil {
		return AuthResult{}, domain.ErrInvalidCredentials
	}
	var child *domain.User
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		var err error
		child, err = s.repo.GetChildByUsername(txCtx, academyID, username)
		return err
	}); err != nil {
		return AuthResult{}, domain.ErrInvalidCredentials
	}
	// Check active status BEFORE comparing PIN hash so disabled accounts never act as a PIN oracle.
	if !child.IsActive() {
		return AuthResult{}, domain.ErrAccountDisabled
	}
	if child.PINHash == nil || bcrypt.CompareHashAndPassword([]byte(*child.PINHash), []byte(strings.TrimSpace(rawPIN))) != nil {
		return AuthResult{}, domain.ErrInvalidCredentials
	}

	token, err := s.tokenMgr.IssueAccessToken(security.AccessTokenParams{
		UserID:   child.ID,
		TenantID: academyID,
		UserType: domain.UserTypeChildProfile,
		Roles:    []string{"student"},
	})
	if err != nil {
		return AuthResult{}, err
	}
	return AuthResult{
		AccessToken: token,
		User:        toUserView(child),
	}, nil
}

func (s *Service) ListGuardianChildren(ctx context.Context, academyID, guardianID uuid.UUID) ([]contracts.UserView, error) {
	var children []*domain.User
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		var err error
		children, err = s.repo.ListGuardianChildren(txCtx, academyID, guardianID)
		return err
	}); err != nil {
		return nil, err
	}
	out := make([]contracts.UserView, 0, len(children))
	for _, c := range children {
		out = append(out, toUserView(c))
	}
	return out, nil
}

func (s *Service) SwitchToChildProfile(ctx context.Context, academyID, guardianID, childID uuid.UUID) (AuthResult, error) {
	var child *domain.User
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		linked, err := s.repo.IsGuardianOf(txCtx, academyID, guardianID, childID)
		if err != nil {
			return err
		}
		if !linked {
			return domain.ErrGuardianNotLinked
		}
		child, err = s.repo.GetUserByID(txCtx, childID)
		if err != nil {
			return err
		}
		if !child.IsActive() {
			return domain.ErrAccountDisabled
		}
		return nil
	}); err != nil {
		return AuthResult{}, err
	}

	token, err := s.tokenMgr.IssueAccessToken(security.AccessTokenParams{
		UserID:   child.ID,
		TenantID: academyID,
		UserType: domain.UserTypeChildProfile,
		Roles:    []string{"student"},
	})
	if err != nil {
		return AuthResult{}, err
	}
	return AuthResult{
		AccessToken: token,
		User:        toUserView(child),
	}, nil
}

func (s *Service) UpdateAccountSettings(ctx context.Context, userID uuid.UUID, userType, firstName, lastName string) error {
	if userType == domain.UserTypeChildProfile {
		return domain.ErrChildSettingsForbidden
	}
	fn := strings.TrimSpace(firstName)
	ln := strings.TrimSpace(lastName)
	if fn == "" || ln == "" {
		return domain.ErrInvalidName
	}
	return s.withinTx(ctx, func(txCtx context.Context) error {
		u, err := s.repo.GetUserByID(txCtx, userID)
		if err != nil {
			return err
		}
		if u.IsChild {
			return domain.ErrChildSettingsForbidden
		}
		return s.repo.UpdateAccountProfile(txCtx, userID, fn, ln, s.clock.Now())
	})
}

func (s *Service) GetUserByID(ctx context.Context, userID uuid.UUID) (contracts.UserView, error) {
	u, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return contracts.UserView{}, err
	}
	return toUserView(u), nil
}

func (s *Service) IsGuardianOf(ctx context.Context, academyID, guardianID, childID uuid.UUID) (bool, error) {
	return s.repo.IsGuardianOf(ctx, academyID, guardianID, childID)
}

func toUserView(u *domain.User) contracts.UserView {
	return contracts.UserView{
		ID:        u.ID.String(),
		Email:     u.Email,
		Username:  u.Username,
		FirstName: u.FirstName,
		LastName:  u.LastName,
		IsChild:   u.IsChild,
		Status:    u.Status,
	}
}
