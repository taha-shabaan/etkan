package database

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/etkan/server/internal/shared/contracts/unitofwork"
)

var (
	_ unitofwork.TxManager = (*TxManagerAdapter)(nil)
	_ unitofwork.Tx        = (*PgxTx)(nil)
)

// TxManagerAdapter wraps Pool to implement unitofwork.TxManager.
type TxManagerAdapter struct {
	pool *Pool
}

// NewTxManager creates a new transaction manager wrapping the given pool.
func NewTxManager(pool *Pool) *TxManagerAdapter {
	return &TxManagerAdapter{pool: pool}
}

func (m *TxManagerAdapter) Begin(ctx context.Context) (unitofwork.Tx, error) {
	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return &PgxTx{tx: tx}, nil
}

// PgxTx adapts pgx.Tx to the unitofwork.Tx interface.
type PgxTx struct {
	tx pgx.Tx
}

func (t *PgxTx) Commit(ctx context.Context) error {
	return t.tx.Commit(ctx)
}

func (t *PgxTx) Rollback(ctx context.Context) error {
	return t.tx.Rollback(ctx)
}

func (t *PgxTx) ContextWithTx(ctx context.Context) context.Context {
	return WithTx(ctx, t.tx)
}

func (t *PgxTx) Unwrap() any {
	return t.tx
}

// UnwrapPgxTx extracts the underlying pgx.Tx from a unitofwork.Tx.
// This is for infrastructure-layer code (repositories) that needs the concrete type.
func UnwrapPgxTx(tx unitofwork.Tx) (pgx.Tx, error) {
	u := tx.Unwrap()
	pgxTx, ok := u.(pgx.Tx)
	if !ok {
		return nil, fmt.Errorf("expected pgx.Tx, got %T", u)
	}
	return pgxTx, nil
}
