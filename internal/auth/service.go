package auth

import (
	"context"
	"database/sql"
	"errors"
	"net/mail"
	"strings"
	"unicode/utf8"

	"forteria.dev/forteria/internal/namespaces"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrConflict     = errors.New("resource already exists")
	ErrInvalidInput = errors.New("invalid user input")
)

type User struct {
	ID          int64  `json:"id"`
	Username    string `json:"username"`
	Email       string `json:"email"`
	Name        string `json:"name"`
	State       string `json:"state"`
	NamespaceID int64  `json:"namespace_id"`
}

type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

func (s *Service) Register(ctx context.Context, username, email, name, password string) (User, error) {
	email = strings.TrimSpace(email)
	name = strings.TrimSpace(name)
	if !validEmail(email) || name == "" || utf8.RuneCountInString(name) > 255 {
		return User{}, ErrInvalidInput
	}
	return s.createWithPassword(ctx, username, email, name, password)
}

func (s *Service) CreateWithPassword(ctx context.Context, username, password string) (User, error) {
	return s.createWithPassword(ctx, username, "", username, password)
}

func (s *Service) createWithPassword(ctx context.Context, username, email, name, password string) (User, error) {
	username = strings.TrimSpace(username)
	if !namespaces.ValidPath(username, true) {
		return User{}, ErrInvalidInput
	}
	hash, err := HashPassword(password)
	if err != nil {
		return User{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(741852964)`); err != nil {
		return User{}, err
	}
	var reserved bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM reserved_paths WHERE path = lower($1))`, username).Scan(&reserved); err != nil {
		return User{}, err
	}
	if reserved {
		return User{}, ErrInvalidInput
	}
	var user User
	user.Username = username
	user.Email = email
	user.Name = name
	user.State = "active"
	err = tx.QueryRowContext(ctx, `
		INSERT INTO users(username, email, name, password_hash) VALUES ($1, NULLIF($2, ''), $3, $4)
		RETURNING id`, username, email, name, hash).Scan(&user.ID)
	if isUniqueViolation(err) {
		return User{}, ErrConflict
	}
	if err != nil {
		return User{}, err
	}
	err = tx.QueryRowContext(ctx, `
		INSERT INTO namespaces(owner_id, kind, path, full_path, depth, visibility, name)
		VALUES ($1, 'personal', $2, $2, 0, 'public', $3) RETURNING id`, user.ID, username, name).Scan(&user.NamespaceID)
	if isUniqueViolation(err) {
		return User{}, ErrConflict
	}
	if err != nil {
		return User{}, err
	}
	return user, tx.Commit()
}

func (s *Service) AuthenticatePassword(ctx context.Context, login, password string) (User, error) {
	login = strings.TrimSpace(login)
	var user User
	var hash sql.NullString
	err := s.db.QueryRowContext(ctx, `
		SELECT u.id, u.username, COALESCE(u.email, ''), u.name, u.password_hash, n.id
		FROM users u JOIN namespaces n ON n.owner_id = u.id AND n.kind = 'personal'
		WHERE (lower(u.username) = lower($1) OR lower(u.email) = lower($1)) AND u.active`, login).Scan(
		&user.ID, &user.Username, &user.Email, &user.Name, &hash, &user.NamespaceID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return User{}, err
	}
	if errors.Is(err, sql.ErrNoRows) || !VerifyPassword(hash.String, password) {
		return User{}, ErrInvalidCredentials
	}
	user.State = "active"
	return user, nil
}

func (s *Service) CurrentUser(ctx context.Context, userID int64) (User, error) {
	var user User
	err := s.db.QueryRowContext(ctx, `
		SELECT u.id, u.username, COALESCE(u.email, ''), u.name, n.id
		FROM users u JOIN namespaces n ON n.owner_id = u.id AND n.kind = 'personal'
		WHERE u.id = $1 AND u.active`, userID).Scan(&user.ID, &user.Username, &user.Email, &user.Name, &user.NamespaceID)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrInvalidCredentials
	}
	user.State = "active"
	return user, err
}

func validEmail(value string) bool {
	if len(value) < 3 || len(value) > 254 || strings.ContainsAny(value, "\r\n") {
		return false
	}
	address, err := mail.ParseAddress(value)
	return err == nil && address.Name == "" && address.Address == value && strings.Contains(value, "@")
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
