// Package event defines base types for domain events.
package event

import (
	"time"

	"github.com/google/uuid"
)

// Event is the base interface for all domain events.
type Event interface {
	// EventID returns the unique identifier for this event instance.
	EventID() uuid.UUID
	// EventType returns the event type name (e.g., "user.created").
	EventType() string
	// OccurredAt returns when the event occurred.
	OccurredAt() time.Time
	// AggregateID returns the ID of the aggregate that produced this event.
	AggregateID() uuid.UUID
	// TenantID returns the tenant context for this event.
	TenantID() uuid.UUID
}

// Base provides common fields for domain events.
// Embed this in concrete event types.
type Base struct {
	ID          uuid.UUID `json:"id"`
	Type        string    `json:"type"`
	Timestamp   time.Time `json:"timestamp"`
	AggregateId uuid.UUID `json:"aggregate_id"`
	TenantId    uuid.UUID `json:"tenant_id"`
}

// EventID returns the unique identifier for this event instance.
func (b Base) EventID() uuid.UUID { return b.ID }

// EventType returns the event type name.
func (b Base) EventType() string { return b.Type }

// OccurredAt returns when the event occurred.
func (b Base) OccurredAt() time.Time { return b.Timestamp }

// AggregateID returns the ID of the aggregate that produced this event.
func (b Base) AggregateID() uuid.UUID { return b.AggregateId }

// TenantID returns the tenant context for this event.
func (b Base) TenantID() uuid.UUID { return b.TenantId }

// NewBase creates a new event base with the given type and aggregate info.
func NewBase(eventType string, aggregateID, tenantID uuid.UUID) Base {
	return Base{
		ID:          uuid.Must(uuid.NewV7()),
		Type:        eventType,
		Timestamp:   time.Now(),
		AggregateId: aggregateID,
		TenantId:    tenantID,
	}
}
