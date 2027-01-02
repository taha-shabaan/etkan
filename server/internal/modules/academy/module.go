// Package academy is the composition entrypoint for the Academy Bounded Context.
package academy

import (
	"context"
	"errors"
	"fmt"

	academyhttp "github.com/etkan/server/internal/modules/academy/adapters/http"
	"github.com/etkan/server/internal/modules/academy/app"
	"github.com/etkan/server/internal/modules/academy/contracts"
	"github.com/etkan/server/internal/modules/academy/domain"
	"github.com/etkan/server/internal/platform/events/outbox"
	"github.com/etkan/server/internal/shared/contracts/clock"
	"github.com/etkan/server/internal/shared/contracts/iamreader"
	"github.com/etkan/server/internal/shared/contracts/unitofwork"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Module encapsulates the Academy Bounded Context behind a small interface.
type Module struct {
	service *app.Service
	handler *academyhttp.Handler
}

func NewModule(
	repo domain.Repository,
	rbacRepo domain.RBACRepository,
	txManager unitofwork.TxManager,
	outboxWriter outbox.Writer,
	clk clock.Clock,
	baseDomain string,
	authMiddlewares ...gin.HandlerFunc,
) *Module {
	svc := app.NewService(repo, rbacRepo, txManager, outboxWriter, clk, baseDomain)
	return &Module{
		service: svc,
		handler: academyhttp.NewHandler(svc, baseDomain, authMiddlewares...),
	}
}

// Facade returns the narrow cross-context read-only contract.
func (m *Module) Facade() contracts.Facade {
	return m.service
}

// IAMReader returns the read-only permission/role snapshot reader for RequireAuth middleware.
func (m *Module) IAMReader() iamreader.Reader {
	return m.service
}

// MountRoutes attaches Academy HTTP endpoints onto the /api/v1 router group.
func (m *Module) MountRoutes(v1 *gin.RouterGroup) {
	m.handler.Mount(v1)
}

// SubdomainMiddleware exposes the Academy subdomain guard for other tenant-scoped routes.
func (m *Module) SubdomainMiddleware() gin.HandlerFunc {
	return m.handler.ResolveSubdomain()
}

// AssignRoleByCode assigns a built-in Role by code to a member (wired at composition root).
func (m *Module) AssignRoleByCode(ctx context.Context, academyID, userID uuid.UUID, roleCode string) error {
	return m.service.AssignRoleByCode(ctx, academyID, userID, roleCode)
}

// RegisterAcademy creates an Academy and seeds its built-in Roles (wired at composition root for signup).
func (m *Module) RegisterAcademy(ctx context.Context, name, slug, defaultLocale string) (contracts.AcademyView, error) {
	view, err := m.service.RegisterAcademy(ctx, app.RegisterAcademyInput{
		Name:          name,
		Slug:          slug,
		DefaultLocale: defaultLocale,
	})
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrSlugTaken):
			return contracts.AcademyView{}, fmt.Errorf("%w: %v", contracts.ErrAcademySlugTaken, err)
		case errors.Is(err, domain.ErrInvalidName),
			errors.Is(err, domain.ErrInvalidSlug),
			errors.Is(err, domain.ErrReservedSlug),
			errors.Is(err, domain.ErrInvalidLocale):
			return contracts.AcademyView{}, fmt.Errorf("%w: %v", contracts.ErrInvalidAcademy, err)
		default:
			return contracts.AcademyView{}, err
		}
	}
	return view, nil
}

// ConfigureRoster wires the RosterRepository and auth-only middleware for teacher-isolated roster routes.
func (m *Module) ConfigureRoster(repo domain.RosterRepository, requireAuthMW gin.HandlerFunc) {
	m.service.SetRosterRepository(repo)
	m.handler.SetRequireAuth(requireAuthMW)
}

// SetTrustedProxySecret configures the shared secret used by BFF proxies to assert X-Academy-Slug.
func (m *Module) SetTrustedProxySecret(secret string) {
	m.handler.SetTrustedProxySecret(secret)
}
