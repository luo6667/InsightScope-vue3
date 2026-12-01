package auth

import "testing"

func TestPasswordAndCSRF(t *testing.T) {
	if _, err := HashPassword("too-short"); err == nil {
		t.Fatal("short password accepted")
	}
	hash, err := HashPassword("this-is-a-long-password")
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPassword(hash, "this-is-a-long-password") || CheckPassword(hash, "wrong-password") {
		t.Fatal("password comparison failed")
	}
	if !VerifyCSRF("random-session", CSRFToken("random-session")) || VerifyCSRF("random-session", CSRFToken("other-session")) {
		t.Fatal("CSRF token must be bound to the session")
	}
}
