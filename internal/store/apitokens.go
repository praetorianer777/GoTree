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
	var v validator
	expires := s.checkTokenInput(&v, &in)
	v.check(in.Role != TokenRoleEdit || a.CanEdit(), "role", "you can only view this tree, so the token can only read")
	if err := v.err(); err != nil {
		return APIToken{}, err
	}
	var t APIToken
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var err error
		t, err = s.insertAPIToken(ctx, tx, a, a, in.Name, in.Role, expires)
		return err
	})
	return t, err
}

// checkTokenInput validates what every token needs and returns its expiry.
func (s *Store) checkTokenInput(v *validator, in *APITokenInput) sql.NullString {
	in.Name = strings.TrimSpace(in.Name)
	v.check(in.Name != "" && utf8.RuneCountInString(in.Name) <= 120, "name", "give the token a name of at most 120 characters")
	v.check(oneOf(in.Role, TokenRoleRead, TokenRoleEdit), "role", "must be read or edit")
	return s.expiresOn(v, in.ExpiresOn)
}

// insertAPIToken stores a token for owner's user in owner's tree; by is
// who made it, for the change log.
func (s *Store) insertAPIToken(ctx context.Context, tx *sql.Tx, by, owner Actor, name, role string, expires sql.NullString) (APIToken, error) {
	raw, err := newToken()
	if err != nil {
		return APIToken{}, err
	}
	token := APITokenPrefix + raw
	res, err := tx.ExecContext(ctx, `
		INSERT INTO api_tokens (user_id, tree_id, name, token_hash, role, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		owner.UserID, owner.TreeID, name, hashToken(token), role, s.now(), expires)
	if err != nil {
		return APIToken{}, err
	}
	id, _ := res.LastInsertId()
	list, err := s.apiTokens(ctx, tx, owner, `id = ?`, id)
	if err != nil {
		return APIToken{}, err
	}
	t := list[0]
	if err := s.logChange(ctx, tx, memberActor(by, owner.TreeID), "api_token", id, "create", nil, t); err != nil {
		return APIToken{}, err
	}
	t.Token = token
	return t, nil
}

// ServiceTokenInput creates an API token for a service account in one of
// the trees it belongs to.
type ServiceTokenInput struct {
	APITokenInput
	TreeID int64 `json:"treeId"`
}

// ServiceToken is a service account's API token with its tree.
type ServiceToken struct {
	APIToken
	TreeID   int64  `json:"treeId"`
	TreeName string `json:"treeName"`
}

// CreateServiceToken makes an API token for a service account, as an
// instance administrator. Like any token it acts with at most the account's
// role in the tree.
func (s *Store) CreateServiceToken(ctx context.Context, a Actor, userID int64, in ServiceTokenInput) (ServiceToken, error) {
	var t ServiceToken
	err := s.tx(ctx, func(tx *sql.Tx) error {
		target, err := s.user(ctx, tx, userID)
		if err != nil {
			return err
		}
		if target.Kind != UserKindService {
			return ErrNotService
		}
		var role string
		for _, tr := range target.Trees {
			if tr.ID == in.TreeID {
				role, t.TreeName = tr.Role, tr.Name
			}
		}
		var v validator
		v.check(role != "", "treeId", "the account is not a member of this tree")
		expires := s.checkTokenInput(&v, &in.APITokenInput)
		v.check(role == "" || in.Role != TokenRoleEdit || (Actor{Role: role}).CanEdit(), "role", "the account can only view this tree, so the token can only read")
		if err := v.err(); err != nil {
			return err
		}
		owner := Actor{UserID: userID, TreeID: in.TreeID, Role: role}
		t.APIToken, err = s.insertAPIToken(ctx, tx, a, owner, in.Name, in.Role, expires)
		t.TreeID = in.TreeID
		return err
	})
	return t, err
}

// ListServiceTokens lists a service account's tokens in all its trees,
// newest first, revoked ones too.
func (s *Store) ListServiceTokens(ctx context.Context, userID int64) ([]ServiceToken, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT k.id, k.name, k.role, k.created_at, k.expires_at, k.last_used_at, k.revoked_at, t.id, t.name
		FROM api_tokens k JOIN trees t ON t.id = k.tree_id
		WHERE k.user_id = ? ORDER BY k.created_at DESC, k.id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []ServiceToken{}
	for rows.Next() {
		var t ServiceToken
		var expires, used, revoked sql.NullString
		if err := rows.Scan(&t.ID, &t.Name, &t.Role, &t.CreatedAt, &expires, &used, &revoked, &t.TreeID, &t.TreeName); err != nil {
			return nil, err
		}
		t.ExpiresAt, t.LastUsedAt, t.RevokedAt = strPtr(expires), strPtr(used), strPtr(revoked)
		list = append(list, t)
	}
	return list, rows.Err()
}

// RevokeServiceToken stops one of a service account's tokens, as an
// instance administrator.
func (s *Store) RevokeServiceToken(ctx context.Context, a Actor, userID, tokenID int64) error {
	var treeID int64
	err := s.DB.QueryRowContext(ctx, `SELECT tree_id FROM api_tokens WHERE id = ? AND user_id = ?`, tokenID, userID).Scan(&treeID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return s.revokeAPIToken(ctx, memberActor(a, treeID), Actor{UserID: userID, TreeID: treeID}, tokenID)
}

// ListAPITokens lists the actor's own tokens in the actor's tree, newest
// first, revoked ones too.
func (s *Store) ListAPITokens(ctx context.Context, a Actor) ([]APIToken, error) {
	return s.apiTokens(ctx, s.DB, a, `1 = 1`)
}

// RevokeAPIToken stops one of the actor's tokens from working. The row
// stays, so the list still shows when it was last used.
func (s *Store) RevokeAPIToken(ctx context.Context, a Actor, id int64) error {
	return s.revokeAPIToken(ctx, a, a, id)
}

func (s *Store) revokeAPIToken(ctx context.Context, by, owner Actor, id int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		before, err := s.apiTokens(ctx, tx, owner, `id = ?`, id)
		if err != nil {
			return err
		}
		if len(before) == 0 {
			return ErrNotFound
		}
		if _, err := tx.ExecContext(ctx, `UPDATE api_tokens SET revoked_at = coalesce(revoked_at, ?) WHERE id = ?`, s.now(), id); err != nil {
			return err
		}
		after, err := s.apiTokens(ctx, tx, owner, `id = ?`, id)
		if err != nil {
			return err
		}
		return s.logChange(ctx, tx, by, "api_token", id, "update", before[0], after[0])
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
// is recorded at most once a minute, to keep requests free of writes. A
// disabled account's tokens fail like unknown ones.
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
		SELECT t.id, t.name, t.role, t.tree_id, t.expires_at, u.id, u.username, u.display_name, u.role, u.kind, m.role
		FROM api_tokens t
		JOIN users u ON u.id = t.user_id
		LEFT JOIN tree_members m ON m.tree_id = t.tree_id AND m.user_id = t.user_id
		WHERE t.token_hash = ? AND t.revoked_at IS NULL AND u.disabled_at IS NULL`, hashToken(token)).Scan(
		&sess.TokenID, &sess.TokenName, &tokenRole, &treeID, &expires,
		&sess.User.ID, &sess.User.Username, &sess.User.DisplayName, &sess.User.Role, &sess.User.Kind, &memberRole)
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
