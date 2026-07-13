package module

import (
	"context"
	"fmt"
	"log/slog"
)

// Registry manages module lifecycle in dependency order.
type Registry struct {
	modules []Module
	logger  *slog.Logger
}

// NewRegistry creates a new module registry with the given logger and modules.
func NewRegistry(logger *slog.Logger, modules ...Module) *Registry {
	return &Registry{
		modules: modules,
		logger:  logger,
	}
}

// InitAll initializes all registered modules in order.
func (r *Registry) InitAll(ctx context.Context) error {
	for _, m := range r.modules {
		r.logger.Info("initializing module", "module", m.Name())
		if err := m.Init(ctx); err != nil {
			return fmt.Errorf("init module %s: %w", m.Name(), err)
		}
	}
	return nil
}

// StartAll starts all registered modules in order.
func (r *Registry) StartAll(ctx context.Context) error {
	for _, m := range r.modules {
		r.logger.Info("starting module", "module", m.Name())
		if err := m.Start(ctx); err != nil {
			return fmt.Errorf("start module %s: %w", m.Name(), err)
		}
	}
	return nil
}

// StopAll stops modules in reverse dependency order.
func (r *Registry) StopAll(ctx context.Context) {
	for i := len(r.modules) - 1; i >= 0; i-- {
		m := r.modules[i]
		r.logger.Info("stopping module", "module", m.Name())
		if err := m.Stop(ctx); err != nil {
			r.logger.Error("failed to stop module", "module", m.Name(), "error", err)
		}
	}
}

// HealthCheckAll returns a map of module name to health-check error (nil means healthy).
func (r *Registry) HealthCheckAll(ctx context.Context) map[string]error {
	results := make(map[string]error, len(r.modules))
	for _, m := range r.modules {
		results[m.Name()] = m.HealthCheck(ctx)
	}
	return results
}

// HTTPModules returns only the modules that implement HTTPModule.
func (r *Registry) HTTPModules() []HTTPModule {
	var out []HTTPModule
	for _, m := range r.modules {
		if hm, ok := m.(HTTPModule); ok {
			out = append(out, hm)
		}
	}
	return out
}
