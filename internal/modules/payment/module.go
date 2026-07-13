package payment

import (
	"github.com/etkan/server/internal/modules/payment/application"
	"github.com/etkan/server/internal/modules/payment/contracts"
	"github.com/etkan/server/internal/modules/payment/domain"
)

type Module struct {
	service *application.Service
}

func NewModule(providers map[string]domain.Provider) *Module {
	registry := domain.NewProviderRegistry(providers)
	return &Module{service: application.NewService(registry)}
}

func (m *Module) Facade() contracts.Facade {
	return m.service
}
