package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/joho/godotenv"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"gopkg.in/yaml.v3"
)

type orderConfig struct {
	Modules []string `yaml:"modules"`
}

func main() {
	err := godotenv.Load()
	if err != nil {
		log.Println("No .env file found")
	}
	var (
		dbURL   = flag.String("db", os.Getenv("DATABASE_URL"), "database connection URL")
		dir     = flag.String("dir", "migrations", "root migrations directory")
		module  = flag.String("module", "", "target a single module")
		verbose = flag.Bool("v", false, "enable verbose logging")
	)
	flag.Parse()

	if *verbose {
		goose.SetVerbose(true)
	}

	args := flag.Args()
	if len(args) == 0 {
		printUsage()
		os.Exit(1)
	}
	command := args[0]

	order, err := loadOrder(*dir)
	if err != nil {
		slog.Error("failed to load order.yaml", "error", err)
		os.Exit(1)
	}

	if command == "create" {
		if len(args) < 2 {
			slog.Error("create requires a migration name: migrate create <name> -module <module>")
			os.Exit(1)
		}
		if *module == "" {
			slog.Error("create requires -module flag")
			os.Exit(1)
		}
		if !isValidModule(order, *module) {
			slog.Error("unknown module", "module", *module, "valid", order)
			os.Exit(1)
		}
		modDir := filepath.Join(*dir, *module)
		if err := os.MkdirAll(modDir, 0o755); err != nil {
			slog.Error("failed to create module directory", "error", err)
			os.Exit(1)
		}
		goose.SetTableName("goose_db_version_" + *module)
		if err := goose.Create(nil, modDir, args[1], "sql"); err != nil {
			slog.Error("migration create failed", "error", err)
			os.Exit(1)
		}
		slog.Info("migration created", "module", *module, "dir", modDir)
		return
	}

	if *dbURL == "" {
		slog.Error("DATABASE_URL is required (pass via -db flag or DATABASE_URL env var)")
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	db, err := sql.Open("pgx", *dbURL)
	if err != nil {
		slog.Error("failed to open database", "error", err)
		os.Exit(1)
	}
	defer func() {
		if err := db.Close(); err != nil {
			slog.Error("failed to close database", "error", err)
		}
	}()

	if err := db.PingContext(ctx); err != nil {
		slog.Error("failed to ping database", "error", err)
		os.Exit(1)
	}

	modules := order
	if *module != "" {
		if !isValidModule(order, *module) {
			slog.Error("unknown module", "module", *module, "valid", order)
			os.Exit(1)
		}
		modules = []string{*module}
	}

	switch command {
	case "up":
		if err := migrateUp(ctx, db, *dir, modules); err != nil {
			slog.Error("migration up failed", "error", err)
			os.Exit(1)
		}
	case "down":
		if err := migrateDown(ctx, db, *dir, modules); err != nil {
			slog.Error("migration down failed", "error", err)
			os.Exit(1)
		}
	case "status":
		if err := migrateStatus(ctx, db, *dir, modules); err != nil {
			slog.Error("migration status failed", "error", err)
			os.Exit(1)
		}
	case "reset":
		if err := migrateReset(ctx, db, *dir, modules); err != nil {
			slog.Error("migration reset failed", "error", err)
			os.Exit(1)
		}
	case "version":
		if err := migrateVersion(ctx, db, *dir, modules); err != nil {
			slog.Error("version check failed", "error", err)
			os.Exit(1)
		}
	default:
		slog.Error("unknown command", "command", command)
		printUsage()
		os.Exit(1)
	}
}

func loadOrder(dir string) ([]string, error) {
	data, err := os.ReadFile(filepath.Join(dir, "order.yaml"))
	if err != nil {
		return nil, fmt.Errorf("reading order.yaml: %w", err)
	}
	var cfg orderConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parsing order.yaml: %w", err)
	}
	if len(cfg.Modules) == 0 {
		return nil, fmt.Errorf("order.yaml has no modules")
	}
	return cfg.Modules, nil
}

func migrateUp(ctx context.Context, db *sql.DB, rootDir string, modules []string) error {
	for _, mod := range modules {
		modDir := filepath.Join(rootDir, mod)
		if !dirHasMigrations(modDir) {
			continue
		}
		slog.Info("running migrations", "module", mod)
		goose.SetTableName("goose_db_version_" + mod)
		if err := goose.UpContext(ctx, db, modDir); err != nil {
			return fmt.Errorf("module %s: %w", mod, err)
		}
	}
	slog.Info("all migrations applied successfully")
	return nil
}

func migrateDown(ctx context.Context, db *sql.DB, rootDir string, modules []string) error {
	for i := len(modules) - 1; i >= 0; i-- {
		mod := modules[i]
		modDir := filepath.Join(rootDir, mod)
		if !dirHasMigrations(modDir) {
			continue
		}
		slog.Info("rolling back migration", "module", mod)
		goose.SetTableName("goose_db_version_" + mod)
		if err := goose.DownContext(ctx, db, modDir); err != nil {
			return fmt.Errorf("module %s: %w", mod, err)
		}
	}
	return nil
}

func migrateStatus(ctx context.Context, db *sql.DB, rootDir string, modules []string) error {
	for _, mod := range modules {
		modDir := filepath.Join(rootDir, mod)
		if !dirHasMigrations(modDir) {
			continue
		}
		fmt.Printf("\n=== %s ===\n", mod)
		goose.SetTableName("goose_db_version_" + mod)
		if err := goose.StatusContext(ctx, db, modDir); err != nil {
			return fmt.Errorf("module %s: %w", mod, err)
		}
	}
	return nil
}

func migrateReset(ctx context.Context, db *sql.DB, rootDir string, modules []string) error {
	for i := len(modules) - 1; i >= 0; i-- {
		mod := modules[i]
		modDir := filepath.Join(rootDir, mod)
		if !dirHasMigrations(modDir) {
			continue
		}
		slog.Info("resetting migrations", "module", mod)
		goose.SetTableName("goose_db_version_" + mod)
		if err := goose.ResetContext(ctx, db, modDir); err != nil {
			return fmt.Errorf("module %s: %w", mod, err)
		}
	}
	return nil
}

func migrateVersion(ctx context.Context, db *sql.DB, rootDir string, modules []string) error {
	for _, mod := range modules {
		modDir := filepath.Join(rootDir, mod)
		if !dirHasMigrations(modDir) {
			continue
		}
		fmt.Printf("\n=== %s ===\n", mod)
		goose.SetTableName("goose_db_version_" + mod)
		if err := goose.VersionContext(ctx, db, modDir); err != nil {
			return fmt.Errorf("module %s: %w", mod, err)
		}
	}
	return nil
}

func isValidModule(modules []string, name string) bool {
	for _, m := range modules {
		if m == name {
			return true
		}
	}
	return false
}

func dirHasMigrations(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".sql" {
			return true
		}
	}
	return false
}

func printUsage() {
	fmt.Fprintf(os.Stderr, `Usage: migrate [flags] <command> [args]

Commands:
  up              Run all pending migrations (all modules in dependency order)
  down            Roll back one migration per module (reverse module order)
  status          Show migration status for all modules
  reset           Roll back all migrations (reverse module order)
  version         Print current migration version per module
  create <name>   Create a new migration file (requires -module flag)

Flags:
  -db string      Database connection URL (or set DATABASE_URL env var)
  -dir string     Root migrations directory (default "migrations")
  -module string  Target a single module (must match a folder in migrations/)
  -v              Verbose output
`)
}