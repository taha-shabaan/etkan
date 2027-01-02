package security

// SecureTokenHasher provides cryptographically strong opaque tokens and stable hashes for persistence.
// Implementations live in platform/security; application code depends on this interface only.
type SecureTokenHasher interface {
	// RandomHex returns a lowercase hex string of 2*byteLength characters.
	RandomHex(byteLength int) (string, error)
	// RandomNumericOTP returns a numeric string of exactly digits characters (e.g. 6 for OTP).
	RandomNumericOTP(digits int) (string, error)
	// HashOpaqueToken returns a deterministic hash suitable for storing instead of the raw token.
	HashOpaqueToken(token string) string
}
