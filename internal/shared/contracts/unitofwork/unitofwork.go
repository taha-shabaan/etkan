// Package unitofwork defines transaction abstractions for domain and application layers.
// This keeps database driver types (pgx.Tx) out of domain/application code.
package unitofwork

import "context"

// Tx represents an active database transaction.
// The application layer uses this interface for commit/rollback.
// Infrastructure implementations wrap the concrete driver transaction (e.g. pgx.Tx).
type Tx interface {
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error

	// ContextWithTx returns a child context that routes database queries
	// through this transaction (used for cross-module writes within the same tx).
	ContextWithTx(ctx context.Context) context.Context

	// Unwrap returns the underlying driver transaction for infrastructure-layer
	// repository implementations that need the concrete type. Application code
	// must never call this.
	Unwrap() any
}

// TxManager provides transaction lifecycle management.
type TxManager interface {
	Begin(ctx context.Context) (Tx, error)
}
