package auth

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestNormalizeAndValidateRegister(t *testing.T) {
	in := NormalizeRegister(RegisterInput{
		Username:    "  Alice_01 ",
		Email:       "  Alice@Example.COM ",
		DisplayName: "  林夏  ",
		Password:    " study2026 ",
	})
	if in.Username != "alice_01" || in.Email != "alice@example.com" || in.DisplayName != "林夏" {
		t.Fatalf("unexpected normalization: %+v", in)
	}
	if in.Password != " study2026 " {
		t.Fatal("password must not be trimmed")
	}
	if fields := ValidateRegister(in); len(fields) != 0 {
		t.Fatalf("valid input rejected: %v", fields)
	}

	invalid := []struct {
		name  string
		input RegisterInput
		field string
	}{
		{"empty", RegisterInput{}, "username"},
		{"username starts with digit", RegisterInput{Username: "1alice", Email: "a@b.co", DisplayName: "A", Password: "abcdefg1"}, "username"},
		{"username too short", RegisterInput{Username: "ab", Email: "a@b.co", DisplayName: "A", Password: "abcdefg1"}, "username"},
		{"username too long", RegisterInput{Username: strings.Repeat("a", 21), Email: "a@b.co", DisplayName: "A", Password: "abcdefg1"}, "username"},
		{"username hyphen", RegisterInput{Username: "alice-1", Email: "a@b.co", DisplayName: "A", Password: "abcdefg1"}, "username"},
		{"email missing tld", RegisterInput{Username: "alice", Email: "a@b", DisplayName: "A", Password: "abcdefg1"}, "email"},
		{"email spaces", RegisterInput{Username: "alice", Email: "a b@c.co", DisplayName: "A", Password: "abcdefg1"}, "email"},
		{"display name empty", RegisterInput{Username: "alice", Email: "a@b.co", DisplayName: "  ", Password: "abcdefg1"}, "displayName"},
		{"display name too long", RegisterInput{Username: "alice", Email: "a@b.co", DisplayName: strings.Repeat("夏", 31), Password: "abcdefg1"}, "displayName"},
		{"password too short", RegisterInput{Username: "alice", Email: "a@b.co", DisplayName: "A", Password: "abc1234"}, "password"},
		{"password only letters", RegisterInput{Username: "alice", Email: "a@b.co", DisplayName: "A", Password: "abcdefgh"}, "password"},
		{"password only digits", RegisterInput{Username: "alice", Email: "a@b.co", DisplayName: "A", Password: "12345678"}, "password"},
		{"password too many bytes", RegisterInput{Username: "alice", Email: "a@b.co", DisplayName: "A", Password: strings.Repeat("密", 25) + "1a"}, "password"},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			fields := ValidateRegister(NormalizeRegister(tc.input))
			if fields[tc.field] == "" {
				t.Fatalf("expected field %q error, got %v", tc.field, fields)
			}
		})
	}
}

func TestPasswordProblemUnicode(t *testing.T) {
	if msg := PasswordProblem("我的密码2026"); msg != "" {
		t.Fatalf("unicode letters and digits should be allowed: %s", msg)
	}
	if msg := PasswordProblem(strings.Repeat("a", 72) + "1"); msg == "" {
		t.Fatal("bcrypt cannot safely hash more than 72 bytes")
	}
	if utf8.RuneCountInString("我的密码2026") < 8 {
		t.Fatal("test fixture is wrong")
	}
}

func TestTokens(t *testing.T) {
	token, hash, err := NewSessionToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(token) != 43 {
		t.Fatalf("unexpected session token length: %d", len(token))
	}
	if len(hash) != 32 || string(hash) != string(HashSessionToken(token)) {
		t.Fatal("session token hash mismatch")
	}
	token2, _, err := NewSessionToken()
	if err != nil || token2 == token {
		t.Fatalf("session tokens should be unique: %v", err)
	}
	csrf1, err := NewCSRFToken()
	if err != nil {
		t.Fatal(err)
	}
	csrf2, err := NewCSRFToken()
	if err != nil || csrf1 == csrf2 || len(csrf1) != 64 {
		t.Fatalf("unexpected CSRF token: len=%d err=%v", len(csrf1), err)
	}
	if !SecureEqual(csrf1, csrf1) || SecureEqual(csrf1, csrf2) {
		t.Fatal("constant-time compare behaves incorrectly")
	}
}

func TestPasswordHash(t *testing.T) {
	hash, err := HashPassword("study2026", 4)
	if err != nil {
		t.Fatal(err)
	}
	if hash == "study2026" || !strings.HasPrefix(hash, "$2") {
		t.Fatalf("password was not bcrypt-hashed: %q", hash)
	}
	if !VerifyPassword(hash, "study2026") || VerifyPassword(hash, "study2027") {
		t.Fatal("bcrypt verification failed")
	}
}
