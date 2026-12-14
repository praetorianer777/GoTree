package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// UserSummary is an account as listed for administrators.
type UserSummary struct {
	User
	CreatedAt   string     `json:"createdAt"`
	LastLoginAt *string    `json:"lastLoginAt"`
	Trees       []UserTree `json:"trees"`
}

// UserTree is a tree a user belongs to, with their role in it.
type UserTree struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

// ListUsers returns every account, ordered by username, with the trees
// each belongs to.
func (s *Store) ListUsers(ctx context.Context) ([]UserSummary, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, username, display_name, role, created_at, last_login_at
		FROM users ORDER BY username COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []UserSummary{}
	index := map[int64]int{}
	for rows.Next() {
		var u UserSummary
		var last sql.NullString
		if err := rows.Scan(&u.ID, &u.Username, &u.DisplayName, &u.Role, &u.CreatedAt, &last); err != nil {
			return nil, err
		}
		u.LastLoginAt = strPtr(last)
		u.Trees = []UserTree{}
		index[u.ID] = len(list)
		list = append(list, u)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = s.DB.QueryContext(ctx, `
		SELECT m.user_id, t.id, t.name, m.role
		FROM tree_members m JOIN trees t ON t.id = m.tree_id
		ORDER BY t.name, t.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var uid int64
		var t UserTree
		if err := rows.Scan(&uid, &t.ID, &t.Name, &t.Role); err != nil {
			return nil, err
		}
		if i, ok := index[uid]; ok {
			list[i].Trees = append(list[i].Trees, t)
		}
	}
	return list, rows.Err()
}

// UserByUsername finds an account by its username, ignoring case.
func (s *Store) UserByUsername(ctx context.Context, username string) (User, error) {
	var u User
	err := s.DB.QueryRowContext(ctx, `
		SELECT id, username, display_name, role FROM users WHERE username = ?`,
		strings.TrimSpace(username)).Scan(&u.ID, &u.Username, &u.DisplayName, &u.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

// SetPassword replaces a user's password, following the rules of setup,
// and ends all of their sessions so that whoever knew the old one is
// signed out. API tokens keep working.
func (s *Store) SetPassword(ctx context.Context, userID int64, password string) error {
	if err := ValidatePassword(password); err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ?, updated_at = ? WHERE id = ?`, string(hash), s.now(), userID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID)
		return err
	})
}

// SetUserRole changes a user's instance role: UserRoleAdmin or UserRoleUser.
func (s *Store) SetUserRole(ctx context.Context, userID int64, role string) error {
	if !oneOf(role, UserRoleAdmin, UserRoleUser) {
		return &ValidationError{Fields: map[string]string{"role": "must be admin or user"}}
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE users SET role = ?, updated_at = ? WHERE id = ?`, role, s.now(), userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
