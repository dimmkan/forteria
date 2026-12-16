package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"forteria.dev/forteria/internal/weburl"
)

const (
	defaultHTTPAddress       = "127.0.0.1:8080"
	defaultTimeout           = 2 * time.Second
	defaultShutdown          = 15 * time.Second
	defaultReconcileInterval = 5 * time.Second
	defaultExternalURL       = "http://127.0.0.1:18080"
)

type Config struct {
	HTTPAddress         string
	DatabaseURL         string
	GitalySocket        string
	GitalyTokenFile     string
	WorkhorseHealthSock string
	WorkhorseSecretFile string
	ShellSecretFile     string
	DependencyTimeout   time.Duration
	ShutdownTimeout     time.Duration
	ReconcileInterval   time.Duration
	SignupEnabled       bool
	SecureCookies       bool
	SessionTTL          time.Duration
	Environment         string
	ExternalURL         string
}

func Load() (Config, error) {
	cfg := Config{
		HTTPAddress:         value("FORTERIA_HTTP_ADDR", defaultHTTPAddress),
		DatabaseURL:         os.Getenv("FORTERIA_DATABASE_URL"),
		GitalySocket:        os.Getenv("FORTERIA_GITALY_SOCKET"),
		GitalyTokenFile:     os.Getenv("FORTERIA_GITALY_TOKEN_FILE"),
		WorkhorseHealthSock: os.Getenv("FORTERIA_WORKHORSE_HEALTH_SOCKET"),
		WorkhorseSecretFile: os.Getenv("FORTERIA_WORKHORSE_SECRET_FILE"),
		ShellSecretFile:     os.Getenv("FORTERIA_SHELL_SECRET_FILE"),
		DependencyTimeout:   defaultTimeout,
		ShutdownTimeout:     defaultShutdown,
		ReconcileInterval:   defaultReconcileInterval,
		SessionTTL:          7 * 24 * time.Hour,
		Environment:         value("FORTERIA_ENV", "production"),
		SecureCookies:       true,
	}
	if cfg.Environment == "development" {
		cfg.SecureCookies = false
		cfg.ExternalURL = value("FORTERIA_EXTERNAL_URL", defaultExternalURL)
	} else {
		cfg.ExternalURL = os.Getenv("FORTERIA_EXTERNAL_URL")
	}

	var err error
	if raw := os.Getenv("FORTERIA_DEPENDENCY_TIMEOUT"); raw != "" {
		cfg.DependencyTimeout, err = time.ParseDuration(raw)
		if err != nil {
			return Config{}, fmt.Errorf("FORTERIA_DEPENDENCY_TIMEOUT: %w", err)
		}
	}
	if raw := os.Getenv("FORTERIA_SHUTDOWN_TIMEOUT"); raw != "" {
		cfg.ShutdownTimeout, err = time.ParseDuration(raw)
		if err != nil {
			return Config{}, fmt.Errorf("FORTERIA_SHUTDOWN_TIMEOUT: %w", err)
		}
	}
	if raw := os.Getenv("FORTERIA_RECONCILE_INTERVAL"); raw != "" {
		cfg.ReconcileInterval, err = time.ParseDuration(raw)
		if err != nil {
			return Config{}, fmt.Errorf("FORTERIA_RECONCILE_INTERVAL: %w", err)
		}
	}
	if raw := os.Getenv("FORTERIA_SESSION_TTL"); raw != "" {
		cfg.SessionTTL, err = time.ParseDuration(raw)
		if err != nil {
			return Config{}, fmt.Errorf("FORTERIA_SESSION_TTL: %w", err)
		}
	}
	for key, target := range map[string]*bool{
		"FORTERIA_SIGNUP_ENABLED": &cfg.SignupEnabled,
		"FORTERIA_SECURE_COOKIES": &cfg.SecureCookies,
	} {
		if raw := os.Getenv(key); raw != "" {
			parsed, parseErr := strconv.ParseBool(raw)
			if parseErr != nil {
				return Config{}, fmt.Errorf("%s must be a boolean", key)
			}
			*target = parsed
		}
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	cfg.ExternalURL, _ = weburl.Normalize(cfg.ExternalURL)
	return cfg, nil
}

func (c Config) Validate() error {
	var missing []string
	if c.DatabaseURL == "" {
		missing = append(missing, "FORTERIA_DATABASE_URL")
	}
	for name, path := range map[string]string{
		"FORTERIA_GITALY_SOCKET":           c.GitalySocket,
		"FORTERIA_GITALY_TOKEN_FILE":       c.GitalyTokenFile,
		"FORTERIA_WORKHORSE_HEALTH_SOCKET": c.WorkhorseHealthSock,
		"FORTERIA_WORKHORSE_SECRET_FILE":   c.WorkhorseSecretFile,
		"FORTERIA_SHELL_SECRET_FILE":       c.ShellSecretFile,
	} {
		if path == "" {
			missing = append(missing, name)
		} else if !filepath.IsAbs(path) && !strings.HasPrefix(path, "/") {
			return fmt.Errorf("%s must be an absolute path", name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing required configuration: %s", strings.Join(missing, ", "))
	}
	if _, _, err := net.SplitHostPort(c.HTTPAddress); err != nil {
		return fmt.Errorf("FORTERIA_HTTP_ADDR: %w", err)
	}
	u, err := url.Parse(c.DatabaseURL)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		return fmt.Errorf("FORTERIA_DATABASE_URL must be a valid postgres URL")
	}
	if c.DependencyTimeout <= 0 || c.ShutdownTimeout <= 0 || c.ReconcileInterval <= 0 || c.SessionTTL < 0 {
		return fmt.Errorf("timeouts must be positive")
	}
	if c.Environment != "" && c.Environment != "production" && c.Environment != "development" {
		return fmt.Errorf("FORTERIA_ENV must be production or development")
	}
	if c.Environment == "production" && !c.SecureCookies {
		return fmt.Errorf("FORTERIA_SECURE_COOKIES cannot be disabled in production")
	}
	externalURL, err := weburl.Normalize(c.ExternalURL)
	if err != nil {
		return err
	}
	if c.Environment != "development" && !strings.HasPrefix(externalURL, "https://") {
		return fmt.Errorf("FORTERIA_EXTERNAL_URL must use https in production")
	}
	return nil
}

func value(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
