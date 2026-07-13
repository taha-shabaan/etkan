package module

import (
	"context"
)

// Module is the base contract every bounded context must implement.
type Module interface {
	Name() string
	Init(ctx context.Context) error
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
	HealthCheck(ctx context.Context) error
}

// Router is a generic HTTP router abstraction (Chi / Gin / Fiber...)
type Router interface {
	GET(path string, handler HandlerFunc)
	POST(path string, handler HandlerFunc)
	PUT(path string, handler HandlerFunc)
	DELETE(path string, handler HandlerFunc)
	Group(prefix string, fn func(r Router))
}

// HandlerFunc is a generic handler abstraction
type HandlerFunc func(ctx Context)

// Context is a generic request context abstraction
type Context interface {
	Param(key string) string
	Query(key string) string
	BindJSON(obj any) error
	JSON(code int, obj any)
	RequestContext() context.Context
}

// HTTPModule extends Module with HTTP route registration.
type HTTPModule interface {
	Module
	RegisterRoutes(router Router)
}

// EventModule extends Module with event handler registration.
type EventModule interface {
	Module
	RegisterHandlers(bus EventBus)
}

// EventBus is a placeholder interface for the in-process event bus.
type EventBus interface{}