package auth

import (
	"strings"
	"testing"
	"time"
)

func TestPasswordArgon2id(t *testing.T) {
	first, err := HashPassword("correct-horse")
	if err != nil {
		t.Fatal(err)
	}
	second, err := HashPassword("correct-horse")
	if err != nil {
		t.Fatal(err)
	}
	if first == second || first == "correct-horse" {
		t.Fatal("password salts are not independent")
	}
	if !strings.HasPrefix(first, "$argon2id$v=19$m=65536,t=3,p=2$") {
		t.Fatalf("encoded hash lacks Argon2id parameters: %q", first)
	}
	if !VerifyPassword(first, "correct-horse") || VerifyPassword(first, "wrong-password") {
		t.Fatal("password verification mismatch")
	}
	if VerifyPassword("not-a-hash", "correct-horse") {
		t.Fatal("malformed hash accepted")
	}
}

func TestLoginThrottle(t *testing.T) {
	throttle := NewLoginThrottle()
	now := time.Now()
	throttle.now = func() time.Time { return now }
	for range 4 {
		throttle.Fail("ip|user")
	}
	if _, allowed := throttle.Allow("ip|user"); !allowed {
		t.Fatal("fourth failure blocked too early")
	}
	throttle.Fail("ip|user")
	if _, allowed := throttle.Allow("ip|user"); allowed {
		t.Fatal("fifth failure did not block login")
	}
	now = now.Add(61 * time.Second)
	if _, allowed := throttle.Allow("ip|user"); !allowed {
		t.Fatal("throttle did not expire")
	}
}
