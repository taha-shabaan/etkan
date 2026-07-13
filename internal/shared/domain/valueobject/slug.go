package valueobject

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// Slug is an immutable, validated URL-friendly identifier.
type Slug struct {
	value string
}

// NewSlug validates and creates a new Slug value object.
func NewSlug(raw string) (Slug, error) {
	raw = strings.TrimSpace(strings.ToLower(raw))
	if raw == "" {
		return Slug{}, fmt.Errorf("slug cannot be empty")
	}
	if !slugPattern.MatchString(raw) {
		return Slug{}, fmt.Errorf("invalid slug: %q (must be lowercase alphanumeric with hyphens)", raw)
	}
	return Slug{value: raw}, nil
}

func (s Slug) String() string { return s.value }

// IsZero returns true if the slug is empty.
func (s Slug) IsZero() bool { return s.value == "" }

// Equals returns true if two slugs are equal.
func (s Slug) Equals(other Slug) bool {
	return s.value == other.value
}

// MarshalJSON serializes the slug to JSON.
func (s Slug) MarshalJSON() ([]byte, error) {
	return json.Marshal(s.value)
}

// UnmarshalJSON deserializes the slug from JSON.
func (s *Slug) UnmarshalJSON(data []byte) error {
	var raw string
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	parsed, err := NewSlug(raw)
	if err != nil {
		return err
	}
	*s = parsed
	return nil
}
