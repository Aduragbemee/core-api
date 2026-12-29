package auth

import (
	"testing"
	"time"

	"github.com/Aduragbemee/core-api/internal/domain"
	"github.com/google/uuid"
)

func TestTokenManager_GenerateAndParse(t *testing.T) {
	tm := NewTokenManager("super-secret-test-key-32-bytes-minimum!", 15*time.Minute, 24*time.Hour, "test-issuer")
	u := &domain.User{
		ID:    uuid.New(),
		Email: "artist@aduragbemeesings.com",
		Role:  domain.RoleAdmin,
	}

	token, exp, err := tm.GenerateAccessToken(u)
	if err != nil {
		t.Fatalf("GenerateAccessToken failed: %v", err)
	}
	if exp.Before(time.Now().UTC()) {
		t.Fatalf("expected expiration in the future")
	}

	claims, err := tm.ParseAccessToken(token)
	if err != nil {
		t.Fatalf("ParseAccessToken failed: %v", err)
	}
	if claims.UserID != u.ID || claims.Email != u.Email || claims.Role != u.Role {
		t.Fatalf("claims mismatch: got %+v", claims)
	}
}

func TestPasswordHashing(t *testing.T) {
	hash, err := HashPassword("MyStrongPassword!123")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if !VerifyPassword(hash, "MyStrongPassword!123") {
		t.Fatalf("expected password verification to succeed")
	}
	if VerifyPassword(hash, "WrongPassword") {
		t.Fatalf("expected wrong password verification to fail")
	}
}
