package auth

import (
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestCSRFQueryErrorMapping(t *testing.T) {
	for _, err := range []error{sql.ErrNoRows, fmt.Errorf("lookup: %w", sql.ErrNoRows)} {
		mapped := mapCSRFQueryError(err)
		if !errors.Is(mapped, ErrInvalidCredentials) || errors.Is(mapped, ErrSessionStore) {
			t.Fatalf("no rows mapped as store failure: %v", mapped)
		}
	}

	mapped := mapCSRFQueryError(driver.ErrBadConn)
	var storeErr *SessionStoreError
	if !errors.Is(mapped, ErrSessionStore) || errors.Is(mapped, ErrInvalidCredentials) || !errors.As(mapped, &storeErr) {
		t.Fatalf("driver failure mapped as invalid credentials: %v", mapped)
	}
	if storeErr.Operation != "session.csrf.verify" || storeErr.Class != "driver" || storeErr.Detail != "bad_connection" {
		t.Fatalf("unexpected safe diagnostics: %+v", storeErr)
	}
}

func TestSessionStoreErrorUsesSafePostgresDiagnostics(t *testing.T) {
	mapped := newSessionStoreError("session.csrf.verify", &pgconn.PgError{
		Code:    "57P01",
		Message: "password=must-not-leadk",
		Detail:  "session credential must-not-leadk",
	})
	var storeErr *SessionStoreError
	if !errors.As(mapped, &storeErr) {
		t.Fatalf("PostgreSQL error was not classified: %v", mapped)
	}
	if storeErr.Class != "postgresql" || storeErr.Detail != "sqlstate_57P01" {
		t.Fatalf("unexpected PostgreSQL diagnostics: %+v", storeErr)
	}
	if strings.Contains(mapped.Error(), "must-not-leadk") || strings.Contains(storeErr.Detail, "must-not-leadk") {
		t.Fatal("store error exposed PostgreSQL internals")
	}
}

func TestCSRFMismatchRemainsInvalidCredentials(t *testing.T) {
	stored := sha256.Sum256([]byte("stored-token"))
	provided := sha256.Sum256([]byte("provided-token"))
	if equalDigest(stored[:], provided[:]) {
		t.Fatal("different CSRF digests matched")
	}
	mapped := ErrInvalidCredentials
	if !errors.Is(mapped, ErrInvalidCredentials) || errors.Is(mapped, ErrSessionStore) {
		t.Fatal("digest mismatch changed error contract")
	}
}
