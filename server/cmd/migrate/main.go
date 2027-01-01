package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/joho/godotenv"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func main() {
	_ = godotenv.Load()

	var (
		dbURL   = flag.String("db", os.Getenv("DATABASE_URL"), "database connection URL")
		dir     = flag.String("dir", "migrations", "migrations directory")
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

	if command == "create" {
		if len(args) < 2 {
			slog.Error("create requires a migration name: migrate create <name>")
			os.Exit(1)
		}
		if err := os.MkdirAll(*dir, 0o755); err != nil {
			slog.Error("failed to create migrations directory", "error", err)
			os.Exit(1)
		}
		if err := goose.Create(nil, *dir, args[1], "sql"); err != nil {
			slog.Error("migration create failed", "error", err)
			os.Exit(1)
		}
		slog.Info("migration created", "dir", *dir, "name", args[1])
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
		_ = db.Close()
	}()

	if err := db.PingContext(ctx); err != nil {
		slog.Error("failed to ping database", "error", err)
		os.Exit(1)
	}

	if err := goose.SetDialect("postgres"); err != nil {
		slog.Error("failed to set goose dialect", "error", err)
		os.Exit(1)
	}

	var runErr error
	switch command {
	case "up":
		runErr = goose.UpContext(ctx, db, *dir)
	case "down":
		runErr = goose.DownContext(ctx, db, *dir)
	case "status":
		runErr = goose.StatusContext(ctx, db, *dir)
	case "reset":
		runErr = goose.ResetContext(ctx, db, *dir)
	case "version":
		runErr = goose.VersionContext(ctx, db, *dir)
	default:
		slog.Error("unknown command", "command", command)
		printUsage()
		os.Exit(1)
	}

	if runErr != nil {
		slog.Error("migration command failed", "command", command, "error", runErr)
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Fprintf(os.Stderr, `Usage: migrate [flags] <command> [args]

Commands:
  up              Run all pending migrations in migrations/
  down            Roll back the most recent migration
  status          Show migration status
  reset           Roll back all migrations
  version         Print current migration version
  create <name>   Create a new sequential SQL migration file

Flags:
  -db string      Database connection URL (or set DATABASE_URL env var)
  -dir string     Migrations directory (default "migrations")
  -v              Verbose output
`)
}
