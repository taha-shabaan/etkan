// Package entity provides base types for domain entities.
package entity

import (
	"time"

	"github.com/google/uuid"
)

// Base provides common fields for all domain entities.
// Matches the database convention: id, created_at, updated_at, deleted_at, version.
type Base struct {
	ID        uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time
	DeletedAt *time.Time
	Version   int
}

// IsDeleted returns true if the entity has been soft-deleted.
func (b Base) IsDeleted() bool {
	return b.DeletedAt != nil
}

// IsZeroID returns true if the entity ID is unset.
func (b Base) IsZeroID() bool {
	return b.ID == uuid.Nil
}
