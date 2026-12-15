package groups

import (
	"context"
	"database/sql"
	"errors"
)

func ValidRole(role int) bool {
	return role == 10 || role == 20 || role == 30 || role == 40 || role == 50
}

func (s *Store) ListMembers(ctx context.Context, namespaceID int64) ([]Member, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT u.id, u.username, u.name, gm.access_level, gm.created_at
		FROM group_members gm JOIN users u ON u.id = gm.user_id
		WHERE gm.namespace_id = $1 AND u.active ORDER BY lower(u.name), lower(u.username), u.id`, namespaceID)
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

func (s *Store) AddMember(ctx context.Context, namespaceID int64, userID int64, username string, role int, creatorID int64) (Member, error) {
	if !ValidRole(role) {
		return Member{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Member{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(741852965, $1)`, namespaceID); err != nil {
		return Member{}, err
	}
	var kind string
	if err := tx.QueryRowContext(ctx, `SELECT kind FROM namespaces WHERE id = $1`, namespaceID).Scan(&kind); err != nil || kind != "group" {
		return Member{}, ErrInvalidInput
	}
	var member Member
	member.AccessLevel = role
	if userID > 0 {
		err = tx.QueryRowContext(ctx, `SELECT id, username, name, created_at FROM users WHERE id = $1 AND active`, userID).Scan(
			&member.UserID, &member.Username, &member.Name, &member.CreatedAt)
	} else {
		err = tx.QueryRowContext(ctx, `SELECT id, username, name, created_at FROM users WHERE lower(username) = lower($1) AND active`, username).Scan(
			&member.UserID, &member.Username, &member.Name, &member.CreatedAt)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return Member{}, ErrMemberNotFound
	}
	if err != nil {
		return Member{}, err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO group_members(namespace_id, user_id, access_level, created_by)
		VALUES ($1, $2, $3, $4)`, namespaceID, member.UserID, role, creatorID)
	if isUniqueViolation(err) {
		return Member{}, ErrConflict
	}
	if err != nil {
		return Member{}, err
	}
	if err := tx.Commit(); err != nil {
		return Member{}, err
	}
	member.ID = member.UserID
	return member, nil
}

func (s *Store) UpdateMember(ctx context.Context, namespaceID, userID int64, role int) (Member, error) {
	if !ValidRole(role) {
		return Member{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Member{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(741852965, $1)`, namespaceID); err != nil {
		return Member{}, err
	}
	var oldRole int
	if err := tx.QueryRowContext(ctx, `SELECT access_level FROM group_members WHERE namespace_id = $1 AND user_id = $2`, namespaceID, userID).Scan(&oldRole); errors.Is(err, sql.ErrNoRows) {
		return Member{}, ErrMemberNotFound
	} else if err != nil {
		return Member{}, err
	}
	if oldRole == 50 && role < 50 {
		if err := ensureRemainingOwner(ctx, tx, namespaceID, userID); err != nil {
			return Member{}, err
		}
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE group_members SET access_level = $3, updated_at = now() WHERE namespace_id = $1 AND user_id = $2`, namespaceID, userID, role); err != nil {
		return Member{}, err
	}
	var member Member
	if err := tx.QueryRowContext(ctx, `
		SELECT u.id, u.username, u.name, gm.created_at FROM group_members gm JOIN users u ON u.id = gm.user_id
		WHERE gm.namespace_id = $1 AND gm.user_id = $2`, namespaceID, userID).Scan(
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

func (s *Store) RemoveMember(ctx context.Context, namespaceID, userID int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(741852965, $1)`, namespaceID); err != nil {
		return err
	}
	var role int
	if err := tx.QueryRowContext(ctx, `SELECT access_level FROM group_members WHERE namespace_id = $1 AND user_id = $2`, namespaceID, userID).Scan(&role); errors.Is(err, sql.ErrNoRows) {
		return ErrMemberNotFound
	} else if err != nil {
		return err
	}
	if role == 50 {
		if err := ensureRemainingOwner(ctx, tx, namespaceID, userID); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM group_members WHERE namespace_id = $1 AND user_id = $2`, namespaceID, userID); err != nil {
		return err
	}
	return tx.Commit()
}

func ensureRemainingOwner(ctx context.Context, tx *sql.Tx, namespaceID, userID int64) error {
	var remaining int
	err := tx.QueryRowContext(ctx, `
		WITH RECURSIVE ancestors AS (
		  SELECT id, parent_id FROM namespaces WHERE id = $1
		  UNION ALL SELECT n.id, n.parent_id FROM namespaces n JOIN ancestors a ON n.id = a.parent_id
		)
		SELECT COUNT(DISTINCT gm.user_id) FROM group_members gm
		JOIN ancestors a ON a.id = gm.namespace_id JOIN users u ON u.id = gm.user_id
		WHERE gm.access_level = 50 AND gm.user_id <> $2 AND u.active`, namespaceID, userID).Scan(&remaining)
	if err != nil {
		return err
	}
	if remaining == 0 {
		return ErrLastOwner
	}
	return nil
}
