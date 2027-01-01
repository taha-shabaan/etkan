package testkit

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

var extMu sync.Mutex

// TestDB wraps an isolated PostgreSQL schema and pgxpool for a single test.
type TestDB struct {
	Pool   *pgxpool.Pool
	Schema string
	URL    string
}

func migrationsDir() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "migrations"
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", "migrations"))
}

// OpenTestDB provisions an isolated PostgreSQL schema using TEST_DATABASE_URL,
// ensures shared database extensions live in public (safe for concurrent schemas),
// applies all goose migrations, and registers cleanup to drop the test schema.
// If TEST_DATABASE_URL is unset, the calling test is skipped cleanly.
func OpenTestDB(t *testing.T) *TestDB {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	adminPool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect admin postgres pool: %v", err)
	}
	if err := adminPool.Ping(ctx); err != nil {
		adminPool.Close()
		t.Fatalf("ping admin postgres pool: %v", err)
	}

	// Install shared PostgreSQL extensions once in public so parallel test schemas
	// never fight over extension ownership or drop extensions on schema cleanup.
	extMu.Lock()
	for _, ext := range []string{"pgcrypto", "citext", "btree_gist", "pg_trgm", "vector"} {
		if _, err := adminPool.Exec(ctx, fmt.Sprintf("CREATE EXTENSION IF NOT EXISTS %s WITH SCHEMA public", ext)); err != nil {
			extMu.Unlock()
			adminPool.Close()
			t.Fatalf("ensure extension %s in public: %v", ext, err)
		}
	}
	extMu.Unlock()

	schemaName := "test_" + uuid.New().String()[:12]
	schemaName = sanitizeIdent(schemaName)
	if _, err := adminPool.Exec(ctx, fmt.Sprintf("CREATE SCHEMA %s", schemaName)); err != nil {
		adminPool.Close()
		t.Fatalf("create isolated test schema %s: %v", schemaName, err)
	}

	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanCancel()
		_, _ = adminPool.Exec(cleanCtx, fmt.Sprintf("DROP SCHEMA IF EXISTS %s CASCADE", schemaName))
		adminPool.Close()
	})

	scopedURL := appendSearchPath(dsn, schemaName+",public")

	extMu.Lock()
	sqlDB, err := sql.Open("pgx", scopedURL)
	if err != nil {
		extMu.Unlock()
		t.Fatalf("open stdlib pgx db for goose: %v", err)
	}
	if err := goose.SetDialect("postgres"); err != nil {
		_ = sqlDB.Close()
		extMu.Unlock()
		t.Fatalf("set goose dialect: %v", err)
	}
	goose.SetTableName("goose_db_version_" + schemaName)
	migErr := goose.Up(sqlDB, migrationsDir())
	_ = sqlDB.Close()
	extMu.Unlock()
	if migErr != nil {
		t.Fatalf("apply goose migrations: %v", migErr)
	}

	pool, err := pgxpool.New(ctx, scopedURL)
	if err != nil {
		t.Fatalf("open scoped pgx pool: %v", err)
	}
	t.Cleanup(pool.Close)

	return &TestDB{
		Pool:   pool,
		Schema: schemaName,
		URL:    scopedURL,
	}
}

func sanitizeIdent(s string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '_' {
			out = append(out, ch)
		}
	}
	return string(out)
}

func appendSearchPath(dsn, searchPath string) string {
	sep := "?"
	for i := 0; i < len(dsn); i++ {
		if dsn[i] == '?' {
			sep = "&"
			break
		}
	}
	return dsn + sep + "search_path=" + url.QueryEscape(searchPath)
}
