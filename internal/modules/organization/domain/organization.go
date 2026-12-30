package domain

import (
	"errors"
	"regexp"
	"strings"
	"time"
)

var (
	ErrInvalidSlug    = errors.New("invalid academy slug")
	ErrReservedSlug   = errors.New("academy slug is reserved")
	ErrSlugTaken      = errors.New("academy slug is already taken")
	ErrNotFound       = errors.New("academy not found")
	ErrInvalidName    = errors.New("academy name is required")
	ErrInvalidLocale  = errors.New("unsupported academy locale")
	slugPattern       = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{1,46}[a-z0-9])$`)
	reservedSubdomain = map[string]struct{}{
		"www":    {},
		"admin":  {},
		"api":    {},
		"auth":   {},
		"app":    {},
		"mail":   {},
		"static": {},
		"assets": {},
		"cdn":    {},
	}
)

// Organization represents an Academy tenant in the domain model (ADR-0001).
type Organization struct {
	ID            string
	Name          string
	Slug          string
	Plan          string
	Status        string
	DefaultLocale string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// ValidateSlug normalizes and validates an Academy subdomain slug.
func ValidateSlug(raw string) (string, error) {
	slug := strings.ToLower(strings.TrimSpace(raw))
	if !slugPattern.MatchString(slug) {
		return "", ErrInvalidSlug
	}
	if _, reserved := reservedSubdomain[slug]; reserved {
		return "", ErrReservedSlug
	}
	return slug, nil
}

// ValidateLocale normalizes a supported Academy default locale ("ar" or "en").
func ValidateLocale(raw string) (string, error) {
	loc := strings.ToLower(strings.TrimSpace(raw))
	if loc == "" {
		return "ar", nil
	}
	if loc != "ar" && loc != "en" {
		return "", ErrInvalidLocale
	}
	return loc, nil
}

// Direction returns the CSS/HTML text direction for the Academy's locale.
func DirectionForLocale(loc string) string {
	if loc == "en" {
		return "ltr"
	}
	return "rtl"
}
