package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"database/sql/driver"
	"encoding/base64"
	"errors"
	"net"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

const (
	SessionCookieName = "forteria_session"
	PreAuthCookieName = "forteria_pre_auth_session"
	preAuthSessionTTL = 30 * time.Minute
)

type PreAuthSession struct {
	ID        int64
	ExpiresAt time.Time
}

type Session struct {
	ID        int64
	UserID    int64
	ExpiresAt time.Time
}

var ErrSessionStore = errors.New("session store unavailable")

type SessionStoreError struct {
	Operation string
	Class     string
	Detail    string
}

func (e *SessionStoreError) Error() string {
	return ErrSessionStore.Error()
}

func (e *SessionStoreError) Unwrap() error {
	return ErrSessionStore
}

func newSessionStoreError(operation string, err error) error {
	storeErr := &SessionStoreError{Operation: operation, Class: "store", Detail: "query_failed"}
	var pgErr *pgconn.PgError
	var netErr net.Error
	switch {
	case errors.Is(err, driver.ErrBadConn):
		storeErr.Class = "driver"
		storeErr.Detail = "bad_connection"
	case errors.As(err, &pgErr):
		storeErr.Class = "postgresql"
		storeErr.Detail = "sqlstate_" + pgErr.Code
	case errors.Is(err, context.DeadlineExceeded):
		storeErr.Class = "timeout"
		storeErr.Detail = "deadline_exceeded"
	case errors.Is(err, context.Canceled):
		storeErr.Class = "canceled"
		storeErr.Detail = "request_canceled"
	case errors.As(err, &netErr):
		storeErr.Class = "network"
		storeErr.Detail = "network_error"
		if netErr.Timeout() {
			storeErr.Detail = "timeout"
		}
	}
	return storeErr
}

func mapCSRFQueryError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidCredentials
	}
	return newSessionStoreError("session.csrf.verify", err)
}

type SessionService struct {
	db  *sql.DB
	ttl time.Duration
	now func() time.Time
}

func NewSessionService(db *sql.DB, ttl time.Duration) *SessionService {
	return &SessionService{db: db, ttl: ttl, now: time.Now}
}

func (s *SessionService) Create(ctx context.Context, userID int64) (Session, string, string, error) {
	token, err := opaqueToken("forteria_session_")
	if err != nil {
		return Session{}, "", "", err
	}
	csrf, err := opaqueToken("forteria_csrf_")
	if err != nil {
		return Session{}, "", "", err
	}
	session := Session{UserID: userID, ExpiresAt: s.now().Add(s.ttl)}
	tokenDigest := sha256.Sum256([]byte(token))
	csrfDigest := sha256.Sum256([]byte(csrf))
	err = s.db.QueryRowContext(ctx, `
		INSERT INTO browser_sessions(user_id, token_digest, csrf_digest, expires_at)
		VALUES ($1, $2, $3, $4) RETURNING id`, userID, tokenDigest[:], csrfDigest[:], session.ExpiresAt).Scan(&session.ID)
	return session, token, csrf, err
}

func (s *SessionService) IssuePreAuth(ctx context.Context, previousToken string) (PreAuthSession, string, string, error) {
	token, err := opaqueToken("forteria_pre_auth_session_")
	if err != nil {
		return PreAuthSession{}, "", "", err
	}
	csrf, err := opaqueToken("forteria_csrf_")
	if err != nil {
		return PreAuthSession{}, "", "", err
	}
	session := PreAuthSession{ExpiresAt: s.now().Add(preAuthSessionTTL)}
	tokenDigest := sha256.Sum256([]byte(token))
	csrfDigest := sha256.Sum256([]byte(csrf))
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return PreAuthSession{}, "", "", err
	}
	defer tx.Rollback()
	if previousToken != "" {
		previousDigest := sha256.Sum256([]byte(previousToken))
		if _, err := tx.ExecContext(ctx, `
			UPDATE pre_auth_sessions SET revoked_at = now()
			WHERE token_digest = $1 AND revoked_at IS NULL`, previousDigest[:]); err != nil {
			return PreAuthSession{}, "", "", err
		}
	}
	err = tx.QueryRowContext(ctx, `
		INSERT INTO pre_auth_sessions(token_digest, csrf_digest, expires_at)
		VALUES ($1, $2, $3) RETURNING id`, tokenDigest[:], csrfDigest[:], session.ExpiresAt).Scan(&session.ID)
	if err != nil {
		return PreAuthSession{}, "", "", err
	}
	return session, token, csrf, tx.Commit()
}

func (s *SessionService) ConsumePreAuth(ctx context.Context, token, csrf string) error {
	if token == "" || csrf == "" {
		return ErrInvalidCredentials
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	tokenDigest := sha256.Sum256([]byte(token))
	var sessionID int64
	var stored []byte
	err = tx.QueryRowContext(ctx, `
		SELECT id, csrf_digest FROM pre_auth_sessions
		WHERE token_digest = $1 AND revoked_at IS NULL AND expires_at > now()
		FOR UPDATE`, tokenDigest[:]).Scan(&sessionID, &stored)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidCredentials
	}
	if err != nil {
		return err
	}
	csrfDigest := sha256.Sum256([]byte(csrf))
	if !equalDigest(stored, csrfDigest[:]) {
		return ErrInvalidCredentials
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE pre_auth_sessions SET revoked_at = now(), last_used_at = now()
		WHERE id = $1 AND revoked_at IS NULL AND expires_at > now()`, sessionID)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return ErrInvalidCredentials
	}
	return tx.Commit()
}

func (s *SessionService) Authenticate(ctx context.Context, token string) (*Actor, *Session, error) {
	if token == "" {
		return nil, nil, ErrInvalidCredentials
	}
	digest := sha256.Sum256([]byte(token))
	var actor Actor
	var session Session
	err := s.db.QueryRowContext(ctx, `
		SELECT u.id, u.username, b.id, b.expires_at
		FROM browser_sessions b JOIN users u ON u.id = b.user_id
		WHERE b.token_digest = $1 AND b.revoked_at IS NULL AND b.expires_at > now() AND u.active`, digest[:]).Scan(
		&actor.UserID, &actor.Username, &session.ID, &session.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrInvalidCredentials
	}
	if err != nil {
		return nil, nil, err
	}
	actor.Browser = true
	actor.SessionID = session.ID
	actor.Scopes = map[string]bool{}
	session.UserID = actor.UserID
	if _, err := s.db.ExecContext(ctx, `UPDATE browser_sessions SET last_used_at = now() WHERE id = $1`, session.ID); err != nil {
		return nil, nil, err
	}
	return &actor, &session, nil
}

func (s *SessionService) NewCSRF(ctx context.Context, sessionID int64) (string, error) {
	token, err := opaqueToken("forteria_csrf_")
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256([]byte(token))
	result, err := s.db.ExecContext(ctx, `
		UPDATE browser_sessions SET csrf_digest = $1
		WHERE id = $2 AND revoked_at IS NULL AND expires_at > now()`, digest[:], sessionID)
	if err != nil {
		return "", err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return "", err
	}
	if count != 1 {
		return "", ErrInvalidCredentials
	}
	return token, nil
}

func (s *SessionService) VerifyCSRF(ctx context.Context, sessionID int64, token string) error {
	if token == "" {
		return ErrInvalidCredentials
	}
	var stored []byte
	err := s.db.QueryRowContext(ctx, `
		SELECT csrf_digest FROM browser_sessions
		WHERE id = $1 AND revoked_at IS NULL AND expires_at > now()`, sessionID).Scan(&stored)
	if err != nil {
		return mapCSRFQueryError(err)
	}
	digest := sha256.Sum256([]byte(token))
	if !equalDigest(stored, digest[:]) {
		return ErrInvalidCredentials
	}
	return nil
}

func (s *SessionService) Revoke(ctx context.Context, sessionID int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE browser_sessions SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL`, sessionID)
	return err
}

func (s *SessionService) CleanupExpired(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `
		DELETE FROM browser_sessions
		WHERE expires_at <= now() OR (revoked_at IS NOT NULL AND revoked_at < now() - interval '30 days')`)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
		DELETE FROM pre_auth_sessions
		WHERE expires_at <= now() OR (revoked_at IS NOT NULL AND revoked_at < now() - interval '30 days')`)
	return err
}

func equalDigest(stored, provided []byte) bool {
	return len(stored) == sha256.Size && len(provided) == sha256.Size && subtle.ConstantTimeCompare(stored, provided) == 1
}

func opaqueToken(prefix string) (string, error) {
	value := make([]byte, 32)
	if _, err := rand.Read(value); err != nil {
		return "", errors.New("generate secure token")
	}
	return prefix + base64.RawURLEncoding.EncodeToString(value), nil
}
