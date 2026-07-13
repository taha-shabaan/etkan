// Package clock provides clock implementations.
package clock

import (
	"time"

	"github.com/etkan/server/internal/shared/contracts/clock"
)

// Real returns the actual system time.
type Real struct{}

// Compile-time check that Real implements clock.Clock.
var _ clock.Clock = (*Real)(nil)

// NewReal creates a new real system clock.
func NewReal() *Real { return &Real{} }

// Now returns the current system time.
func (Real) Now() time.Time { return time.Now() }
