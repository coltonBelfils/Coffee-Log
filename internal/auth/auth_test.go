package auth

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestPasswordHashAndVerify(t *testing.T) {
	hash, err := HashPassword("correct-horse-battery", FastTestArgon2Params)
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$") {
		t.Errorf("unexpected hash format: %q", hash)
	}

	ok, err := VerifyPassword("correct-horse-battery", hash)
	if err != nil || !ok {
		t.Fatalf("VerifyPassword valid = %v, %v; want true, nil", ok, err)
	}
	ok, err = VerifyPassword("wrong-password-1234", hash)
	if err != nil || ok {
		t.Fatalf("VerifyPassword invalid = %v, %v; want false, nil", ok, err)
	}

	if _, err := HashPassword("short", FastTestArgon2Params); err == nil {
		t.Error("expected error for short password")
	}
	if _, err := HashPassword(strings.Repeat("a", MaxPasswordLength+1), FastTestArgon2Params); err == nil {
		t.Error("expected error for oversized password")
	}
	if _, err := VerifyPassword("anything123", "not-a-phc-hash"); err == nil {
		t.Error("expected error for malformed hash")
	}
}

func TestJWTSignerIssueVerifyTamperAndExpiry(t *testing.T) {
	now := time.Date(2026, 12, 31, 2, 0, 0, 0, time.UTC)
	signer, err := NewJWTSigner([]byte("0123456789abcdef0123456789abcdef"), func() time.Time { return now })
	if err != nil {
		t.Fatalf("NewJWTSigner failed: %v", err)
	}

	tok, exp, err := signer.IssueAccessToken("user-1", "admin", 15*time.Minute)
	if err != nil {
		t.Fatalf("IssueAccessToken failed: %v", err)
	}
	if !exp.Equal(now.Add(15 * time.Minute)) {
		t.Errorf("exp = %v, want %v", exp, now.Add(15*time.Minute))
	}

	claims, err := signer.VerifyAccessToken(tok)
	if err != nil {
		t.Fatalf("VerifyAccessToken failed: %v", err)
	}
	if claims.UserID != "user-1" || claims.Role != "admin" {
		t.Errorf("unexpected claims: %+v", claims)
	}

	// Tampered signature rejected.
	if _, err := signer.VerifyAccessToken(tok + "x"); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("tampered err = %v, want ErrInvalidToken", err)
	}

	// Expired token rejected.
	now = now.Add(16 * time.Minute)
	if _, err := signer.VerifyAccessToken(tok); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("expired err = %v, want ErrInvalidToken", err)
	}

	if _, err := NewJWTSigner([]byte("too-short"), nil); err == nil {
		t.Error("expected error for short jwt secret")
	}
}

func TestOpaqueTokenAndHash(t *testing.T) {
	t1, err := GenerateOpaqueToken(32)
	if err != nil {
		t.Fatalf("GenerateOpaqueToken: %v", err)
	}
	t2, err := GenerateOpaqueToken(32)
	if err != nil {
		t.Fatalf("GenerateOpaqueToken: %v", err)
	}
	if t1 == t2 {
		t.Fatal("expected distinct random tokens")
	}
	if len(HashToken(t1)) != 64 {
		t.Errorf("HashToken length = %d, want 64 hex chars", len(HashToken(t1)))
	}
}
