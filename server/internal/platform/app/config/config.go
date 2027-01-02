// Package config provides application configuration management using environment variables.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"github.com/kelseyhightower/envconfig"
)

// Environment represents the application runtime environment.
type Environment string

// Environment constants.
const (
	EnvDevelopment Environment = "development"
	EnvProduction  Environment = "production"
	EnvStaging     Environment = "staging"
)

// IsValid checks if the environment is a recognized value.
func (e Environment) IsValid() bool {
	switch e {
	case EnvDevelopment, EnvProduction, EnvStaging:
		return true
	}
	return false
}

// Config holds all application configuration.
type Config struct {
	App      AppConfig
	Database DatabaseConfig
	Redis    RedisConfig
	JWT      JWTConfig
	Auth     AuthConfig
	Server   ServerConfig
	Email    EmailConfig
	Storage  StorageConfig
	Meeting  MeetingConfig
}

// MeetingConfig holds central OAuth callback and encryption settings for Zoom and Google Meet (ADR-0003).
type MeetingConfig struct {
	ZoomClientID           string `envconfig:"ZOOM_CLIENT_ID"`
	ZoomClientSecret       string `envconfig:"ZOOM_CLIENT_SECRET"`
	GoogleClientID         string `envconfig:"GOOGLE_OAUTH_CLIENT_ID"`
	GoogleClientSecret     string `envconfig:"GOOGLE_OAUTH_CLIENT_SECRET"`
	OAuthCallbackBaseURL   string `envconfig:"OAUTH_CALLBACK_BASE_URL"`
	OAuthStateSecret       string `envconfig:"OAUTH_STATE_SECRET"`
	TokenEncryptionKey     string `envconfig:"OAUTH_TOKEN_ENCRYPTION_KEY"`
	FrontendRedirectScheme string `envconfig:"OAUTH_FRONTEND_SCHEME"`
}

// AppConfig contains general application settings.
type AppConfig struct {
	Name        string      `envconfig:"APP_NAME" default:"etkan"`
	Environment Environment `envconfig:"APP_ENV" default:"development"`
	LogLevel    string      `envconfig:"LOG_LEVEL" default:"info"`
	BaseDomain  string      `envconfig:"APP_BASE_DOMAIN" default:"etkan.com"`
	AutoMigrate bool        `envconfig:"AUTO_MIGRATE" default:"false"`
}

// DatabaseConfig contains PostgreSQL connection settings.
// In development, an empty URL boots the API in in-memory mode; production/staging require DATABASE_URL.
type DatabaseConfig struct {
	URL               string        `envconfig:"DATABASE_URL"`
	ApplicationName   string        `envconfig:"DB_APPLICATION_NAME" default:"etkan-api"`
	MaxConns          int32         `envconfig:"DB_MAX_CONNS" default:"25"`
	MinConns          int32         `envconfig:"DB_MIN_CONNS" default:"5"`
	MaxConnLifetime   time.Duration `envconfig:"DB_MAX_CONN_LIFETIME" default:"30m"`
	MaxConnIdleTime   time.Duration `envconfig:"DB_MAX_CONN_IDLE_TIME" default:"5m"`
	HealthCheckPeriod time.Duration `envconfig:"DB_HEALTH_CHECK_PERIOD" default:"5m"`
}

// RedisConfig contains Redis connection settings (port 6380 matches local docker-compose.yml).
type RedisConfig struct {
	URL      string `envconfig:"REDIS_URL" default:"redis://localhost:6380"`
	PoolSize int    `envconfig:"REDIS_POOL_SIZE" default:"10"`
}

// JWTConfig contains JWT authentication settings.
type JWTConfig struct {
	Secret          string        `envconfig:"JWT_SECRET"`
	AccessTokenTTL  time.Duration `envconfig:"JWT_ACCESS_TTL" default:"15m"`
	RefreshTokenTTL time.Duration `envconfig:"JWT_REFRESH_TTL" default:"168h"`
}

// AuthConfig holds authentication cookie and related HTTP settings.
type AuthConfig struct {
	RefreshCookieName string `envconfig:"AUTH_REFRESH_COOKIE_NAME" default:"etkan_refresh_token"`
	// CookieSecure: empty = secure in production only; "true" / "false" to override.
	CookieSecure   string `envconfig:"AUTH_COOKIE_SECURE"`
	CookieSameSite string `envconfig:"AUTH_COOKIE_SAMESITE" default:"Lax"`
	CookieDomain   string `envconfig:"AUTH_COOKIE_DOMAIN"`
}

// ServerConfig contains HTTP server settings.
type ServerConfig struct {
	Host               string        `envconfig:"SERVER_HOST" default:"0.0.0.0"`
	Port               int           `envconfig:"SERVER_PORT" default:"8080"`
	ReadTimeout        time.Duration `envconfig:"SERVER_READ_TIMEOUT" default:"10s"`
	WriteTimeout       time.Duration `envconfig:"SERVER_WRITE_TIMEOUT" default:"30s"`
	IdleTimeout        time.Duration `envconfig:"SERVER_IDLE_TIMEOUT" default:"120s"`
	CORSOrigins        []string      `envconfig:"CORS_ORIGINS" required:"true" default:"*"`
	PublicBaseURL      string        `envconfig:"API_PUBLIC_URL"` // e.g. https://api.example.com — logs / Swagger link (no trailing slash)
	TrustedProxySecret string        `envconfig:"TRUSTED_PROXY_SECRET"`
}

// EmailConfig selects the outbound email provider and shared defaults.
type EmailConfig struct {
	Provider    string `envconfig:"EMAIL_PROVIDER" default:"noop"`
	FromDefault string `envconfig:"EMAIL_FROM_DEFAULT" default:"Etkan <noreply@etkan.com>"`
	FrontendURL string `envconfig:"FRONTEND_URL" default:"http://localhost:3000"`
	Resend      ResendConfig
	SES         SESConfig
}

// ResendConfig holds Resend API credentials.
type ResendConfig struct {
	APIKey string `envconfig:"RESEND_API_KEY"`
}

// SESConfig holds future AWS SES settings (blueprint; not used until implemented).
type SESConfig struct {
	Region string `envconfig:"AWS_SES_REGION"`
}

// StorageConfig selects the object storage provider and shared options.
// S3-related env vars use standard AWS names so tooling (IAM roles, local MinIO) stays familiar.
type StorageConfig struct {
	Provider   string        `envconfig:"STORAGE_PROVIDER" default:"noop"`
	PresignTTL time.Duration `envconfig:"STORAGE_PRESIGN_TTL" default:"15m"`
	CDNBaseURL string        `envconfig:"STORAGE_CDN_BASE_URL"`

	S3Region          string `envconfig:"AWS_S3_REGION"`
	S3Endpoint        string `envconfig:"AWS_S3_ENDPOINT"`
	S3AccessKeyID     string `envconfig:"AWS_ACCESS_KEY_ID"`
	S3SecretAccessKey string `envconfig:"AWS_SECRET_ACCESS_KEY"`
	S3BucketMedia     string `envconfig:"STORAGE_S3_BUCKET_MEDIA"`
	S3BucketDocuments string `envconfig:"STORAGE_S3_BUCKET_DOCUMENTS"`
	S3BucketImports   string `envconfig:"STORAGE_S3_BUCKET_IMPORTS"`
	S3BucketExports   string `envconfig:"STORAGE_S3_BUCKET_EXPORTS"`
	S3ForcePathStyle  bool   `envconfig:"AWS_S3_FORCE_PATH_STYLE"`

	CloudflareAccountID string `envconfig:"CF_ACCOUNT_ID"`
	CloudflareAccessKey string `envconfig:"CF_R2_ACCESS_KEY"`
	CloudflareSecretKey string `envconfig:"CF_R2_SECRET_KEY"`
}

// S3Config is the resolved S3 / S3-compatible (MinIO, R2) client configuration.
type S3Config struct {
	Region          string
	Endpoint        string
	AccessKeyID     string
	SecretAccessKey string
	BucketMedia     string
	BucketDocuments string
	BucketImports   string
	BucketExports   string
	ForcePathStyle  bool
}

// S3Settings returns trimmed S3 fields for the storage factory.
func (s *StorageConfig) S3Settings() S3Config {
	return S3Config{
		Region:          strings.TrimSpace(s.S3Region),
		Endpoint:        strings.TrimSpace(s.S3Endpoint),
		AccessKeyID:     strings.TrimSpace(s.S3AccessKeyID),
		SecretAccessKey: strings.TrimSpace(s.S3SecretAccessKey),
		BucketMedia:     strings.TrimSpace(s.S3BucketMedia),
		BucketDocuments: strings.TrimSpace(s.S3BucketDocuments),
		BucketImports:   strings.TrimSpace(s.S3BucketImports),
		BucketExports:   strings.TrimSpace(s.S3BucketExports),
		ForcePathStyle:  s.S3ForcePathStyle,
	}
}

// CloudflareConfig holds future R2 credentials (blueprint; not wired until implemented).
type CloudflareConfig struct {
	AccountID string
	AccessKey string
	SecretKey string
}

// CloudflareSettings returns trimmed Cloudflare R2 fields.
func (s *StorageConfig) CloudflareSettings() CloudflareConfig {
	return CloudflareConfig{
		AccountID: strings.TrimSpace(s.CloudflareAccountID),
		AccessKey: strings.TrimSpace(s.CloudflareAccessKey),
		SecretKey: strings.TrimSpace(s.CloudflareSecretKey),
	}
}

// Load reads configuration from environment variables.
// A .env file is loaded if present; missing .env is fine (e.g. in production).
func Load() (*Config, error) {
	_ = godotenv.Load()

	var cfg Config
	if err := envconfig.Process("", &cfg); err != nil {
		return nil, fmt.Errorf("loading configuration: %w", err)
	}
	if portStr := strings.TrimSpace(os.Getenv("PORT")); portStr != "" {
		if p, err := strconv.Atoi(portStr); err == nil && p > 0 {
			cfg.Server.Port = p
		}
	}
	if !cfg.App.Environment.IsValid() {
		return nil, fmt.Errorf("invalid APP_ENV %q: must be one of: development, production, staging", cfg.App.Environment)
	}
	if !cfg.IsDevelopment() {
		if strings.TrimSpace(cfg.Database.URL) == "" {
			return nil, fmt.Errorf("DATABASE_URL is required in %s", cfg.App.Environment)
		}
		if strings.TrimSpace(cfg.JWT.Secret) == "" {
			return nil, fmt.Errorf("JWT_SECRET is required in %s", cfg.App.Environment)
		}
	} else if strings.TrimSpace(cfg.JWT.Secret) == "" {
		cfg.JWT.Secret = "etkan-dev-only-jwt-secret-change-me"
	}
	if raw, set := os.LookupEnv("CORS_ORIGINS"); set && strings.TrimSpace(raw) == "" {
		return nil, fmt.Errorf("CORS_ORIGINS is required")
	}
	cfg.Server.CORSOrigins = resolveCORSOrigins(cfg.Server.CORSOrigins)
	if err := validateCORSOrigins(cfg.Server.CORSOrigins); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func validateCORSOrigins(origins []string) error {
	if len(origins) == 0 {
		return fmt.Errorf("CORS_ORIGINS is required")
	}
	for _, o := range origins {
		if strings.TrimSpace(o) != "" {
			return nil
		}
	}
	return fmt.Errorf("CORS_ORIGINS is required")
}

// resolveCORSOrigins normalizes CORS_ORIGINS. A lone "*" allows any browser origin.
func resolveCORSOrigins(origins []string) []string {
	if len(origins) == 0 || (len(origins) == 1 && strings.TrimSpace(origins[0]) == "*") {
		return []string{"*"}
	}

	resolved := make([]string, 0, len(origins))
	for _, o := range origins {
		o = strings.TrimSpace(o)
		if o == "" || o == "*" {
			continue
		}
		resolved = append(resolved, strings.TrimSuffix(o, "/"))
	}
	if len(resolved) == 0 {
		return []string{"*"}
	}
	return resolved
}

// Addr returns the server address in host:port format.
func (c *Config) Addr() string {
	return fmt.Sprintf("%s:%d", c.Server.Host, c.Server.Port)
}

// PublicOrigin returns the externally reachable API origin (scheme://host[:port]) with no trailing slash.
// Preference: API_PUBLIC_URL, then RENDER_EXTERNAL_URL on Render, else http://localhost:PORT when binding all interfaces.
func (c *Config) PublicOrigin() string {
	if base := strings.TrimSpace(c.Server.PublicBaseURL); base != "" {
		return strings.TrimSuffix(base, "/")
	}
	if u := strings.TrimSpace(os.Getenv("RENDER_EXTERNAL_URL")); u != "" {
		return strings.TrimSuffix(u, "/")
	}
	host := c.Server.Host
	if host == "0.0.0.0" || host == "::" {
		host = "localhost"
	}
	return fmt.Sprintf("http://%s:%d", host, c.Server.Port)
}

// SwaggerUIURL is the full URL for Swagger UI (for logs and operator hints).
func (c *Config) SwaggerUIURL() string {
	return c.PublicOrigin() + "/swagger/index.html"
}

// IsDevelopment returns true if running in development mode.
func (c *Config) IsDevelopment() bool {
	return c.App.Environment == EnvDevelopment
}

// IsProduction returns true if running in production mode.
func (c *Config) IsProduction() bool {
	return c.App.Environment == EnvProduction
}

// RefreshCookieSecure resolves whether the refresh cookie uses the Secure flag.
func (c *Config) RefreshCookieSecure() bool {
	switch strings.ToLower(strings.TrimSpace(c.Auth.CookieSecure)) {
	case "true", "1", "yes":
		return true
	case "false", "0", "no":
		return false
	default:
		return c.IsProduction()
	}
}
