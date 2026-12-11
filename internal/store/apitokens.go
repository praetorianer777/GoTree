package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

// API token roles.
const (
	TokenRoleRead = "read"
	TokenRoleEdit = "edit"
)

// APITokenPrefix starts every API token, so leaked tokens are easy to
// recognise in logs and by secret scanners.
const APITokenPrefix = "gotree_"

// APIToken lets a script or companion app act for a user in one tree.
type APIToken struct {
	ID         int64   `json:"id"`
	Name       string  `json:"name"`
	Role       string  `json:"role"`
	CreatedAt  string  `json:"createdAt"`
	ExpiresAt  *string `json:"expiresAt"`
	LastUsedAt *string `json:"lastUsedAt"`
	RevokedAt  *string `json:"revokedAt"`
	// Token is only returned when the token is created; afterwards only its
	// hash is known.
	Token string `json:"token,omitempty"`
}

// APITokenInput creates an API token. ExpiresOn is a day (YYYY-MM-DD) the
// token works through, or empty for no expiry.
type APITokenInput struct {
	Name      string `json:"name"`
	Role      string `json:"role"`
	ExpiresOn string `json:"expiresOn"`
}

// CreateAPIToken makes a token for the actor's user in the actor's tree.
// An edit token needs a user who may edit; the plain token is returned
// only here.
func (s *Store) CreateAPIToken(ctx context.Context, a Actor, in APITokenInput) (APIToken, error) {
	in.Name = strings.TrimSpace(in.Name)
	var v validator
	v.check(in.Name != "" && utf8.RuneCountInString(in.Name) <= 120, "name", "give the token a name of at most 120 characters")
	v.check(oneOf(in.Role, TokenRoleRead, TokenRoleEdit), "role", "must be read or edit")
	v.check(in.Role != TokenRoleEdit || a.CanEdit(), "role", "you can only view this tree, so the token can only read")
	expires := s.expiresOn(&v, in.ExpiresOn)
	if err := v.err(); err != nil {
		return APIToken{}, err
	}

	raw, err := newToken()
	if err != nil {
		return APIToken{}, err
	}
	token := APITokenPrefix + raw
	var t APIToken
	err = s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			INSERT INTO api_tokens (user_id, tree_id, name, token_hash, role, created_at, expires_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			a.UserID, a.TreeID, in.Name, hashToken(token), in.Role, s.now(), expires)
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		list, err := s.apiTokens(ctx, tx, a, `id = ?`, id)
		if err != nil {
			return err
		}
		t = list[0]
		return s.logChange(ctx, tx, a, "api_token", id, "create", nil, t)
	})
	t.Token = token
	return t, err
}

// ListAPITokens lists the actor's own tokens in the actor's tree, newest
// first, revoked ones too.
func (s *Store) ListAPITokens(ctx context.Context, a Actor) ([]APIToken, error) {
	return s.apiTokens(ctx, s.DB, a, `1 = 1`)
}

// RevokeAPIToken stops one of the actor's tokens from working. The row
// stays, so the list still shows when it was last used.
func (s *Store) RevokeAPIToken(ctx context.Context, a Actor, id int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		before, err := s.apiTokens(ctx, tx, a, `id = ?`, id)
		if err != nil {
			return err
		}
		if len(before) == 0 {
			return ErrNotFound
		}
		if _, err := tx.ExecContext(ctx, `UPDATE api_tokens SET revoked_at = coalesce(revoked_at, ?) WHERE id = ?`, s.now(), id); err != nil {
			return err
		}
		after, err := s.apiTokens(ctx, tx, a, `id = ?`, id)
		if err != nil {
			return err
		}
		return s.logChange(ctx, tx, a, "api_token", id, "update", before[0], after[0])
	})
}

func (s *Store) apiTokens(ctx context.Context, q queryer, a Actor, where string, args ...any) ([]APIToken, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT id, name, role, created_at, expires_at, last_used_at, revoked_at
		FROM api_tokens WHERE user_id = ? AND tree_id = ? AND `+where+` ORDER BY created_at DESC, id DESC`,
		append([]any{a.UserID, a.TreeID}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []APIToken{}
	for rows.Next() {
		var t APIToken
		var expires, used, revoked sql.NullString
		if err := rows.Scan(&t.ID, &t.Name, &t.Role, &t.CreatedAt, &expires, &used, &revoked); err != nil {
			return nil, err
		}
		t.ExpiresAt, t.LastUsedAt, t.RevokedAt = strPtr(expires), strPtr(used), strPtr(revoked)
		list = append(list, t)
	}
	return list, rows.Err()
}

// SessionByAPIToken resolves a bearer token into a session of its user in
// its tree. Unknown, revoked and expired tokens give ErrNotFound alike. The
// role is the token's, capped by the user's current role, so a demoted user's
// edit token only reads; without a membership the session has no tree. Use
// is recorded at most once a minute, to keep requests free of writes.
func (s *Store) SessionByAPIToken(ctx context.Context, token string) (Session, error) {
	if !strings.HasPrefix(token, APITokenPrefix) {
		return Session{}, ErrNotFound
	}
	now := s.Now().UTC()
	var sess Session
	var tokenRole string
	var treeID int64
	var expires, memberRole sql.NullString
	err := s.DB.QueryRowContext(ctx, `
		SELECT t.id, t.name, t.role, t.tree_id, t.expires_at, u.id, u.username, u.display_name, u.role, m.role
		FROM api_tokens t
		JOIN users u ON u.id = t.user_id
		LEFT JOIN tree_members m ON m.tree_id = t.tree_id AND m.user_id = t.user_id
		WHERE t.token_hash = ? AND t.revoked_at IS NULL`, hashToken(token)).Scan(
		&sess.TokenID, &sess.TokenName, &tokenRole, &treeID, &expires,
		&sess.User.ID, &sess.User.Username, &sess.User.DisplayName, &sess.User.Role, &memberRole)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrNotFound
	}
	if err != nil {
		return Session{}, err
	}
	if expires.Valid && expires.String <= now.Format(time.RFC3339Nano) {
		return Session{}, ErrNotFound
	}
	if memberRole.Valid {
		sess.TreeID, sess.TreeRole = treeID, RoleViewer
		if tokenRole == TokenRoleEdit && (Actor{Role: memberRole.String}).CanEdit() {
			sess.TreeRole = RoleEditor
		}
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE api_tokens SET last_used_at = ? WHERE id = ? AND (last_used_at IS NULL OR last_used_at < ?)`,
		now.Format(time.RFC3339Nano), sess.TokenID, now.Add(-time.Minute).Format(time.RFC3339Nano))
	return sess, err
}
