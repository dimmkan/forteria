package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

const (
	ScopeReadRepository  = "read_repository"
	ScopeWriteRepository = "write_repository"
)

var ErrInvalidCredentials = errors.New("invalid credentials")

type Actor struct {
	UserID    int64
	Username  string
	TokenID   int64
	SessionID int64
	Browser   bool
	Scopes    map[string]bool
}

func (a *Actor) CanReadRepository() bool {
	return a != nil && (a.Browser || a.Scopes[ScopeReadRepository] || a.Scopes[ScopeWriteRepository])
}

func (a *Actor) CanWriteRepository() bool {
	return a != nil && (a.Browser || a.Scopes[ScopeWriteRepository])
}

type Token struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	Name      string    `json:"name"`
	Scopes    []string  `json:"scopes"`
	ExpiresAt time.Time `json:"expires_at"`
}

type TokenService struct {
	db *sql.DB
}

func NewTokenService(db *sql.DB) *TokenService {
	return &TokenService{db: db}
}

func (s *TokenService) Create(ctx context.Context, userID int64, name string, scopes []string, expiresAt time.Time) (Token, string, error) {
	scopes, err := normalizeScopes(scopes)
	if err != nil {
		return Token{}, "", err
	}
	if name == "" || len(name) > 100 {
		return Token{}, "", errors.New("token name must contain between 1 and 100 characters")
	}
	if expiresAt.IsZero() {
		return Token{}, "", errors.New("token expiration is required")
	}
	var secretBytes [32]byte
	if _, err := rand.Read(secretBytes[:]); err != nil {
		return Token{}, "", errors.New("generate token")
	}
	secret := "forteria_pat_" + base64.RawURLEncoding.EncodeToString(secretBytes[:])
	digest := sha256.Sum256([]byte(secret))
	token := Token{UserID: userID, Name: name, Scopes: scopes, ExpiresAt: expiresAt}
	err = s.db.QueryRowContext(ctx, `
		INSERT INTO personal_access_tokens(user_id, name, token_digest, scopes, expires_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id`, userID, name, digest[:], strings.Join(scopes, ","), expiresAt).Scan(&token.ID)
	if err != nil {
		return Token{}, "", errors.New("store token")
	}
	return token, secret, nil
}

func (s *TokenService) Revoke(ctx context.Context, userID, tokenID int64) error {
	result, err := s.db.ExecContext(ctx, `
		UPDATE personal_access_tokens SET revoked_at = now()
		WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL`, tokenID, userID)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *TokenService) Authenticate(ctx context.Context, username, secret string) (*Actor, error) {
	if username == "" || secret == "" {
		return nil, ErrInvalidCredentials
	}
	return s.authenticate(ctx, secret, "u.username = $2", username)
}

func (s *TokenService) AuthenticateToken(ctx context.Context, secret string) (*Actor, error) {
	if secret == "" {
		return nil, ErrInvalidCredentials
	}
	return s.authenticate(ctx, secret, "TRUE")
}

func (s *TokenService) authenticate(ctx context.Context, secret, condition string, args ...any) (*Actor, error) {
	digest := sha256.Sum256([]byte(secret))
	queryArgs := []any{digest[:]}
	queryArgs = append(queryArgs, args...)
	var actor Actor
	var scopes string
	err := s.db.QueryRowContext(ctx, `
		SELECT u.id, u.username, p.id, p.scopes
		FROM personal_access_tokens p
		JOIN users u ON u.id = p.user_id
		WHERE p.token_digest = $1 AND `+condition+`
		  AND u.active AND p.revoked_at IS NULL AND p.expires_at > now()`, queryArgs...).Scan(
		&actor.UserID, &actor.Username, &actor.TokenID, &scopes)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInvalidCredentials
	}
	if err != nil {
		return nil, err
	}
	actor.Scopes = make(map[string]bool)
	for _, scope := range strings.Split(scopes, ",") {
		actor.Scopes[scope] = true
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE personal_access_tokens SET last_used_at = now() WHERE id = $1`, actor.TokenID); err != nil {
		return nil, err
	}
	return &actor, nil
}

func normalizeScopes(scopes []string) ([]string, error) {
	set := make(map[string]bool, len(scopes))
	for _, scope := range scopes {
		switch scope {
		case ScopeReadRepository, ScopeWriteRepository:
			set[scope] = true
		default:
			return nil, fmt.Errorf("unsupported token scope")
		}
	}
	if len(set) == 0 {
		return nil, errors.New("at least one token scope is required")
	}
	result := make([]string, 0, len(set))
	for scope := range set {
		result = append(result, scope)
	}
	sort.Strings(result)
	return result, nil
}
