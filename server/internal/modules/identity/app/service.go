package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	academycontracts "github.com/etkan/server/internal/modules/academy/contracts"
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

// AcademyCreator creates a new Academy and seeds its built-in Roles inside the caller's transaction.
type AcademyCreator interface {
	RegisterAcademy(ctx context.Context, name, slug, defaultLocale string) (academycontracts.AcademyView, error)
}

// Service implements Identity Bounded Context use cases and satisfies contracts.Facade.
type Service struct {
	repo           domain.Repository
	txManager      unitofwork.TxManager
	passwordHash   security.PasswordHasher
	tokenHash      security.SecureTokenHasher
	tokenMgr       security.TokenManager
	roleAssigner   RoleAssigner
	academyCreator AcademyCreator
	clock          clock.Clock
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

// SetAcademyCreator wires the Academy creation port at the composition root.
func (s *Service) SetAcademyCreator(ac AcademyCreator) {
	s.academyCreator = ac
}

type SignupAcademyOwnerInput struct {
	AcademyName   string
	AcademySlug   string
	DefaultLocale string
	FirstName     string
	LastName      string
	Email         string
	Password      string
}

type AcademySignupResult struct {
	Academy academycontracts.AcademyView `json:"academy"`
	Auth    AuthResult                   `json:"-"`
	User    contracts.UserView           `json:"user"`
}

// SignupAcademyOwner atomically creates an Academy, seeds its built-in Roles,
// creates (or verifies) the Owner TenantUser, assigns the built-in "owner" role,
// and issues an active HttpOnly-ready session.
func (s *Service) SignupAcademyOwner(ctx context.Context, input SignupAcademyOwnerInput) (AcademySignupResult, error) {
	if s.academyCreator == nil {
		return AcademySignupResult{}, errors.New("academy signup is not configured")
	}
	email, err := domain.NormalizeEmail(input.Email)
	if err != nil {
		return AcademySignupResult{}, err
	}
	firstName := strings.TrimSpace(input.FirstName)
	lastName := strings.TrimSpace(input.LastName)
	if firstName == "" || lastName == "" {
		return AcademySignupResult{}, domain.ErrInvalidName
	}
	if len(strings.TrimSpace(input.Password)) < 8 {
		return AcademySignupResult{}, domain.ErrWeakPassword
	}

	now := s.clock.Now().UTC()
	var (
		academyView academycontracts.AcademyView
		academyID   uuid.UUID
		ownerUser   *domain.User
	)

	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		view, err := s.academyCreator.RegisterAcademy(txCtx, input.AcademyName, input.AcademySlug, input.DefaultLocale)
		if err != nil {
			return err
		}
		parsedID, err := uuid.Parse(view.ID)
		if err != nil {
			return fmt.Errorf("parse academy id: %w", err)
		}
		academyView = view
		academyID = parsedID

		existing, err := s.repo.GetUserByEmail(txCtx, email)
		if err != nil {
			if !errors.Is(err, domain.ErrUserNotFound) {
				return err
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
				CreatedAt:    now,
				UpdatedAt:    now,
			}
			if err := s.repo.CreateAdultUser(txCtx, newUser); err != nil {
				return err
			}
			ownerUser = newUser
		} else {
			if !existing.IsActive() {
				return domain.ErrAccountDisabled
			}
			if existing.PasswordHash == nil || s.passwordHash.Verify(input.Password, *existing.PasswordHash) != nil {
				return domain.ErrInvalidCredentials
			}
			ownerUser = existing
		}

		if err := s.repo.EnsureMembership(txCtx, academyID, ownerUser.ID); err != nil {
			return err
		}
		if s.roleAssigner != nil {
			if err := s.roleAssigner.AssignRoleByCode(txCtx, academyID, ownerUser.ID, "owner"); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return AcademySignupResult{}, err
	}

	authRes, err := s.issueSessionTokens(ctx, academyID, ownerUser, domain.UserTypeTenantUser, []string{"owner"})
	if err != nil {
		return AcademySignupResult{}, err
	}
	return AcademySignupResult{
		Academy: academyView,
		Auth:    authRes,
		User:    authRes.User,
	}, nil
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
	MaxUses   int       `json:"max_uses"`
	ExpiresAt time.Time `json:"expires_at"`
}

type InvitationView struct {
	ID           string     `json:"id"`
	RoleCode     string     `json:"role_code"`
	InvitedEmail *string    `json:"invited_email,omitempty"`
	MaxUses      int        `json:"max_uses"`
	UsedCount    int        `json:"used_count"`
	ExpiresAt    time.Time  `json:"expires_at"`
	RevokedAt    *time.Time `json:"revoked_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
}

func (s *Service) ListInvitations(ctx context.Context, academyID uuid.UUID) ([]InvitationView, error) {
	var out []InvitationView
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		items, err := s.repo.ListInvitations(txCtx, academyID)
		if err != nil {
			return err
		}
		out = make([]InvitationView, 0, len(items))
		for _, inv := range items {
			out = append(out, InvitationView{
				ID:           inv.ID.String(),
				RoleCode:     inv.RoleCode,
				InvitedEmail: inv.InvitedEmail,
				MaxUses:      inv.MaxUses,
				UsedCount:    inv.UsedCount,
				ExpiresAt:    inv.ExpiresAt,
				RevokedAt:    inv.RevokedAt,
				CreatedAt:    inv.CreatedAt,
			})
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) RevokeInvitation(ctx context.Context, academyID, invitationID uuid.UUID) error {
	return s.withinTx(ctx, func(txCtx context.Context) error {
		return s.repo.RevokeInvitation(txCtx, academyID, invitationID, s.clock.Now())
	})
}

type SelfRegisterInput struct {
	AcademyID             uuid.UUID
	AllowSelfRegistration bool
	RoleCode              string
	Email                 string
	Password              string
	FirstName             string
	LastName              string
}

// SelfRegister lets an Adult Student or Guardian self-register on an Academy subdomain
// when the Academy has allow_self_registration enabled.
func (s *Service) SelfRegister(ctx context.Context, input SelfRegisterInput) (AuthResult, error) {
	if !input.AllowSelfRegistration {
		return AuthResult{}, domain.ErrSelfRegistrationDisabled
	}
	roleCode := strings.ToLower(strings.TrimSpace(input.RoleCode))
	if roleCode != "student" && roleCode != "guardian" {
		return AuthResult{}, domain.ErrInvalidSelfRegistrationRole
	}
	email, err := domain.NormalizeEmail(input.Email)
	if err != nil {
		return AuthResult{}, err
	}
	firstName := strings.TrimSpace(input.FirstName)
	lastName := strings.TrimSpace(input.LastName)
	if firstName == "" || lastName == "" {
		return AuthResult{}, domain.ErrInvalidName
	}
	if len(strings.TrimSpace(input.Password)) < 8 {
		return AuthResult{}, domain.ErrWeakPassword
	}

	now := s.clock.Now().UTC()
	var registeredUser *domain.User

	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		existing, err := s.repo.GetUserByEmail(txCtx, email)
		if err != nil {
			if !errors.Is(err, domain.ErrUserNotFound) {
				return err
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
				CreatedAt:    now,
				UpdatedAt:    now,
			}
			if err := s.repo.CreateAdultUser(txCtx, newUser); err != nil {
				return err
			}
			registeredUser = newUser
		} else {
			if !existing.IsActive() {
				return domain.ErrAccountDisabled
			}
			if existing.PasswordHash == nil || s.passwordHash.Verify(input.Password, *existing.PasswordHash) != nil {
				return domain.ErrInvalidCredentials
			}
			registeredUser = existing
		}

		if err := s.repo.EnsureMembership(txCtx, input.AcademyID, registeredUser.ID); err != nil {
			return err
		}
		if s.roleAssigner != nil {
			if err := s.roleAssigner.AssignRoleByCode(txCtx, input.AcademyID, registeredUser.ID, roleCode); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return AuthResult{}, err
	}

	return s.issueSessionTokens(ctx, input.AcademyID, registeredUser, domain.UserTypeTenantUser, []string{roleCode})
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
		MaxUses:   inv.MaxUses,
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

const (
	AccessTokenTTL  = 15 * time.Minute
	RefreshTokenTTL = 7 * 24 * time.Hour
)

type AuthResult struct {
	AccessToken  string             `json:"access_token"`
	RefreshToken string             `json:"-"`
	User         contracts.UserView `json:"user"`
}

func (s *Service) issueSessionTokens(ctx context.Context, academyID uuid.UUID, u *domain.User, userType string, roles []string) (AuthResult, error) {
	accessToken, err := s.tokenMgr.IssueAccessToken(security.AccessTokenParams{
		UserID:   u.ID,
		TenantID: academyID,
		UserType: userType,
		Roles:    roles,
	})
	if err != nil {
		return AuthResult{}, err
	}
	rawRefresh, err := s.tokenHash.RandomHex(32)
	if err != nil {
		return AuthResult{}, fmt.Errorf("generate refresh token: %w", err)
	}
	now := s.clock.Now().UTC()
	session := &domain.AuthSession{
		ID:          uuid.Must(uuid.NewV7()),
		AcademyID:   academyID,
		UserID:      u.ID,
		RefreshHash: s.tokenHash.HashOpaqueToken(rawRefresh),
		ExpiresAt:   now.Add(RefreshTokenTTL),
		CreatedAt:   now,
	}
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		return s.repo.CreateAuthSession(txCtx, session)
	}); err != nil {
		return AuthResult{}, err
	}
	return AuthResult{
		AccessToken:  accessToken,
		RefreshToken: rawRefresh,
		User:         toUserView(u),
	}, nil
}

func (s *Service) LoginAdult(ctx context.Context, academyID uuid.UUID, rawEmail, rawPassword string) (AuthResult, error) {
	email, err := domain.NormalizeEmail(rawEmail)
	if err != nil {
		return AuthResult{}, domain.ErrInvalidCredentials
	}
	var user *domain.User
	var hasMembership bool
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		var err error
		user, err = s.repo.GetUserByEmail(txCtx, email)
		if err != nil {
			return err
		}
		if user.IsChild || !user.IsActive() {
			return nil
		}
		hasMembership, err = s.repo.HasActiveMembership(txCtx, academyID, user.ID)
		return err
	}); err != nil {
		return AuthResult{}, domain.ErrInvalidCredentials
	}
	// Check active status & Academy membership BEFORE bcrypt verify so disabled/foreign accounts never act as a password oracle.
	if user.IsChild || !user.IsActive() {
		return AuthResult{}, domain.ErrAccountDisabled
	}
	if !hasMembership {
		return AuthResult{}, domain.ErrInvalidCredentials
	}
	if user.PasswordHash == nil || s.passwordHash.Verify(rawPassword, *user.PasswordHash) != nil {
		return AuthResult{}, domain.ErrInvalidCredentials
	}
	return s.issueSessionTokens(ctx, academyID, user, domain.UserTypeTenantUser, nil)
}

func (s *Service) RefreshSession(ctx context.Context, academyID uuid.UUID, rawRefreshToken string) (AuthResult, error) {
	trimmed := strings.TrimSpace(rawRefreshToken)
	if trimmed == "" {
		return AuthResult{}, domain.ErrInvalidCredentials
	}
	refreshHash := s.tokenHash.HashOpaqueToken(trimmed)
	now := s.clock.Now().UTC()

	var (
		user     *domain.User
		userType string
		roles    []string
	)
	newRawRefresh, err := s.tokenHash.RandomHex(32)
	if err != nil {
		return AuthResult{}, fmt.Errorf("generate rotated refresh token: %w", err)
	}

	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		sess, err := s.repo.GetAuthSessionByRefreshHash(txCtx, academyID, refreshHash)
		if err != nil {
			return domain.ErrInvalidCredentials
		}
		if !sess.IsValid(now) {
			return domain.ErrInvalidCredentials
		}
		u, err := s.repo.GetUserByID(txCtx, sess.UserID)
		if err != nil {
			return domain.ErrInvalidCredentials
		}
		if !u.IsActive() {
			return domain.ErrAccountDisabled
		}
		active, err := s.repo.HasActiveMembership(txCtx, academyID, u.ID)
		if err != nil {
			return err
		}
		if !active {
			return domain.ErrAccountDisabled
		}
		if err := s.repo.RevokeAuthSessionByRefreshHash(txCtx, academyID, refreshHash, now); err != nil {
			return err
		}
		rotated := &domain.AuthSession{
			ID:          uuid.Must(uuid.NewV7()),
			AcademyID:   academyID,
			UserID:      u.ID,
			RefreshHash: s.tokenHash.HashOpaqueToken(newRawRefresh),
			ExpiresAt:   now.Add(RefreshTokenTTL),
			CreatedAt:   now,
		}
		if err := s.repo.CreateAuthSession(txCtx, rotated); err != nil {
			return err
		}
		user = u
		if u.IsChild {
			userType = domain.UserTypeChildProfile
			roles = []string{"student"}
		} else {
			userType = domain.UserTypeTenantUser
		}
		return nil
	}); err != nil {
		return AuthResult{}, err
	}

	accessToken, err := s.tokenMgr.IssueAccessToken(security.AccessTokenParams{
		UserID:   user.ID,
		TenantID: academyID,
		UserType: userType,
		Roles:    roles,
	})
	if err != nil {
		return AuthResult{}, err
	}
	return AuthResult{
		AccessToken:  accessToken,
		RefreshToken: newRawRefresh,
		User:         toUserView(user),
	}, nil
}

func (s *Service) LogoutSession(ctx context.Context, academyID uuid.UUID, rawRefreshToken string) error {
	trimmed := strings.TrimSpace(rawRefreshToken)
	if trimmed == "" {
		return nil
	}
	refreshHash := s.tokenHash.HashOpaqueToken(trimmed)
	err := s.withinTx(ctx, func(txCtx context.Context) error {
		return s.repo.RevokeAuthSessionByRefreshHash(txCtx, academyID, refreshHash, s.clock.Now().UTC())
	})
	if errors.Is(err, domain.ErrInvalidCredentials) {
		return nil
	}
	return err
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

	return s.issueSessionTokens(ctx, input.AcademyID, joinedUser, domain.UserTypeTenantUser, []string{roleCode})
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

	return s.issueSessionTokens(ctx, academyID, child, domain.UserTypeChildProfile, []string{"student"})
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

	return s.issueSessionTokens(ctx, academyID, child, domain.UserTypeChildProfile, []string{"student"})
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

func (s *Service) ListChildIDsByGuardian(ctx context.Context, academyID, guardianID uuid.UUID) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		children, err := s.repo.ListGuardianChildren(txCtx, academyID, guardianID)
		if err != nil {
			return err
		}
		ids = make([]uuid.UUID, 0, len(children))
		for _, c := range children {
			ids = append(ids, c.ID)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return ids, nil
}

func (s *Service) ListGuardianIDsByChild(ctx context.Context, academyID, childID uuid.UUID) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		var err error
		ids, err = s.repo.ListChildGuardianIDs(txCtx, academyID, childID)
		return err
	}); err != nil {
		return nil, err
	}
	return ids, nil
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
