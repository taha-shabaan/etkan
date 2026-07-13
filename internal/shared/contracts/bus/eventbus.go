// Package bus defines contracts for event publishing and subscription.
package bus

import (
	"context"

	"github.com/etkan/server/internal/shared/domain/event"
)

// EventBus is the contract for publishing and subscribing to domain events.
type EventBus interface {
	// Publish sends events to all registered handlers.
	// Events are processed synchronously in the current transaction.
	Publish(ctx context.Context, events ...event.Event) error

	// Subscribe registers a handler for events of the given type.
	// The handler receives events when Publish is called with matching types.
	Subscribe(eventType string, handler EventHandler)
}

// EventHandler processes a domain event.
type EventHandler func(ctx context.Context, evt event.Event) error

// AsyncEventBus extends EventBus with asynchronous delivery.
// Use this for cross-module communication that shouldn't block the caller.
type AsyncEventBus interface {
	EventBus

	// PublishAsync queues events for background processing.
	// Returns immediately; events are delivered asynchronously.
	PublishAsync(ctx context.Context, events ...event.Event) error
}
