// Package database provides PostgreSQL connection pool management.
package database

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/etkan/server/internal/platform/app/config"
)

// Pool wraps pgxpool.Pool with application-specific functionality.
type Pool struct {
	*pgxpool.Pool
}

// NewPool creates a new database connection pool with the given configuration.
// When enableQueryTracing is true, Exec/Query/QueryRow calls print a colorized
// compact line to stderr (query name from sqlc, SQL, duration, rows; no args).
func NewPool(ctx context.Context, cfg *config.DatabaseConfig, enableQueryTracing bool) (*Pool, error) {
	pgxCfg, err := pgxpool.ParseConfig(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("parsing database URL: %w", err)
	}

	if enableQueryTracing {
		pgxCfg.ConnConfig.Tracer = newQueryTracer()
	}

	pgxCfg.MaxConns = cfg.MaxConns
	pgxCfg.MinConns = cfg.MinConns
	pgxCfg.MaxConnLifetime = cfg.MaxConnLifetime
	pgxCfg.MaxConnIdleTime = cfg.MaxConnIdleTime
	pgxCfg.HealthCheckPeriod = cfg.HealthCheckPeriod

	if pgxCfg.ConnConfig.RuntimeParams == nil {
		pgxCfg.ConnConfig.RuntimeParams = make(map[string]string)
	}
	if cfg.ApplicationName != "" {
		pgxCfg.ConnConfig.RuntimeParams["application_name"] = cfg.ApplicationName
	}

	pool, err := pgxpool.NewWithConfig(ctx, pgxCfg)
	if err != nil {
		return nil, fmt.Errorf("creating connection pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("pinging database: %w", err)
	}

	return &Pool{Pool: pool}, nil
}

// Close closes the pool. It shadows the embedded *pgxpool.Pool.Close to no-op when
// the receiver was constructed with a nil inner pool.
func (p *Pool) Close() {
	if p.Pool != nil {
		p.Pool.Close()
	}
}

// Exec delegates to a context-scoped transaction or connection if present,
// otherwise falls through to the pool.
func (p *Pool) Exec(ctx context.Context, sql string, args ...interface{}) (pgconn.CommandTag, error) {
	if tx := TxFromContext(ctx); tx != nil {
		return tx.Exec(ctx, sql, args...)
	}
	if conn := ConnFromContext(ctx); conn != nil {
		return conn.Exec(ctx, sql, args...)
	}
	return p.Pool.Exec(ctx, sql, args...)
}

// Query delegates to a context-scoped transaction or connection if present.
func (p *Pool) Query(ctx context.Context, sql string, args ...interface{}) (pgx.Rows, error) {
	if tx := TxFromContext(ctx); tx != nil {
		return tx.Query(ctx, sql, args...)
	}
	if conn := ConnFromContext(ctx); conn != nil {
		return conn.Query(ctx, sql, args...)
	}
	return p.Pool.Query(ctx, sql, args...)
}

// QueryRow delegates to a context-scoped transaction or connection if present.
func (p *Pool) QueryRow(ctx context.Context, sql string, args ...interface{}) pgx.Row {
	if tx := TxFromContext(ctx); tx != nil {
		return tx.QueryRow(ctx, sql, args...)
	}
	if conn := ConnFromContext(ctx); conn != nil {
		return conn.QueryRow(ctx, sql, args...)
	}
	return p.Pool.QueryRow(ctx, sql, args...)
}

// Begin starts a new transaction. If a request-scoped connection exists in
// context, the transaction is started on that connection.
func (p *Pool) Begin(ctx context.Context) (pgx.Tx, error) {
	if conn := ConnFromContext(ctx); conn != nil {
		return conn.Begin(ctx)
	}
	return p.Pool.Begin(ctx)
}

// IsHealthy checks if the database connection is alive.
func (p *Pool) IsHealthy(ctx context.Context) bool {
	pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return p.Ping(pingCtx) == nil
}
