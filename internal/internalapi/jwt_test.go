package internalapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestVerifier(t *testing.T) {
	directory := t.TempDir()
	workhorseSecret := []byte("01234567890123456789012345678901")
	workhorsePath := filepath.Join(directory, "workhorse.secret")
	shellPath := filepath.Join(directory, "shell.secret")
	if err := os.WriteFile(workhorsePath, []byte(base64.StdEncoding.EncodeToString(workhorseSecret)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(shellPath, []byte("shell-test-secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	verifier, err := NewVerifier(workhorsePath, shellPath)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	token := serviceToken(t, workhorseSecret, "gitlab-workhorse", now, now.Add(time.Minute))
	if !verifier.VerifyWorkhorse(token) || verifier.VerifyShell(token) {
		t.Fatal("valid workhorse token rejected or confused with shell token")
	}
	if verifier.VerifyWorkhorse(serviceToken(t, workhorseSecret, "other", now, now.Add(time.Minute))) {
		t.Fatal("wrong issuer accepted")
	}
	if verifier.VerifyWorkhorse(serviceToken(t, workhorseSecret, "gitlab-workhorse", now.Add(-time.Hour), now.Add(-time.Minute))) {
		t.Fatal("stale token accepted")
	}
}

func serviceToken(t *testing.T, secret []byte, issuer string, issuedAt, expiresAt time.Time) string {
	t.Helper()
	header, _ := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	claims, _ := json.Marshal(map[string]any{"iss": issuer, "iat": issuedAt.Unix(), "exp": expiresAt.Unix()})
	unsigned := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(claims)
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(unsigned))
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
