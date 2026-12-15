package projects

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"forteria.dev/forteria/internal/groups"
)

var ErrLastOwner = errors.New("personal project owner cannot be removed or demoted")

type Member struct {
	ID          int64     `json:"id"`
	UserID      int64     `json:"user_id"`
	Username    string    `json:"username"`
	Name        string    `json:"name"`
	AccessLevel int       `json:"access_level"`
	CreatedAt   time.Time `json:"created_at"`
}

func (s *Store) ListMembers(ctx context.Context, projectID int64) ([]Member, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT u.id, u.username, u.name, pm.access_level, pm.created_at
		FROM project_members pm JOIN users u ON u.id = pm.user_id
		WHERE pm.project_id = $1 AND u.active ORDER BY lower(u.name), lower(u.username), u.id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	members := []Member{}
	for rows.Next() {
		var member Member
		if err := rows.Scan(&member.UserID, &member.Username, &member.Name, &member.AccessLevel, &member.CreatedAt); err != nil {
			return nil, err
		}
		member.ID = member.UserID
		members = append(members, member)
	}
	return members, rows.Err()
}

func (s *Store) AddMember(ctx context.Context, projectID, userID int64, username string, role int) (Member, error) {
	if !groups.ValidRole(role) {
		return Member{}, ErrInvalidInput
	}
	var member Member
	member.AccessLevel = role
	var err error
	if userID > 0 {
		err = s.db.QueryRowContext(ctx, `SELECT id, username, name, created_at FROM users WHERE id = $1 AND active`, userID).Scan(
			&member.UserID, &member.Username, &member.Name, &member.CreatedAt)
	} else {
		err = s.db.QueryRowContext(ctx, `SELECT id, username, name, created_at FROM users WHERE lower(username) = lower($1) AND active`, username).Scan(
			&member.UserID, &member.Username, &member.Name, &member.CreatedAt)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return Member{}, groups.ErrMemberNotFound
	}
	if err != nil {
		return Member{}, err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO project_members(project_id, user_id, access_level) VALUES ($1, $2, $3)`, projectID, member.UserID, role)
	if err != nil {
		return Member{}, ErrConflict
	}
	member.ID = member.UserID
	return member, nil
}

func (s *Store) UpdateMember(ctx context.Context, projectID, userID int64, role int) (Member, error) {
	if !groups.ValidRole(role) {
		return Member{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Member{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(741852966, $1)`, projectID); err != nil {
		return Member{}, err
	}
	var oldRole int
	if err := tx.QueryRowContext(ctx, `SELECT access_level FROM project_members WHERE project_id = $1 AND user_id = $2`, projectID, userID).Scan(&oldRole); errors.Is(err, sql.ErrNoRows) {
		return Member{}, groups.ErrMemberNotFound
	} else if err != nil {
		return Member{}, err
	}
	if oldRole == 50 && role < 50 {
		if err := checkPersonalOwner(ctx, tx, projectID, userID); err != nil {
			return Member{}, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE project_members SET access_level = $3 WHERE project_id = $1 AND user_id = $2`, projectID, userID, role); err != nil {
		return Member{}, err
	}
	var member Member
	if err := tx.QueryRowContext(ctx, `SELECT u.id, u.username, u.name, pm.created_at FROM project_members pm JOIN users u ON u.id = pm.user_id WHERE pm.project_id = $1 AND pm.user_id = $2`, projectID, userID).Scan(
		&member.UserID, &member.Username, &member.Name, &member.CreatedAt); err != nil {
		return Member{}, err
	}
	if err := tx.Commit(); err != nil {
		return Member{}, err
	}
	member.ID = member.UserID
	member.AccessLevel = role
	return member, nil
}

func (s *Store) RemoveMember(ctx context.Context, projectID, userID int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(741852966, $1)`, projectID); err != nil {
		return err
	}
	var role int
	if err := tx.QueryRowContext(ctx, `SELECT access_level FROM project_members WHERE project_id = $1 AND user_id = $2`, projectID, userID).Scan(&role); errors.Is(err, sql.ErrNoRows) {
		return groups.ErrMemberNotFound
	} else if err != nil {
		return err
	}
	if role == 50 {
		if err := checkPersonalOwner(ctx, tx, projectID, userID); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM project_members WHERE project_id = $1 AND user_id = $2`, projectID, userID); err != nil {
		return err
	}
	return tx.Commit()
}

func checkPersonalOwner(ctx context.Context, tx *sql.Tx, projectID, userID int64) error {
	var personalOwner bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS(SELECT 1 FROM projects p JOIN namespaces n ON n.id = p.namespace_id
		WHERE p.id = $1 AND n.kind = 'personal' AND n.owner_id = $2)`, projectID, userID).Scan(&personalOwner); err != nil {
		return err
	}
	if personalOwner {
		return ErrLastOwner
	}
	return nil
}
