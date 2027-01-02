package app

import (
	"context"
	"errors"
	"strings"

	"github.com/etkan/server/internal/modules/academy/contracts"
	"github.com/etkan/server/internal/modules/academy/domain"
	"github.com/etkan/server/internal/platform/events/outbox"
	"github.com/etkan/server/internal/shared/contracts/clock"
	"github.com/etkan/server/internal/shared/contracts/iamreader"
	"github.com/etkan/server/internal/shared/contracts/unitofwork"
	"github.com/etkan/server/internal/shared/kernel/tenant"
	"github.com/google/uuid"
)

const DefaultBaseDomain = "etkan.com"

// Service implements Academy Bounded Context use cases and satisfies contracts.Facade.
type Service struct {
	repo       domain.Repository
	rbacRepo   domain.RBACRepository
	rosterRepo domain.RosterRepository
	txManager  unitofwork.TxManager
	outbox     outbox.Writer
	clock      clock.Clock
	baseDomain string
}

var (
	_ contracts.Facade = (*Service)(nil)
	_ iamreader.Reader = (*Service)(nil)
)

func NewService(
	repo domain.Repository,
	rbacRepo domain.RBACRepository,
	txManager unitofwork.TxManager,
	outboxWriter outbox.Writer,
	clk clock.Clock,
	baseDomain string,
) *Service {
	bd := strings.ToLower(strings.TrimSpace(baseDomain))
	if bd == "" {
		bd = DefaultBaseDomain
	}
	return &Service{
		repo:       repo,
		rbacRepo:   rbacRepo,
		txManager:  txManager,
		outbox:     outboxWriter,
		clock:      clk,
		baseDomain: bd,
	}
}

// RegisterAcademyInput carries the command payload for registering a new Academy.
type RegisterAcademyInput struct {
	Name          string
	Slug          string
	DefaultLocale string
}

func (s *Service) RegisterAcademy(ctx context.Context, input RegisterAcademyInput) (contracts.AcademyView, error) {
	now := s.clock.Now()
	a, err := domain.NewAcademy(input.Name, input.Slug, input.DefaultLocale, now)
	if err != nil {
		return contracts.AcademyView{}, err
	}

	writeFn := func(txCtx context.Context) error {
		if err := s.repo.Create(txCtx, a); err != nil {
			return err
		}
		if s.rbacRepo != nil {
			builtIns := domain.DefaultBuiltInRoles(a.ID, now)
			if err := s.rbacRepo.SeedRoles(txCtx, builtIns); err != nil {
				return err
			}
		}
		if s.outbox != nil {
			if err := s.outbox.Append(txCtx, "academy", a.PullEvents()...); err != nil {
				return err
			}
		}
		return nil
	}

	if err := s.withinTx(ctx, writeFn); err != nil {
		return contracts.AcademyView{}, err
	}
	return s.toView(a), nil
}

func (s *Service) withinTx(ctx context.Context, fn func(context.Context) error) error {
	if s.txManager != nil {
		return s.txManager.WithinTx(ctx, fn)
	}
	return fn(ctx)
}

func (s *Service) GetByID(ctx context.Context, academyID string) (contracts.AcademyView, error) {
	parsed, err := uuid.Parse(strings.TrimSpace(academyID))
	if err != nil {
		return contracts.AcademyView{}, domain.ErrNotFound
	}
	a, err := s.repo.GetByID(ctx, parsed)
	if err != nil {
		return contracts.AcademyView{}, err
	}
	return s.toView(a), nil
}

func (s *Service) ResolveSlug(ctx context.Context, rawSlug string) (contracts.AcademyView, error) {
	slug, err := domain.NewSlug(rawSlug)
	if err != nil {
		return contracts.AcademyView{}, domain.ErrNotFound
	}
	a, err := s.repo.GetBySlug(ctx, slug)
	if err != nil {
		return contracts.AcademyView{}, err
	}
	return s.toView(a), nil
}

func (s *Service) GetClassGroupSnapshot(ctx context.Context, academyID, groupID string) (contracts.ClassGroupSnapshot, error) {
	acUUID, err := uuid.Parse(strings.TrimSpace(academyID))
	if err != nil {
		return contracts.ClassGroupSnapshot{}, contracts.ErrClassGroupNotFound
	}
	cgUUID, err := uuid.Parse(strings.TrimSpace(groupID))
	if err != nil {
		return contracts.ClassGroupSnapshot{}, contracts.ErrClassGroupNotFound
	}
	if s.rosterRepo == nil {
		return contracts.ClassGroupSnapshot{}, contracts.ErrClassGroupNotFound
	}
	var snap contracts.ClassGroupSnapshot
	scopedCtx := tenant.WithTenantID(ctx, acUUID.String())
	if err := s.withinTx(scopedCtx, func(txCtx context.Context) error {
		cg, err := s.rosterRepo.GetClassGroupByID(txCtx, acUUID, cgUUID)
		if err != nil {
			if errors.Is(err, domain.ErrClassGroupNotFound) {
				return contracts.ErrClassGroupNotFound
			}
			return err
		}
		studentIDs, err := s.rosterRepo.ListGroupStudentIDs(txCtx, acUUID, cgUUID)
		if err != nil {
			return err
		}
		ids := make([]string, 0, len(studentIDs))
		for _, id := range studentIDs {
			ids = append(ids, id.String())
		}
		snap = contracts.ClassGroupSnapshot{
			ID:         cg.ID.String(),
			AcademyID:  cg.AcademyID.String(),
			Name:       cg.Name,
			Subject:    cg.SubjectCode,
			TeacherID:  cg.TeacherID.String(),
			Status:     string(cg.Status),
			StudentIDs: ids,
		}
		return nil
	}); err != nil {
		return contracts.ClassGroupSnapshot{}, err
	}
	return snap, nil
}

// UpdateSelfRegistration toggles public Student/Guardian self-registration for an Academy.
func (s *Service) UpdateSelfRegistration(ctx context.Context, academyID uuid.UUID, allowed bool) (contracts.AcademyView, error) {
	var updated *domain.Academy
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		a, err := s.repo.GetByID(txCtx, academyID)
		if err != nil {
			return err
		}
		a.SetSelfRegistration(allowed, s.clock.Now())
		if err := s.repo.Save(txCtx, a); err != nil {
			return err
		}
		updated = a
		return nil
	}); err != nil {
		return contracts.AcademyView{}, err
	}
	return s.toView(updated), nil
}

func (s *Service) toView(a *domain.Academy) contracts.AcademyView {
	return contracts.AcademyView{
		ID:                    a.ID.String(),
		Name:                  a.Name,
		Slug:                  a.Slug.String(),
		Subdomain:             a.Slug.String() + "." + s.baseDomain,
		Plan:                  a.Plan,
		Status:                string(a.Status),
		DefaultLocale:         a.DefaultLocale.String(),
		Direction:             a.DefaultLocale.Direction(),
		AllowSelfRegistration: a.AllowSelfRegistration,
	}
}
