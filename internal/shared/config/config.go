package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	App struct {
		Env          string
		Port         string
		ReadTimeout  time.Duration
		WriteTimeout time.Duration
		IdleTimeout  time.Duration
	}
	DB struct {
		Host     string
		Port     string
		User     string
		Password string
		Name     string
		SSLMode  string
	}
	Redis struct {
		Addr     string
		Password string
		DB       int
	}
	JWT struct {
		Secret     string
		AccessTTL  time.Duration
		RefreshTTL time.Duration
	}
}

func Load() (*Config, error) {
	cfg := &Config{}
	cfg.App.Env = getenv("APP_ENV", "development")
	cfg.App.Port = getenv("APP_PORT", "8080")
	cfg.App.ReadTimeout = parseDuration(getenv("APP_READ_TIMEOUT", "15s"))
	cfg.App.WriteTimeout = parseDuration(getenv("APP_WRITE_TIMEOUT", "15s"))
	cfg.App.IdleTimeout = parseDuration(getenv("APP_IDLE_TIMEOUT", "60s"))

	cfg.DB.Host = getenv("DB_HOST", "localhost")
	cfg.DB.Port = getenv("DB_PORT", "5432")
	cfg.DB.User = getenv("DB_USER", "etkan")
	cfg.DB.Password = getenv("DB_PASSWORD", "etkan")
	cfg.DB.Name = getenv("DB_NAME", "etkan")
	cfg.DB.SSLMode = getenv("DB_SSLMODE", "disable")

	cfg.Redis.Addr = getenv("REDIS_ADDR", "localhost:6379")
	cfg.Redis.Password = getenv("REDIS_PASSWORD", "")
	cfg.Redis.DB = parseInt(getenv("REDIS_DB", "0"))

	cfg.JWT.Secret = getenv("JWT_SECRET", "dev-secret")
	cfg.JWT.AccessTTL = parseDuration(getenv("JWT_ACCESS_TTL", "15m"))
	cfg.JWT.RefreshTTL = parseDuration(getenv("JWT_REFRESH_TTL", "168h"))

	if cfg.JWT.Secret == "dev-secret" {
		fmt.Println("warning: using development JWT secret")
	}
	return cfg, nil
}

func getenv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func parseInt(v string) int {
	parsed, err := strconv.Atoi(v)
	if err != nil {
		return 0
	}
	return parsed
}

func parseDuration(v string) time.Duration {
	d, err := time.ParseDuration(v)
	if err != nil {
		return 15 * time.Second
	}
	return d
}
