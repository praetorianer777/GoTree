package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// Member is an account's membership in a tree.
type Member struct {
	UserID      int64  `json:"userId"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Kind        string `json:"kind"`
	Role        string `json:"role"`
	Disabled    bool   `json:"disabled"`
}

// MemberInput adds an existing account to a tree by its username.
type MemberInput struct {
	Username string `json:"username"`
	Role     string `json:"role"`
}

type memberAudit struct {
	Username string `json:"username"`
	Role     string `json:"role"`
}

func checkTreeRole(v *validator, role, kind string, allowEmpty bool) {
	if role == "" && allowEmpty {
		return
	}
	v.check(oneOf(role, RoleOwner, RoleEditor, RoleViewer), "treeRole", "must be owner, editor or viewer")
	v.check(kind != UserKindService || role != RoleOwner, "treeRole", "a service account cannot own a tree")
}

// TreeRoleOf returns the user's role in a tree, or "" when they are not a
// member. A tree that does not exist gives ErrNotFound.
func (s *Store) TreeRoleOf(ctx context.Context, treeID, userID int64) (string, error) {
	var role sql.NullString
	err := s.DB.QueryRowContext(ctx, `
		SELECT m.role FROM trees t LEFT JOIN tree_members m ON m.tree_id = t.id AND m.user_id = ?
		WHERE t.id = ?`, userID, treeID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return role.String, err
}

// ListMembers returns the members of a tree, owners first.
func (s *Store) ListMembers(ctx context.Context, treeID int64) ([]Member, error) {
	return s.members(ctx, s.DB, treeID, `1 = 1`)
}

func (s *Store) members(ctx context.Context, q queryer, treeID int64, where string, args ...any) ([]Member, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT u.id, u.username, u.display_name, u.kind, m.role, u.disabled_at IS NOT NULL
		FROM tree_members m JOIN users u ON u.id = m.user_id
		WHERE m.tree_id = ? AND `+where+`
		ORDER BY CASE m.role WHEN 'owner' THEN 0 WHEN 'editor' THEN 1 ELSE 2 END, u.username COLLATE NOCASE`,
		append([]any{treeID}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Member{}
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.UserID, &m.Username, &m.DisplayName, &m.Kind, &m.Role, &m.Disabled); err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

func (s *Store) member(ctx context.Context, q queryer, treeID, userID int64) (Member, error) {
	list, err := s.members(ctx, q, treeID, `m.user_id = ?`, userID)
	if err != nil {
		return Member{}, err
	}
	if len(list) == 0 {
		return Member{}, ErrNotFound
	}
	return list[0], nil
}

// AddMember makes an existing account a member of the tree. The caller
// checks that the actor may manage the tree's members.
func (s *Store) AddMember(ctx context.Context, a Actor, treeID int64, in MemberInput) (Member, error) {
	var m Member
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var v validator
		var uid int64
		var kind string
		err := tx.QueryRowContext(ctx, `SELECT id, kind FROM users WHERE username = ?`, strings.TrimSpace(in.Username)).Scan(&uid, &kind)
		if errors.Is(err, sql.ErrNoRows) {
			v.add("username", "there is no account with this username")
		} else if err != nil {
			return err
		}
		checkTreeRole(&v, in.Role, kind, false)
		if uid != 0 {
			if _, err := s.member(ctx, tx, treeID, uid); err == nil {
				v.add("username", "is already a member of this tree")
			} else if !errors.Is(err, ErrNotFound) {
				return err
			}
		}
		if err := v.err(); err != nil {
			return renameField(err, "treeRole", "role")
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO tree_members (tree_id, user_id, role) VALUES (?, ?, ?)`, treeID, uid, in.Role); err != nil {
			return err
		}
		if m, err = s.member(ctx, tx, treeID, uid); err != nil {
			return err
		}
		return s.logChange(ctx, tx, memberActor(a, treeID), "tree_member", uid, "create", nil, memberAudit{m.Username, m.Role})
	})
	return m, err
}

// SetMemberRole changes a member's role in the tree. The last owner keeps
// theirs.
func (s *Store) SetMemberRole(ctx context.Context, a Actor, treeID, userID int64, role string) (Member, error) {
	var m Member
	err := s.tx(ctx, func(tx *sql.Tx) error {
		before, err := s.member(ctx, tx, treeID, userID)
		if err != nil {
			return err
		}
		var v validator
		checkTreeRole(&v, role, before.Kind, false)
		if err := v.err(); err != nil {
			return renameField(err, "treeRole", "role")
		}
		if before.Role == RoleOwner && role != RoleOwner {
			if err := keepAnOwner(ctx, tx, treeID, userID); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE tree_members SET role = ? WHERE tree_id = ? AND user_id = ?`, role, treeID, userID); err != nil {
			return err
		}
		m = before
		m.Role = role
		if before.Role == role {
			return nil
		}
		return s.logChange(ctx, tx, memberActor(a, treeID), "tree_member", userID, "update", memberAudit{before.Username, before.Role}, memberAudit{m.Username, m.Role})
	})
	return m, err
}

// RemoveMember takes an account out of the tree and revokes its API tokens
// for the tree, so adding the account back does not revive them. The last
// owner stays.
func (s *Store) RemoveMember(ctx context.Context, a Actor, treeID, userID int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		before, err := s.member(ctx, tx, treeID, userID)
		if err != nil {
			return err
		}
		if before.Role == RoleOwner {
			if err := keepAnOwner(ctx, tx, treeID, userID); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM tree_members WHERE tree_id = ? AND user_id = ?`, treeID, userID); err != nil {
			return err
		}
		if _, err := s.revokeTreeTokens(ctx, tx, a, userID, treeID); err != nil {
			return err
		}
		return s.logChange(ctx, tx, memberActor(a, treeID), "tree_member", userID, "delete", memberAudit{before.Username, before.Role}, nil)
	})
}

// keepAnOwner returns ErrLastOwner unless the tree has an owner other than
// userID who can sign in; a disabled owner does not count.
func keepAnOwner(ctx context.Context, q queryer, treeID, userID int64) error {
	var others int
	if err := q.QueryRowContext(ctx, `
		SELECT count(*) FROM tree_members m JOIN users u ON u.id = m.user_id
		WHERE m.tree_id = ? AND m.role = 'owner' AND m.user_id <> ? AND u.disabled_at IS NULL`,
		treeID, userID).Scan(&others); err != nil {
		return err
	}
	if others == 0 {
		return ErrLastOwner
	}
	return nil
}

// memberActor logs a membership change in the tree it concerns, which for
// an administrator need not be the tree of their session.
func memberActor(a Actor, treeID int64) Actor {
	return Actor{UserID: a.UserID, TreeID: treeID, TokenName: a.TokenName}
}

func renameField(err error, from, to string) error {
	var ve *ValidationError
	if errors.As(err, &ve) {
		if msg, ok := ve.Fields[from]; ok {
			delete(ve.Fields, from)
			ve.Fields[to] = msg
		}
	}
	return err
}
