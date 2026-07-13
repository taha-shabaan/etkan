package securetoken

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/etkan/server/internal/shared/contracts/security"
)

// Hasher implements security.SecureTokenHasher.
type Hasher struct{}

// New creates a new SecureTokenHasher.
func New() *Hasher {
	return &Hasher{}
}

var _ security.SecureTokenHasher = (*Hasher)(nil)

// RandomHex implements security.SecureTokenHasher.
func (*Hasher) RandomHex(byteLength int) (string, error) {
	b := make([]byte, byteLength)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("crypto/rand: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// RandomNumericOTP implements security.SecureTokenHasher.
func (*Hasher) RandomNumericOTP(digits int) (string, error) {
	if digits <= 0 {
		return "", fmt.Errorf("digits must be positive")
	}
	b := make([]byte, (digits+7)/8)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("crypto/rand: %w", err)
	}
	n := 0
	for i := 0; i < len(b); i++ {
		n = (n<<8 | int(b[i])) & 0x7fffffff
	}
	mod := 1
	for i := 0; i < digits; i++ {
		mod *= 10
	}
	return fmt.Sprintf("%0*d", digits, n%mod), nil
}

// HashOpaqueToken implements security.SecureTokenHasher.
func (*Hasher) HashOpaqueToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}
