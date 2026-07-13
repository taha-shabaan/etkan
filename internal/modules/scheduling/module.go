package scheduling

import (
	"github.com/etkan/server/internal/modules/scheduling/application"
	"github.com/etkan/server/internal/modules/scheduling/contracts"
)

type Module struct {
	service *application.Service
}

func NewModule(repo application.Repository) *Module {
	return &Module{service: application.NewService(repo)}
}

func (m *Module) Facade() contracts.Facade {
	return m.service
}
