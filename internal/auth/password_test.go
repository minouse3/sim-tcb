package auth

import (
	"strings"
	"testing"
)

func TestHashAndVerifyPassword_RoundTrip(t *testing.T) {
	hash, err := HashPassword("cahayabaru2026")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=65536,t=3,p=2$") {
		t.Fatalf("unexpected PHC hash prefix: %s", hash)
	}

	ok, err := VerifyPassword("cahayabaru2026", hash)
	if err != nil {
		t.Fatalf("VerifyPassword returned error: %v", err)
	}
	if !ok {
		t.Fatal("expected valid password to verify true")
	}

	ok, err = VerifyPassword("wrong-password", hash)
	if err != nil {
		t.Fatalf("VerifyPassword returned error on mismatch: %v", err)
	}
	if ok {
		t.Fatal("expected wrong password to verify false")
	}
}

func TestHashPassword_RejectsShortPassword(t *testing.T) {
	if _, err := HashPassword("short7"); err == nil {
		t.Fatal("expected error for password shorter than 8 characters")
	}
}

func TestHashPassword_UniqueSalts(t *testing.T) {
	h1, err := HashPassword("samepassword123")
	if err != nil {
		t.Fatalf("first hash failed: %v", err)
	}
	h2, err := HashPassword("samepassword123")
	if err != nil {
		t.Fatalf("second hash failed: %v", err)
	}
	if h1 == h2 {
		t.Fatal("expected unique salts to produce different hashes")
	}
}

func TestVerifyPassword_RejectsMalformedHash(t *testing.T) {
	cases := []string{
		"",
		"$bcrypt$invalid",
		"$argon2id$v=18$m=65536,t=3,p=2$abc$def",
		"$argon2id$v=19$m=0,t=3,p=2$abc$def",
	}
	for _, tc := range cases {
		ok, err := VerifyPassword("password123", tc)
		if err == nil || ok {
			t.Errorf("expected error for malformed hash %q, got ok=%v err=%v", tc, ok, err)
		}
	}
}
