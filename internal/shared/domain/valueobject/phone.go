package valueobject

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

var phonePattern = regexp.MustCompile(`^\+?[1-9]\d{6,14}$`)

// Phone is an immutable, validated phone number (E.164-ish: digits only, optional leading +).
type Phone struct {
	value string
}

// NewPhone validates and creates a new Phone value object.
func NewPhone(raw string) (Phone, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Phone{}, fmt.Errorf("phone cannot be empty")
	}
	normalized := strings.ReplaceAll(raw, " ", "")
	normalized = strings.ReplaceAll(normalized, "-", "")
	if !phonePattern.MatchString(normalized) {
		return Phone{}, fmt.Errorf("invalid phone number: %s", raw)
	}
	return Phone{value: normalized}, nil
}

func (p Phone) String() string { return p.value }

// IsZero returns true if the phone number is empty.
func (p Phone) IsZero() bool { return p.value == "" }

// Equals returns true if two phone numbers are equal.
func (p Phone) Equals(other Phone) bool {
	return p.value == other.value
}

// MarshalJSON serializes the phone number to JSON.
func (p Phone) MarshalJSON() ([]byte, error) {
	return json.Marshal(p.value)
}

// UnmarshalJSON deserializes the phone number from JSON.
func (p *Phone) UnmarshalJSON(data []byte) error {
	var raw string
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	parsed, err := NewPhone(raw)
	if err != nil {
		return err
	}
	*p = parsed
	return nil
}
