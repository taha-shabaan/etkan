// Package valueobject provides immutable, validated domain value objects.
package valueobject

import (
	"encoding/json"
	"fmt"
	"net/mail"
	"strings"
)

// Email is an immutable, validated email address.
type Email struct {
	value string
}

// NewEmail validates and creates a new Email value object.
func NewEmail(raw string) (Email, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Email{}, fmt.Errorf("email cannot be empty")
	}
	addr, err := mail.ParseAddress(raw)
	if err != nil {
		return Email{}, fmt.Errorf("invalid email: %s", raw)
	}
	return Email{value: strings.ToLower(addr.Address)}, nil
}

func (e Email) String() string { return e.value }

// IsZero returns true if the email is empty.
func (e Email) IsZero() bool { return e.value == "" }

// Equals returns true if two emails are equal (case-insensitive).
func (e Email) Equals(other Email) bool {
	return e.value == other.value
}

// MarshalJSON serializes the email to JSON.
func (e Email) MarshalJSON() ([]byte, error) {
	return json.Marshal(e.value)
}

// UnmarshalJSON deserializes the email from JSON.
func (e *Email) UnmarshalJSON(data []byte) error {
	var raw string
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	parsed, err := NewEmail(raw)
	if err != nil {
		return err
	}
	*e = parsed
	return nil
}
