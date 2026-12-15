package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"time"
)

const SessionCookieName = "forteria_session"

type Session struct {
	ID        int64
	UserID    int64
	ExpiresAt time.Time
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
	if count, err := result.RowsAffected(); err != nil || count != 1 {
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
		return ErrInvalidCredentials
	}
	digest := sha256.Sum256([]byte(token))
	if len(stored) != len(digest) || subtle.ConstantTimeCompare(stored, digest[:]) != 1 {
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
	return err
}

func opaqueToken(prefix string) (string, error) {
	value := make([]byte, 32)
	if _, err := rand.Read(value); err != nil {
		return "", errors.New("generate secure token")
	}
	return prefix + base64.RawURLEncoding.EncodeToString(value), nil
}
