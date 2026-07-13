// Package security defines contracts for security-related operations.
package security

// PasswordHasher handles password hashing and verification.
type PasswordHasher interface {
	// Hash generates a secure hash of the given password.
	Hash(password string) (string, error)

	// Verify checks if the given password matches the hash.
	Verify(password, hash string) error

	// Validate checks if a password meets security requirements.
	Validate(password string) error
}
