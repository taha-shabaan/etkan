package idgen

import "github.com/google/uuid"

// Generator produces unique identifiers.
// UUID v7 is time-sortable (48-bit timestamp + 74 random bits).
type Generator interface {
	NewID() uuid.UUID
}
