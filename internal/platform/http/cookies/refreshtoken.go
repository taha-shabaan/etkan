// Package cookies provides HTTP cookie helpers for authentication flows.
package cookies

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// RefreshTokenPath limits the refresh cookie to IAM auth routes under /api/v1.
const RefreshTokenPath = "/api/v1/auth"

// ErrRefreshTokenMissing is returned when the refresh cookie is not present.
var ErrRefreshTokenMissing = errors.New("refresh token cookie missing")

// RefreshCookieConfig holds settings for the http-only refresh token cookie.
type RefreshCookieConfig struct {
	Name     string
	MaxAge   time.Duration
	Secure   bool
	SameSite http.SameSite
	Domain   string
	Path     string
}

// SetRefreshToken writes the refresh JWT as an http-only cookie.
func SetRefreshToken(w http.ResponseWriter, token string, cfg RefreshCookieConfig) {
	maxAge := int(cfg.MaxAge.Seconds())
	if maxAge < 0 {
		maxAge = 0
	}
	c := &http.Cookie{
		Name:     cfg.Name,
		Value:    token,
		Path:     cfg.path(),
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   cfg.Secure,
		SameSite: cfg.SameSite,
	}
	if d := strings.TrimSpace(cfg.Domain); d != "" {
		c.Domain = d
	}
	http.SetCookie(w, c)
}

// ClearRefreshToken removes the refresh token cookie.
func ClearRefreshToken(w http.ResponseWriter, cfg RefreshCookieConfig) {
	c := &http.Cookie{
		Name:     cfg.Name,
		Value:    "",
		Path:     cfg.path(),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   cfg.Secure,
		SameSite: cfg.SameSite,
	}
	if d := strings.TrimSpace(cfg.Domain); d != "" {
		c.Domain = d
	}
	http.SetCookie(w, c)
}

// ReadRefreshToken returns the refresh token from the request cookie jar.
func ReadRefreshToken(r *http.Request, name string) (string, error) {
	c, err := r.Cookie(name)
	if err != nil {
		if errors.Is(err, http.ErrNoCookie) {
			return "", ErrRefreshTokenMissing
		}
		return "", fmt.Errorf("reading refresh cookie: %w", err)
	}
	token := strings.TrimSpace(c.Value)
	if token == "" {
		return "", ErrRefreshTokenMissing
	}
	return token, nil
}

func (cfg RefreshCookieConfig) path() string {
	if p := strings.TrimSpace(cfg.Path); p != "" {
		return p
	}
	return RefreshTokenPath
}

// ParseSameSite maps a config string to net/http SameSite mode.
func ParseSameSite(raw string) http.SameSite {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "strict":
		return http.SameSiteStrictMode
	case "none":
		return http.SameSiteNoneMode
	default:
		return http.SameSiteLaxMode
	}
}
