// Package oauthstate provides AES-256-GCM token encryption and HMAC-SHA256 signed OAuth state payloads.
package oauthstate

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	ErrInvalidCiphertext = errors.New("invalid encrypted token payload")
	ErrInvalidState      = errors.New("invalid oauth state signature or format")
	ErrExpiredState      = errors.New("oauth state has expired")
)

// Cipher encrypts and decrypts sensitive OAuth tokens using AES-256-GCM.
type Cipher struct {
	aead cipher.AEAD
}

func NewCipher(secret string) (*Cipher, error) {
	key := sha256.Sum256([]byte(secret))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Cipher{aead: aead}, nil
}

func (c *Cipher) Encrypt(plaintext string) (string, error) {
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := c.aead.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.RawURLEncoding.EncodeToString(sealed), nil
}

func (c *Cipher) Decrypt(encoded string) (string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return "", ErrInvalidCiphertext
	}
	ns := c.aead.NonceSize()
	if len(raw) < ns {
		return "", ErrInvalidCiphertext
	}
	plain, err := c.aead.Open(nil, raw[:ns], raw[ns:], nil)
	if err != nil {
		return "", ErrInvalidCiphertext
	}
	return string(plain), nil
}

// Payload holds tenant-bound context embedded inside a signed OAuth state parameter.
type Payload struct {
	Nonce       string    `json:"nonce"`
	AcademyID   uuid.UUID `json:"academy_id"`
	AcademySlug string    `json:"academy_slug"`
	TeacherID   uuid.UUID `json:"teacher_id"`
	Provider    string    `json:"provider"`
	ExpiresAt   int64     `json:"exp"`
}

// StateCodec signs and verifies OAuth state tokens with HMAC-SHA256.
type StateCodec struct {
	key []byte
}

func NewStateCodec(secret string) *StateCodec {
	sum := sha256.Sum256([]byte(secret))
	return &StateCodec{key: sum[:]}
}

func (s *StateCodec) Sign(p Payload) (string, error) {
	body, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	encBody := base64.RawURLEncoding.EncodeToString(body)
	mac := s.computeMAC(encBody)
	return encBody + "." + mac, nil
}

func (s *StateCodec) Verify(token string, now time.Time) (Payload, error) {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return Payload{}, ErrInvalidState
	}
	expected := s.computeMAC(parts[0])
	if !hmac.Equal([]byte(parts[1]), []byte(expected)) {
		return Payload{}, ErrInvalidState
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return Payload{}, ErrInvalidState
	}
	var p Payload
	if err := json.Unmarshal(raw, &p); err != nil {
		return Payload{}, ErrInvalidState
	}
	if p.Nonce == "" || p.AcademyID == uuid.Nil || p.TeacherID == uuid.Nil || p.AcademySlug == "" || p.Provider == "" {
		return Payload{}, ErrInvalidState
	}
	if now.UTC().Unix() > p.ExpiresAt {
		return Payload{}, ErrExpiredState
	}
	return p, nil
}

func (s *StateCodec) computeMAC(encBody string) string {
	h := hmac.New(sha256.New, s.key)
	_, _ = h.Write([]byte(encBody))
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}
