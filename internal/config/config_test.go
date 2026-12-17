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
		SecureCookies:       true,
		Environment:         "production",
		ExternalURL:         "https://git.example.com",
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

func TestExternalURLValidation(t *testing.T) {
	cfg := validConfig()
	cfg.ExternalURL = ""
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "FORTERIA_EXTERNAL_URL") {
		t.Fatalf("production accepted missing external URL: %v", err)
	}
	cfg.ExternalURL = "http://git.example.com"
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "https") {
		t.Fatalf("production accepted insecure external URL: %v", err)
	}
	cfg.Environment = "development"
	cfg.ExternalURL = "http://127.0.0.1:18080/"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("development external URL rejected: %v", err)
	}
}

func TestExternalURLPortValidationByEnvironment(t *testing.T) {
	for _, environment := range []string{"production", "development"} {
		t.Run(environment, func(t *testing.T) {
			cfg := validConfig()
			cfg.Environment = environment
			cfg.SecureCookies = environment == "production"
			for _, externalURL := range []string{
				"https://git.example.com",
				"https://git.example.com:1",
				"https://git.example.com:443",
				"https://git.example.com:65535/",
				"https://127.0.0.1:443",
				"https://[2001:db8::1]",
				"https://[2001:db8::1]:443/",
			} {
				cfg.ExternalURL = externalURL
				if err := cfg.Validate(); err != nil {
					t.Fatalf("valid %s external URL %q rejected: %v", environment, externalURL, err)
				}
			}
			for _, externalURL := range []string{
				"https://git.example.com:0",
				"https://git.example.com:65536",
				"https://git.example.com:",
				"https://git.example.com:+80",
				"https://2001:db8::1",
			} {
				cfg.ExternalURL = externalURL
				if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "invalid external URL port") {
					t.Fatalf("invalid %s external URL %q error: %v", environment, externalURL, err)
				}
			}
			if environment == "development" {
				cfg.ExternalURL = "http://127.0.0.1:80/"
				if err := cfg.Validate(); err != nil {
					t.Fatalf("valid development HTTP URL rejected: %v", err)
				}
			}
		})
	}
}

func TestLoadDevelopmentExternalURLDefault(t *testing.T) {
	t.Setenv("FORTERIA_ENV", "development")
	t.Setenv("FORTERIA_EXTERNAL_URL", "")
	cfg := validConfig()
	for key, value := range map[string]string{
		"FORTERIA_DATABASE_URL":            cfg.DatabaseURL,
		"FORTERIA_GITALY_SOCKET":           cfg.GitalySocket,
		"FORTERIA_GITALY_TOKEN_FILE":       cfg.GitalyTokenFile,
		"FORTERIA_WORKHORSE_HEALTH_SOCKET": cfg.WorkhorseHealthSock,
		"FORTERIA_WORKHORSE_SECRET_FILE":   cfg.WorkhorseSecretFile,
		"FORTERIA_SHELL_SECRET_FILE":       cfg.ShellSecretFile,
	} {
		t.Setenv(key, value)
	}
	loaded, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ExternalURL != "http://127.0.0.1:18080" {
		t.Fatalf("unexpected development external URL: %q", loaded.ExternalURL)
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
		"FORTERIA_ENV":                     "development",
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
