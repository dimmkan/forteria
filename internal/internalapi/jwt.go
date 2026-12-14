package internalapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"time"
)

var ErrInvalidServiceToken = errors.New("invalid service authentication")

type Verifier struct {
	workhorseSecret []byte
	shellSecret     []byte
	now             func() time.Time
}

func NewVerifier(workhorsePath, shellPath string) (*Verifier, error) {
	workhorseEncoded, err := os.ReadFile(workhorsePath)
	if err != nil {
		return nil, err
	}
	workhorseSecret, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(workhorseEncoded)))
	if err != nil || len(workhorseSecret) != 32 {
		return nil, errors.New("invalid workhorse secret")
	}
	shellSecret, err := os.ReadFile(shellPath)
	if err != nil {
		return nil, err
	}
	shellSecret = []byte(strings.TrimSpace(string(shellSecret)))
	if len(shellSecret) == 0 {
		return nil, errors.New("invalid shell secret")
	}
	return &Verifier{workhorseSecret: workhorseSecret, shellSecret: shellSecret, now: time.Now}, nil
}

func (v *Verifier) VerifyWorkhorse(token string) bool {
	return v.verify(token, v.workhorseSecret, "gitlab-workhorse", 5*time.Minute)
}

func (v *Verifier) VerifyShell(token string) bool {
	return v.verify(token, v.shellSecret, "gitlab-shell", 2*time.Minute)
}

func (v *Verifier) verify(token string, secret []byte, issuer string, maxAge time.Duration) bool {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return false
	}
	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return false
	}
	var header struct {
		Algorithm string `json:"alg"`
	}
	if json.Unmarshal(headerBytes, &header) != nil || header.Algorithm != "HS256" {
		return false
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(parts[0] + "." + parts[1]))
	if !hmac.Equal(signature, mac.Sum(nil)) {
		return false
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return false
	}
	var claims struct {
		Issuer    string  `json:"iss"`
		IssuedAt  float64 `json:"iat"`
		ExpiresAt float64 `json:"exp"`
	}
	if json.Unmarshal(payloadBytes, &claims) != nil || claims.Issuer != issuer || claims.IssuedAt == 0 {
		return false
	}
	now := v.now()
	issuedAt := time.Unix(int64(claims.IssuedAt), 0)
	if issuedAt.After(now.Add(30*time.Second)) || now.Sub(issuedAt) > maxAge {
		return false
	}
	return claims.ExpiresAt == 0 || now.Before(time.Unix(int64(claims.ExpiresAt), 0))
}
