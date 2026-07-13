// Package password provides bcrypt-based password hashing and verification.
package password

import (
	"fmt"

	"golang.org/x/crypto/bcrypt"

	"github.com/etkan/server/internal/shared/contracts/security"
)

const (
	minLength = 8
	cost      = bcrypt.DefaultCost
)

// Hasher implements the security.PasswordHasher interface using bcrypt.
type Hasher struct{}

// Compile-time check that Hasher implements security.PasswordHasher.
var _ security.PasswordHasher = (*Hasher)(nil)

// NewHasher creates a new password hasher.
func NewHasher() *Hasher {
	return &Hasher{}
}

// Hash generates a bcrypt hash of the plaintext password.
func (h *Hasher) Hash(plain string) (string, error) {
	if err := h.Validate(plain); err != nil {
		return "", err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(plain), cost)
	if err != nil {
		return "", fmt.Errorf("hashing password: %w", err)
	}
	return string(hash), nil
}

// Verify checks that the plaintext password matches the bcrypt hash.
func (h *Hasher) Verify(plain, hash string) error {
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)); err != nil {
		return fmt.Errorf("password mismatch")
	}
	return nil
}

// Validate enforces minimum password requirements.
func (h *Hasher) Validate(plain string) error {
	if len(plain) < minLength {
		return fmt.Errorf("password must be at least %d characters", minLength)
	}
	return nil
}

// Legacy package-level functions for backward compatibility.

// Hash generates a bcrypt hash of the plaintext password.
func Hash(plain string) (string, error) {
	return NewHasher().Hash(plain)
}

// Verify checks that the plaintext password matches the bcrypt hash.
func Verify(hash, plain string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}

// Validate enforces minimum password requirements.
func Validate(plain string) error {
	return NewHasher().Validate(plain)
}
