package auth

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestPasswordHashAndVerify(t *testing.T) {
	hash, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := VerifyPassword("correct horse battery", hash); err != nil || !ok {
		t.Fatalf("expected correct password to verify, ok=%v err=%v", ok, err)
	}
	if ok, _ := VerifyPassword("wrong password", hash); ok {
		t.Fatal("expected wrong password to fail")
	}
	if _, err := VerifyPassword("x", "not-a-hash"); err == nil {
		t.Fatal("expected error for malformed hash")
	}
}

func TestTokenRoundTripAndExpiry(t *testing.T) {
	tm := NewTokenManager("test-secret-that-is-at-least-32-characters", time.Hour)
	id := uuid.New()
	tok, err := tm.Issue(id, "buyer")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := tm.Parse(tok)
	if err != nil {
		t.Fatal(err)
	}
	if claims.Subject != id.String() || claims.Role != "buyer" {
		t.Fatalf("unexpected claims: %+v", claims)
	}

	other := NewTokenManager("a-different-secret-also-32-characters-long", time.Hour)
	if _, err := other.Parse(tok); err == nil {
		t.Fatal("expected token signed with another secret to be rejected")
	}

	expired := NewTokenManager("test-secret-that-is-at-least-32-characters", -time.Minute)
	old, _ := expired.Issue(id, "buyer")
	if _, err := tm.Parse(old); err == nil {
		t.Fatal("expected expired token to be rejected")
	}
}
