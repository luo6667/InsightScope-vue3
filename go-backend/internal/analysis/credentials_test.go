package analysis

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCredentialsRoundTripAndJobBinding(t *testing.T) {
	key := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32)))
	cipher, err := NewCredentials(key)
	if err != nil {
		t.Fatal(err)
	}
	config := AIConfig{APIKey: "secret-api-key", BaseURL: "https://api.example.com", Model: "model-a", Temperature: 0.2}
	nonce, encrypted, err := cipher.Encrypt(42, config)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encrypted), config.APIKey) {
		t.Fatal("API key exposed in ciphertext")
	}
	got, err := cipher.Decrypt(42, nonce, encrypted)
	if err != nil || got != config {
		t.Fatalf("round trip: %+v %v", got, err)
	}
	if _, err := cipher.Decrypt(43, nonce, encrypted); err == nil {
		t.Fatal("ciphertext accepted for another job")
	}
	encrypted[0] ^= 1
	if _, err := cipher.Decrypt(42, nonce, encrypted); err == nil {
		t.Fatal("tampered ciphertext accepted")
	}
}

func TestCredentialsRejectsInvalidKey(t *testing.T) {
	if _, err := NewCredentials(""); err == nil || !strings.Contains(err.Error(), "未设置 ANALYSIS_ENCRYPTION_KEY") {
		t.Fatalf("missing key should explain how to set it: %v", err)
	}
	if _, err := NewCredentials("short"); err == nil {
		t.Fatal("short key accepted")
	}
	if _, err := NewCredentials(base64.StdEncoding.EncodeToString([]byte(strings.Repeat("x", 16)))); err == nil {
		t.Fatal("16-byte key accepted")
	}
}

func TestLoadCredentialsReusesLocalKeyForManualStart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "analysis.key")
	key := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32)))
	if err := os.WriteFile(path, []byte(key+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	getenv := func(string) string { return "" }
	loaded, err := LoadCredentials(getenv, path)
	if err != nil {
		t.Fatal(err)
	}
	nonce, ciphertext, err := loaded.Encrypt(1, AIConfig{APIKey: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := loaded.Decrypt(1, nonce, ciphertext); err != nil {
		t.Fatal(err)
	}
	other := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("x", 32)))
	if _, err := LoadCredentials(func(name string) string {
		if name == "ANALYSIS_ENCRYPTION_KEY" {
			return other
		}
		return ""
	}, path); err == nil {
		t.Fatal("mismatched environment key accepted")
	}
	if _, err := LoadCredentials(func(name string) string {
		if name == "GO_ENV" {
			return "production"
		}
		return ""
	}, path); err == nil {
		t.Fatal("production read the local development key")
	}
}
