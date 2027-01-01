package oauthstate_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/etkan/server/internal/platform/security/oauthstate"
	"github.com/google/uuid"
)

func TestCipher_EncryptDecryptAndTamperDetection(t *testing.T) {
	cipher, err := oauthstate.NewCipher("test-master-secret-key")
	if err != nil {
		t.Fatalf("new cipher: %v", err)
	}
	c1, err := cipher.Encrypt("ya29.super-secret-access-token")
	if err != nil {
		t.Fatalf("encrypt 1: %v", err)
	}
	c2, err := cipher.Encrypt("ya29.super-secret-access-token")
	if err != nil {
		t.Fatalf("encrypt 2: %v", err)
	}
	if c1 == c2 {
		t.Fatalf("expected random nonces to produce distinct ciphertexts")
	}
	if strings.Contains(c1, "super-secret") {
		t.Fatalf("ciphertext leaked plaintext")
	}
	got, err := cipher.Decrypt(c1)
	if err != nil || got != "ya29.super-secret-access-token" {
		t.Fatalf("decrypt mismatch: got %q err=%v", got, err)
	}
	if _, err := cipher.Decrypt(c1[:len(c1)-2] + "AA"); !errors.Is(err, oauthstate.ErrInvalidCiphertext) {
		t.Fatalf("expected ErrInvalidCiphertext on tampered payload, got %v", err)
	}
}

func TestStateCodec_SignVerifyExpiryAndTampering(t *testing.T) {
	codec := oauthstate.NewStateCodec("state-hmac-secret")
	now := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)

	payload := oauthstate.Payload{
		Nonce:       "nonce-abc",
		AcademyID:   uuid.Must(uuid.NewV7()),
		AcademySlug: "alnoor",
		TeacherID:   uuid.Must(uuid.NewV7()),
		Provider:    "zoom",
		ExpiresAt:   now.Add(10 * time.Minute).Unix(),
	}
	token, err := codec.Sign(payload)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	verified, err := codec.Verify(token, now.Add(10*time.Minute))
	if err != nil {
		t.Fatalf("verify at exact expiresAt boundary: %v", err)
	}
	if verified.AcademyID != payload.AcademyID || verified.AcademySlug != "alnoor" || verified.TeacherID != payload.TeacherID || verified.Provider != "zoom" || verified.Nonce != "nonce-abc" {
		t.Fatalf("unexpected verified payload: %+v", verified)
	}

	if _, err := codec.Verify(token, now.Add(10*time.Minute+time.Second)); !errors.Is(err, oauthstate.ErrExpiredState) {
		t.Fatalf("expected ErrExpiredState 1s past expiresAt, got %v", err)
	}

	otherCodec := oauthstate.NewStateCodec("wrong-secret")
	if _, err := otherCodec.Verify(token, now); !errors.Is(err, oauthstate.ErrInvalidState) {
		t.Fatalf("expected ErrInvalidState with wrong key, got %v", err)
	}

	parts := strings.Split(token, ".")
	if _, err := codec.Verify(parts[0]+"x."+parts[1], now); !errors.Is(err, oauthstate.ErrInvalidState) {
		t.Fatalf("expected ErrInvalidState on tampered payload, got %v", err)
	}
	for _, bad := range []string{"", "nodot", "a.b.c", ".sig", "payload."} {
		if _, err := codec.Verify(bad, now); !errors.Is(err, oauthstate.ErrInvalidState) {
			t.Fatalf("expected ErrInvalidState for %q, got %v", bad, err)
		}
	}
}
