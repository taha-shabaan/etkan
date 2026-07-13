// Package idgen provides ID generation implementations.
package idgen

import (
	"log/slog"

	"github.com/google/uuid"

	"github.com/etkan/server/internal/shared/contracts/idgen"
)

// UUIDGenerator produces UUID v7 identifiers (time-sortable).
type UUIDGenerator struct {
	logger *slog.Logger
}

// Compile-time check that UUIDGenerator implements idgen.Generator.
var _ idgen.Generator = (*UUIDGenerator)(nil)

// NewUUIDGenerator creates a new UUID generator with the given logger.
func NewUUIDGenerator(logger *slog.Logger) *UUIDGenerator {
	return &UUIDGenerator{logger: logger}
}

// NewID generates a new UUID (v7 preferred, falls back to v4).
func (g *UUIDGenerator) NewID() uuid.UUID {
	id, err := uuid.NewV7()
	if err != nil {
		g.logger.Warn("uuid v7 generation failed, falling back to v4", "error", err)
		return uuid.Must(uuid.NewRandom())
	}
	return id
}
