package jwt

import (
	"testing"
	"time"
	"uuid"

	goJwt "github.com/golang-jwt/jwt/v5"

	"github.com/jethroTLOU/tokigura/internal/core/domain"
)

const testSecret = "super-secret-jwt-key-at-least-32-bytes"

func TestNewServiceValidation(t *testing.T) {
	t.Run("empty secret", func(t *testing.T) {
		_, err := NewService(Config{AccessTokenTTL: time.Minute})
		if err == nil {
			t.Fatal("expected error for empty secret")
		}
	})

	t.Run("zero TTL", func(t *testing.T) {
		_, err := NewService(Config{Secret: testSecret, AccessTokenTTL: 0})
		if err == nil {
			t.Fatal("expected error for zero TTL")
		}
	})

	t.Run("negative TTL", func(t *testing.T) {
		_, err := NewService(Config{Secret: testSecret, AccessTokenTTL: -time.Minute})
		if err == nil {
			t.Fatal("expected error for negative TTL")
		}
	})

	t.Run("empty issuer defaults to tokigura", func(t *testing.T) {
		svc, err := NewService(Config{Secret: testSecret, AccessTokenTTL: time.Minute})
		if err != nil {
			t.Fatalf("NewService unexpected error: %v", err)
		}
		if svc.issuer != "tokigura" {
			t.Errorf("issuer = %q, want %q", svc.issuer, "tokigura")
		}
	})
}

func TestGenerateAndParse(t *testing.T) {
	svc, err := NewService(Config{
		Secret:         testSecret,
		Issuer:         "tokigura-test",
		AccessTokenTTL: 15 * time.Minute,
	})
	if err != nil {
		t.Fatalf("NewService unexpected error: %v", err)
	}

	userID := uuid.NewV7()
	token1, err := svc.GenerateAccessToken(userID, domain.RoleAdmin)
	if err != nil {
		t.Fatalf("GenerateAccessToken(1): %v", err)
	}
	token2, err := svc.GenerateAccessToken(userID, domain.RoleAdmin)
	if err != nil {
		t.Fatalf("GenerateAccessToken(2): %v", err)
	}

	if token1 == token2 {
		t.Error("expected consecutive tokens to differ due to unique jti")
	}

	payload, err := svc.Parse(token1)
	if err != nil {
		t.Fatalf("Parse unexpected error: %v", err)
	}
	if payload.UserID != userID {
		t.Errorf("UserID = %s, want %s", payload.UserID, userID)
	}
	if payload.Role != domain.RoleAdmin {
		t.Errorf("Role = %s, want %s", payload.Role, domain.RoleAdmin)
	}
}

func TestParseRejectsInvalidTokens(t *testing.T) {
	svc, err := NewService(Config{
		Secret:         testSecret,
		Issuer:         "tokigura-test",
		AccessTokenTTL: 15 * time.Minute,
	})
	if err != nil {
		t.Fatalf("NewService unexpected error: %v", err)
	}

	otherSecretSvc, err := NewService(Config{
		Secret:         "another-secret-jwt-key-at-least-32-bytes",
		Issuer:         "tokigura-test",
		AccessTokenTTL: 15 * time.Minute,
	})
	if err != nil {
		t.Fatalf("NewService otherSecretSvc: %v", err)
	}

	otherIssuerSvc, err := NewService(Config{
		Secret:         testSecret,
		Issuer:         "wrong-issuer",
		AccessTokenTTL: 15 * time.Minute,
	})
	if err != nil {
		t.Fatalf("NewService otherIssuerSvc: %v", err)
	}

	userID := uuid.NewV7()
	wrongSecretToken, err := otherSecretSvc.GenerateAccessToken(userID, domain.RoleUser)
	if err != nil {
		t.Fatalf("GenerateAccessToken wrongSecret: %v", err)
	}
	wrongIssuerToken, err := otherIssuerSvc.GenerateAccessToken(userID, domain.RoleUser)
	if err != nil {
		t.Fatalf("GenerateAccessToken wrongIssuer: %v", err)
	}

	expiredToken, err := signTestClaims(t, testSecret, Claims{
		Issuer:    "tokigura-test",
		Subject:   userID.String(),
		IssuedAt:  goJwt.NewNumericDate(time.Now().Add(-2 * time.Hour)),
		ExpiresAt: goJwt.NewNumericDate(time.Now().Add(-1 * time.Hour)),
		Role:      domain.RoleUser,
	})
	if err != nil {
		t.Fatalf("sign expired token: %v", err)
	}

	nonUUIDSubjectToken, err := signTestClaims(t, testSecret, Claims{
		Issuer:    "tokigura-test",
		Subject:   "not-a-uuid",
		IssuedAt:  goJwt.NewNumericDate(time.Now()),
		ExpiresAt: goJwt.NewNumericDate(time.Now().Add(time.Hour)),
		Role:      domain.RoleUser,
	})
	if err != nil {
		t.Fatalf("sign non-uuid subject token: %v", err)
	}

	tests := []struct {
		name  string
		token string
	}{
		{name: "wrong secret", token: wrongSecretToken},
		{name: "wrong issuer", token: wrongIssuerToken},
		{name: "expired token", token: expiredToken},
		{name: "non-uuid subject", token: nonUUIDSubjectToken},
		{name: "malformed token", token: "not.a.jwt"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, parseErr := svc.Parse(tc.token); parseErr == nil {
				t.Errorf("Parse(%s) succeeded, want error", tc.name)
			}
		})
	}
}

func signTestClaims(t *testing.T, secret string, claims Claims) (string, error) {
	t.Helper()

	tok := goJwt.NewWithClaims(goJwt.SigningMethodHS256, claims)
	return tok.SignedString([]byte(secret))
}
