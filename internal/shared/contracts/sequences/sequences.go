// Package sequences defines tenant number-sequence allocation for documents.
package sequences

import (
	"context"

	"github.com/google/uuid"
)

// Allocator reserves the next human-readable document number for an entity type.
// Implementations must honor context-scoped transactions (TxFromContext) when used
// inside cross-module orchestration.
type Allocator interface {
	Ensure(ctx context.Context, tenantID uuid.UUID, entityType, prefix string, padding int) error
	Next(ctx context.Context, tenantID uuid.UUID, entityType string) (string, error)
}
