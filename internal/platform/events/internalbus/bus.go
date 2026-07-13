package internalbus

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"github.com/etkan/server/internal/shared/contracts/bus"
	"github.com/etkan/server/internal/shared/domain/event"
)

// Bus is an in-process synchronous event bus.
type Bus struct {
	mu       sync.RWMutex
	handlers map[string][]bus.EventHandler
	logger   *slog.Logger
}

var _ bus.EventBus = (*Bus)(nil)

// New creates a new event bus.
func New(logger *slog.Logger) *Bus {
	return &Bus{
		handlers: make(map[string][]bus.EventHandler),
		logger:   logger,
	}
}

// Publish implements bus.EventBus.
func (b *Bus) Publish(ctx context.Context, events ...event.Event) error {
	for _, evt := range events {
		if evt == nil {
			continue
		}
		t := evt.EventType()
		b.mu.RLock()
		handlers := append([]bus.EventHandler(nil), b.handlers[t]...)
		b.mu.RUnlock()
		for _, h := range handlers {
			if h == nil {
				continue
			}
			if err := h(ctx, evt); err != nil {
				if b.logger != nil {
					b.logger.ErrorContext(ctx, "event handler failed",
						"event_type", t,
						"event_id", evt.EventID(),
						"error", err,
					)
				}
				return fmt.Errorf("handler for %s: %w", t, err)
			}
		}
	}
	return nil
}

// Subscribe implements bus.EventBus.
func (b *Bus) Subscribe(eventType string, handler bus.EventHandler) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.handlers[eventType] = append(b.handlers[eventType], handler)
}
