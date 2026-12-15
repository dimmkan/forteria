package config

import (
	"strings"
	"testing"
	"time"
)

func validConfig() Config {
	return Config{
		HTTPAddress:         "127.0.0.1:8080",
		DatabaseURL:         "postgres://forteria@localhost/forteria?sslmode=disable",
		GitalySocket:        "/run/forteria/gitaly.socket",
		GitalyTokenFile:     "/etc/forteria/secrets/gitaly_token",
		WorkhorseHealthSock: "/run/forteria/workhorse-health.socket",
		WorkhorseSecretFile: "/etc/forteria/secrets/workhorse.secret",
		ShellSecretFile:     "/etc/forteria/secrets/shell_token",
		DependencyTimeout:   time.Second,
		ShutdownTimeout:     time.Second,
		ReconcileInterval:   time.Second,
	}
}

func TestValidate(t *testing.T) {
	if err := validConfig().Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
}

func TestValidateMissing(t *testing.T) {
	cfg := validConfig()
	cfg.DatabaseURL = ""
	cfg.GitalySocket = ""
	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "FORTERIA_DATABASE_URL") || !strings.Contains(err.Error(), "FORTERIA_GITALY_SOCKET") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidateRejectsInsecureProductionCookies(t *testing.T) {
	cfg := validConfig()
	cfg.Environment = "production"
	cfg.SecureCookies = false
	if err := cfg.Validate(); err == nil {
		t.Fatal("production accepted insecure cookies")
	}
	cfg.Environment = "development"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("explicit development mode rejected: %v", err)
	}
}

func TestValidateRejectsRelativeSocket(t *testing.T) {
	cfg := validConfig()
	cfg.WorkhorseHealthSock = "workhorse.socket"
	if err := cfg.Validate(); err == nil {
		t.Fatal("relative socket accepted")
	}
}

func TestValidateRejectsInvalidDatabaseURL(t *testing.T) {
	cfg := validConfig()
	cfg.DatabaseURL = "file:///tmp/database"
	if err := cfg.Validate(); err == nil {
		t.Fatal("non-postgres URL accepted")
	}
}

func TestLoadTimeouts(t *testing.T) {
	for key, value := range map[string]string{
		"FORTERIA_DATABASE_URL":            "postgres://forteria@localhost/forteria?sslmode=disable",
		"FORTERIA_GITALY_SOCKET":           "/run/gitaly.socket",
		"FORTERIA_GITALY_TOKEN_FILE":       "/run/token",
		"FORTERIA_WORKHORSE_HEALTH_SOCKET": "/run/workhorse.socket",
		"FORTERIA_WORKHORSE_SECRET_FILE":   "/run/workhorse.secret",
		"FORTERIA_SHELL_SECRET_FILE":       "/run/shell.secret",
		"FORTERIA_DEPENDENCY_TIMEOUT":      "3s",
		"FORTERIA_SHUTDOWN_TIMEOUT":        "4s",
	} {
		t.Setenv(key, value)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DependencyTimeout != 3*time.Second || cfg.ShutdownTimeout != 4*time.Second {
		t.Fatalf("timeouts not loaded: %+v", cfg)
	}
}
