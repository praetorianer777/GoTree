package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

// UserSummary is an account as listed for administrators.
type UserSummary struct {
	User
	CreatedAt          string  `json:"createdAt"`
	LastLoginAt        *string `json:"lastLoginAt"`
	DisabledAt         *string `json:"disabledAt"`
	MustChangePassword bool    `json:"mustChangePassword"`
	// PendingLink is an invitation or reset link that was not used yet.
	PendingLink *PendingLink `json:"pendingLink"`
	Trees       []UserTree   `json:"trees"`
}

// UserTree is a tree a user belongs to, with their role in it.
type UserTree struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

// PendingLink describes an unused account link without its token.
type PendingLink struct {
	Purpose   string `json:"purpose"`
	ExpiresAt string `json:"expiresAt"`
	Expired   bool   `json:"expired"`
}

// Account link purposes.
const (
	LinkInvite = "invite"
	LinkReset  = "reset"
)

// How long account links and temporary passwords work. A reset link is
// shorter-lived because the account it opens may already hold a family's
// data; a temporary password lasts as long.
const (
	InviteTTL            = 7 * 24 * time.Hour
	ResetTTL             = 72 * time.Hour
	TemporaryPasswordTTL = ResetTTL
)

// AccountLink is a single-use link to choose a password. Token is only
// known when the link is made.
type AccountLink struct {
	Token     string `json:"token"`
	Purpose   string `json:"purpose"`
	ExpiresAt string `json:"expiresAt"`
}

// RuleError is returned when an operation would break a rule about
// accounts or tree members; its text says which.
type RuleError struct{ msg string }

func (e *RuleError) Error() string { return e.msg }

// Rules for accounts and tree members.
var (
	ErrLastAdmin      = &RuleError{"the last active administrator cannot be demoted, disabled or deleted"}
	ErrSelf           = &RuleError{"you cannot disable or delete your own account"}
	ErrLastOwner      = &RuleError{"a tree needs an owner; make someone else owner first"}
	ErrServiceAccount = &RuleError{"service accounts have no password and cannot sign in"}
	ErrNotService     = &RuleError{"only service accounts get API tokens from an administrator"}
)

// userAudit is what the change log keeps of an account; never the hash.
type userAudit struct {
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Kind        string `json:"kind"`
	Role        string `json:"role"`
	Disabled    bool   `json:"disabled"`
	// Password says how the password changed: "temporary", "link",
	// "chosen" or "changed".
	Password string `json:"password,omitempty"`
}

func (u UserSummary) audit() userAudit {
	return userAudit{Username: u.Username, DisplayName: u.DisplayName, Kind: u.Kind, Role: u.Role, Disabled: u.DisabledAt != nil}
}

// instance is the actor for changes that belong to no tree, such as
// accounts; they are logged without one.
func (a Actor) instance() Actor {
	return Actor{UserID: a.UserID, TokenName: a.TokenName}
}

// ListUsers returns every account, ordered by username, with the trees
// each belongs to.
func (s *Store) ListUsers(ctx context.Context) ([]UserSummary, error) {
	return s.users(ctx, s.DB, `1 = 1`)
}

// GetUser returns one account.
func (s *Store) GetUser(ctx context.Context, id int64) (UserSummary, error) {
	return s.user(ctx, s.DB, id)
}

func (s *Store) user(ctx context.Context, q queryer, id int64) (UserSummary, error) {
	list, err := s.users(ctx, q, `u.id = ?`, id)
	if err != nil {
		return UserSummary{}, err
	}
	if len(list) == 0 {
		return UserSummary{}, ErrNotFound
	}
	return list[0], nil
}

func (s *Store) users(ctx context.Context, q queryer, where string, args ...any) ([]UserSummary, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT u.id, u.username, u.display_name, u.role, u.kind, u.created_at, u.last_login_at,
			u.disabled_at, u.must_change_password, l.purpose, l.expires_at
		FROM users u LEFT JOIN account_links l ON l.user_id = u.id
		WHERE `+where+` ORDER BY u.username COLLATE NOCASE`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := s.now()
	list := []UserSummary{}
	index := map[int64]int{}
	for rows.Next() {
		var u UserSummary
		var last, disabled, purpose, expires sql.NullString
		if err := rows.Scan(&u.ID, &u.Username, &u.DisplayName, &u.Role, &u.Kind, &u.CreatedAt, &last,
			&disabled, &u.MustChangePassword, &purpose, &expires); err != nil {
			return nil, err
		}
		u.LastLoginAt, u.DisabledAt = strPtr(last), strPtr(disabled)
		if purpose.Valid {
			u.PendingLink = &PendingLink{Purpose: purpose.String, ExpiresAt: expires.String, Expired: expires.String <= now}
		}
		u.Trees = []UserTree{}
		index[u.ID] = len(list)
		list = append(list, u)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	rows, err = q.QueryContext(ctx, `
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
		SELECT id, username, display_name, role, kind FROM users WHERE username = ?`,
		strings.TrimSpace(username)).Scan(&u.ID, &u.Username, &u.DisplayName, &u.Role, &u.Kind)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

// NewUserInput creates an account. A person gets either a temporary
// Password, which they replace after signing in, or an Invite link to
// choose one; a service account gets neither. TreeRole, if set, makes the
// account a member of the actor's tree.
type NewUserInput struct {
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Kind        string `json:"kind"`
	Role        string `json:"role"`
	Password    string `json:"password"`
	Invite      bool   `json:"invite"`
	TreeRole    string `json:"treeRole"`
}

// CreatedUser is a new account and, for an invitation, its link.
type CreatedUser struct {
	User UserSummary  `json:"user"`
	Link *AccountLink `json:"link,omitempty"`
}

// CreateUser adds an account. Only instance administrators may call it.
func (s *Store) CreateUser(ctx context.Context, a Actor, in NewUserInput) (CreatedUser, error) {
	in.Username = strings.TrimSpace(in.Username)
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	if in.Kind == "" {
		in.Kind = UserKindPerson
	}
	if in.Role == "" {
		in.Role = UserRoleUser
	}
	var v validator
	v.check(validUsername(in.Username), "username", "use 2–64 letters, digits, dots, dashes or underscores")
	v.check(utf8.RuneCountInString(in.DisplayName) <= 200, "displayName", "is too long")
	v.check(oneOf(in.Kind, UserKindPerson, UserKindService), "kind", "must be person or service")
	v.check(oneOf(in.Role, UserRoleAdmin, UserRoleUser), "role", "must be admin or user")
	v.check(in.Kind != UserKindService || in.Role == UserRoleUser, "role", "a service account cannot be an administrator")
	switch {
	case in.Kind == UserKindService:
		v.check(in.Password == "" && !in.Invite, "password", "a service account has no password")
	case in.Invite:
		v.check(in.Password == "", "password", "give a password or send an invitation, not both")
	default:
		checkPassword(&v, "password", in.Password)
	}
	checkTreeRole(&v, in.TreeRole, in.Kind, true)
	v.check(in.TreeRole == "" || a.TreeID != 0, "treeRole", "you are not in a tree")
	if v.err() == nil {
		if _, err := s.UserByUsername(ctx, in.Username); err == nil {
			v.add("username", "is already taken")
		} else if !errors.Is(err, ErrNotFound) {
			return CreatedUser{}, err
		}
	}
	if err := v.err(); err != nil {
		return CreatedUser{}, err
	}

	hash := ""
	if in.Password != "" {
		b, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
		if err != nil {
			return CreatedUser{}, err
		}
		hash = string(b)
	}
	var out CreatedUser
	err := s.tx(ctx, func(tx *sql.Tx) error {
		now := s.now()
		var expires sql.NullString
		if in.Password != "" {
			expires = s.temporaryExpiry()
		}
		res, err := tx.ExecContext(ctx, `
			INSERT INTO users (username, display_name, password_hash, role, kind, must_change_password, password_expires_at, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			in.Username, in.DisplayName, hash, in.Role, in.Kind, in.Password != "", expires, now, now)
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		if in.Invite {
			if out.Link, err = s.newLink(ctx, tx, a, id, LinkInvite); err != nil {
				return err
			}
		}
		if in.TreeRole != "" {
			if _, err := tx.ExecContext(ctx, `INSERT INTO tree_members (tree_id, user_id, role) VALUES (?, ?, ?)`, a.TreeID, id, in.TreeRole); err != nil {
				return err
			}
		}
		if out.User, err = s.user(ctx, tx, id); err != nil {
			return err
		}
		after := out.User.audit()
		switch {
		case in.Invite:
			after.Password = "link"
		case in.Password != "":
			after.Password = "temporary"
		}
		if err := s.logChange(ctx, tx, a.instance(), "user", id, "create", nil, after); err != nil {
			return err
		}
		if in.TreeRole != "" {
			return s.logChange(ctx, tx, Actor{UserID: a.UserID, TreeID: a.TreeID}, "tree_member", id, "create", nil, memberAudit{Username: in.Username, Role: in.TreeRole})
		}
		return nil
	})
	return out, err
}

// UserPatch changes an account; nil fields stay as they are.
type UserPatch struct {
	DisplayName *string `json:"displayName"`
	Role        *string `json:"role"`
	Disabled    *bool   `json:"disabled"`
}

// UpdateUser changes an account's display name, instance role or whether
// it is disabled. Disabling ends the account's sessions; its API tokens
// stop working until it is enabled again.
func (s *Store) UpdateUser(ctx context.Context, a Actor, id int64, p UserPatch) (UserSummary, error) {
	var out UserSummary
	err := s.tx(ctx, func(tx *sql.Tx) error {
		before, err := s.user(ctx, tx, id)
		if err != nil {
			return err
		}
		var v validator
		name, role, disabled := before.DisplayName, before.Role, before.DisabledAt != nil
		if p.DisplayName != nil {
			name = strings.TrimSpace(*p.DisplayName)
			v.check(utf8.RuneCountInString(name) <= 200, "displayName", "is too long")
		}
		if p.Role != nil {
			role = *p.Role
			v.check(oneOf(role, UserRoleAdmin, UserRoleUser), "role", "must be admin or user")
			v.check(before.Kind != UserKindService || role == UserRoleUser, "role", "a service account cannot be an administrator")
		}
		if p.Disabled != nil {
			disabled = *p.Disabled
		}
		if err := v.err(); err != nil {
			return err
		}
		if disabled && before.DisabledAt == nil && id == a.UserID {
			return ErrSelf
		}
		if (role != UserRoleAdmin || disabled) && before.Role == UserRoleAdmin && before.DisabledAt == nil {
			if err := keepAnAdmin(ctx, tx, id); err != nil {
				return err
			}
		}
		if disabled && before.DisabledAt == nil {
			if err := keepOwnersOf(ctx, tx, id); err != nil {
				return err
			}
		}

		disabledAt := sql.NullString{String: s.now(), Valid: disabled}
		if disabled && before.DisabledAt != nil {
			disabledAt.String = *before.DisabledAt
		}
		if _, err := tx.ExecContext(ctx, `UPDATE users SET display_name = ?, role = ?, disabled_at = ?, updated_at = ? WHERE id = ?`,
			name, role, disabledAt, s.now(), id); err != nil {
			return err
		}
		if disabled {
			if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, id); err != nil {
				return err
			}
		}
		if out, err = s.user(ctx, tx, id); err != nil {
			return err
		}
		if out.audit() == before.audit() {
			return nil
		}
		return s.logChange(ctx, tx, a.instance(), "user", id, "update", before.audit(), out.audit())
	})
	return out, err
}

// ResetInput resets someone's password: to a temporary Password they
// replace after signing in, or, with Link, to nothing until they use a
// reset link.
type ResetInput struct {
	Password string `json:"password"`
	Link     bool   `json:"link"`
}

// ResetResult is what a password reset made: the reset link, if one was
// asked for, and how many API tokens it revoked.
type ResetResult struct {
	Link          *AccountLink `json:"link,omitempty"`
	RevokedTokens int          `json:"revokedTokens"`
	// ShareLinks and CalendarFeeds count the person's links and feeds that
	// still work. A reset leaves them alone because relatives use them; an
	// owner reviews them under Sharing.
	ShareLinks    int `json:"shareLinks"`
	CalendarFeeds int `json:"calendarFeeds"`
}

// ResetUserPassword replaces a person's password as an administrator,
// signs them out everywhere and revokes their API tokens: a reset means
// the account may be in someone else's hands. With a link, the old
// password stops working right away; a temporary password expires after
// TemporaryPasswordTTL.
func (s *Store) ResetUserPassword(ctx context.Context, a Actor, id int64, in ResetInput) (ResetResult, error) {
	var v validator
	if in.Link {
		v.check(in.Password == "", "password", "give a password or create a link, not both")
	} else {
		checkPassword(&v, "password", in.Password)
	}
	if err := v.err(); err != nil {
		return ResetResult{}, err
	}
	hash := ""
	if !in.Link {
		b, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
		if err != nil {
			return ResetResult{}, err
		}
		hash = string(b)
	}
	var out ResetResult
	err := s.tx(ctx, func(tx *sql.Tx) error {
		before, err := s.user(ctx, tx, id)
		if err != nil {
			return err
		}
		if before.Kind != UserKindPerson {
			return ErrServiceAccount
		}
		if err := s.setPassword(ctx, tx, id, hash, !in.Link); err != nil {
			return err
		}
		if out.RevokedTokens, err = s.revokeUserTokens(ctx, tx, a, id); err != nil {
			return err
		}
		now := s.now()
		if err := tx.QueryRowContext(ctx, `
			SELECT (SELECT count(*) FROM share_links WHERE created_by = ? AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > ?)),
				(SELECT count(*) FROM calendar_feeds WHERE created_by = ? AND revoked_at IS NULL)`,
			id, now, id).Scan(&out.ShareLinks, &out.CalendarFeeds); err != nil {
			return err
		}
		after := before.audit()
		after.Password = "temporary"
		if in.Link {
			after.Password = "link"
			if out.Link, err = s.newLink(ctx, tx, a, id, LinkReset); err != nil {
				return err
			}
		}
		return s.logChange(ctx, tx, a.instance(), "user", id, "update", before.audit(), after)
	})
	return out, err
}

// DeleteUser removes an account with its sessions, tokens and tree
// memberships. What the user recorded stays, without their name on it.
func (s *Store) DeleteUser(ctx context.Context, a Actor, id int64) error {
	if id == a.UserID {
		return ErrSelf
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		before, err := s.user(ctx, tx, id)
		if err != nil {
			return err
		}
		if before.Role == UserRoleAdmin && before.DisabledAt == nil {
			if err := keepAnAdmin(ctx, tx, id); err != nil {
				return err
			}
		}
		if err := keepOwnersOf(ctx, tx, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id); err != nil {
			return err
		}
		return s.logChange(ctx, tx, a.instance(), "user", id, "delete", before.audit(), nil)
	})
}

// SetPassword sets a password chosen by whoever runs the server, as
// `gotree reset-password` does: setup's rules apply, any pending link is
// dropped, all of the user's sessions end and their API tokens are revoked.
// It returns how many tokens it revoked.
func (s *Store) SetPassword(ctx context.Context, userID int64, password string) (int, error) {
	if err := ValidatePassword(password); err != nil {
		return 0, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return 0, err
	}
	var revoked int
	err = s.tx(ctx, func(tx *sql.Tx) error {
		before, err := s.user(ctx, tx, userID)
		if err != nil {
			return err
		}
		if before.Kind != UserKindPerson {
			return ErrServiceAccount
		}
		if err := s.setPassword(ctx, tx, userID, string(hash), false); err != nil {
			return err
		}
		if revoked, err = s.revokeUserTokens(ctx, tx, Actor{}, userID); err != nil {
			return err
		}
		after := before.audit()
		after.Password = "chosen"
		return s.logChange(ctx, tx, Actor{}, "user", userID, "update", before.audit(), after)
	})
	return revoked, err
}

// SetUserRole changes a user's instance role: UserRoleAdmin or UserRoleUser.
// It is meant for the command line, which acts outside the rules about the
// last administrator, as the recovery path when they no longer hold.
func (s *Store) SetUserRole(ctx context.Context, userID int64, role string) error {
	if !oneOf(role, UserRoleAdmin, UserRoleUser) {
		return &ValidationError{Fields: map[string]string{"role": "must be admin or user"}}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		before, err := s.user(ctx, tx, userID)
		if err != nil {
			return err
		}
		if before.Kind != UserKindPerson && role == UserRoleAdmin {
			return ErrServiceAccount
		}
		if _, err := tx.ExecContext(ctx, `UPDATE users SET role = ?, updated_at = ? WHERE id = ?`, role, s.now(), userID); err != nil {
			return err
		}
		after := before.audit()
		after.Role = role
		return s.logChange(ctx, tx, Actor{}, "user", userID, "update", before.audit(), after)
	})
}

// setPassword stores a new hash (empty: no usable password), replaces any
// pending link and ends every session of the user. A temporary password
// (mustChange) expires after TemporaryPasswordTTL.
func (s *Store) setPassword(ctx context.Context, q queryer, userID int64, hash string, mustChange bool) error {
	var expires sql.NullString
	if mustChange {
		expires = s.temporaryExpiry()
	}
	if _, err := q.ExecContext(ctx, `UPDATE users SET password_hash = ?, must_change_password = ?, password_expires_at = ?, updated_at = ? WHERE id = ?`,
		hash, mustChange, expires, s.now(), userID); err != nil {
		return err
	}
	if _, err := q.ExecContext(ctx, `DELETE FROM account_links WHERE user_id = ?`, userID); err != nil {
		return err
	}
	_, err := q.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID)
	return err
}

func (s *Store) temporaryExpiry() sql.NullString {
	return sql.NullString{String: s.Now().UTC().Add(TemporaryPasswordTTL).Format(time.RFC3339Nano), Valid: true}
}

// revokeUserTokens revokes every API token of the user in all trees, each
// logged in its tree, and returns how many there were.
func (s *Store) revokeUserTokens(ctx context.Context, q queryer, by Actor, userID int64) (int, error) {
	return s.revokeTokensWhere(ctx, q, by, userID, `1 = 1`)
}

// revokeTreeTokens revokes the user's API tokens for one tree, logged
// there, and returns how many there were.
func (s *Store) revokeTreeTokens(ctx context.Context, q queryer, by Actor, userID, treeID int64) (int, error) {
	return s.revokeTokensWhere(ctx, q, by, userID, `tree_id = ?`, treeID)
}

func (s *Store) revokeTokensWhere(ctx context.Context, q queryer, by Actor, userID int64, where string, args ...any) (int, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, tree_id FROM api_tokens WHERE user_id = ? AND revoked_at IS NULL AND `+where+` ORDER BY id`,
		append([]any{userID}, args...)...)
	if err != nil {
		return 0, err
	}
	type tok struct{ id, tree int64 }
	var list []tok
	for rows.Next() {
		var t tok
		if err := rows.Scan(&t.id, &t.tree); err != nil {
			rows.Close()
			return 0, err
		}
		list = append(list, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, t := range list {
		owner := Actor{UserID: userID, TreeID: t.tree}
		before, err := s.apiTokens(ctx, q, owner, `id = ?`, t.id)
		if err != nil {
			return 0, err
		}
		if _, err := q.ExecContext(ctx, `UPDATE api_tokens SET revoked_at = ? WHERE id = ?`, s.now(), t.id); err != nil {
			return 0, err
		}
		after, err := s.apiTokens(ctx, q, owner, `id = ?`, t.id)
		if err != nil {
			return 0, err
		}
		if err := s.logChange(ctx, q, memberActor(by, t.tree), "api_token", t.id, "update", before[0], after[0]); err != nil {
			return 0, err
		}
	}
	return len(list), nil
}

// RevokeOwnTokens revokes all of the actor's API tokens in every tree, as
// after changing a password, and returns how many there were.
func (s *Store) RevokeOwnTokens(ctx context.Context, a Actor) (int, error) {
	var n int
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var err error
		n, err = s.revokeUserTokens(ctx, tx, a.instance(), a.UserID)
		return err
	})
	return n, err
}

// CheckPassword reports whether password is the user's current one, for
// confirming a sensitive step in an existing session.
func (s *Store) CheckPassword(ctx context.Context, userID int64, password string) (bool, error) {
	var hash string
	if err := s.DB.QueryRowContext(ctx, `SELECT password_hash FROM users WHERE id = ?`, userID).Scan(&hash); err != nil {
		return false, err
	}
	return hash != "" && bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil, nil
}

func (s *Store) newLink(ctx context.Context, q queryer, a Actor, userID int64, purpose string) (*AccountLink, error) {
	token, err := newToken()
	if err != nil {
		return nil, err
	}
	ttl := InviteTTL
	if purpose == LinkReset {
		ttl = ResetTTL
	}
	expires := s.Now().UTC().Add(ttl).Format(time.RFC3339Nano)
	_, err = q.ExecContext(ctx, `
		INSERT INTO account_links (user_id, token_hash, purpose, created_by, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (user_id) DO UPDATE SET token_hash = excluded.token_hash, purpose = excluded.purpose,
			created_by = excluded.created_by, created_at = excluded.created_at, expires_at = excluded.expires_at`,
		userID, hashToken(token), purpose, nullID(a.UserID), s.now(), expires)
	if err != nil {
		return nil, err
	}
	return &AccountLink{Token: token, Purpose: purpose, ExpiresAt: expires}, nil
}

// LinkInfo is what an account link shows before it is used.
type LinkInfo struct {
	Purpose     string `json:"purpose"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
}

// AccountLinkInfo resolves an account link. Unknown, used and expired
// links, and links of disabled accounts, give ErrNotFound alike.
func (s *Store) AccountLinkInfo(ctx context.Context, token string) (LinkInfo, error) {
	info, _, err := s.link(ctx, s.DB, token)
	return info, err
}

func (s *Store) link(ctx context.Context, q queryer, token string) (LinkInfo, int64, error) {
	var info LinkInfo
	var id int64
	err := q.QueryRowContext(ctx, `
		SELECT u.id, u.username, u.display_name, l.purpose
		FROM account_links l JOIN users u ON u.id = l.user_id
		WHERE l.token_hash = ? AND l.expires_at > ? AND u.disabled_at IS NULL AND u.kind = 'person'`,
		hashToken(token), s.now()).Scan(&id, &info.Username, &info.DisplayName, &info.Purpose)
	if errors.Is(err, sql.ErrNoRows) {
		return LinkInfo{}, 0, ErrNotFound
	}
	return info, id, err
}

// UseAccountLink sets the password chosen through an account link, which
// then stops working, and returns the user to sign in.
func (s *Store) UseAccountLink(ctx context.Context, token, password string) (User, error) {
	if err := ValidatePassword(password); err != nil {
		return User{}, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return User{}, err
	}
	var u User
	err = s.tx(ctx, func(tx *sql.Tx) error {
		_, id, err := s.link(ctx, tx, token)
		if err != nil {
			return err
		}
		before, err := s.user(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := s.setPassword(ctx, tx, id, string(hash), false); err != nil {
			return err
		}
		u = before.User
		after := before.audit()
		after.Password = "chosen"
		return s.logChange(ctx, tx, Actor{UserID: id}, "user", id, "update", before.audit(), after)
	})
	return u, err
}

// Account is the signed-in user's own account.
type Account struct {
	User
	MustChangePassword bool `json:"mustChangePassword"`
	// OtherSessions counts the user's sessions besides the current one.
	OtherSessions int `json:"otherSessions"`
	// ActiveTokens counts the user's API tokens in all trees that still
	// work: not revoked and not expired.
	ActiveTokens int `json:"activeTokens"`
}

// GetAccount returns the user's account; sessionToken is the current
// session's, which is not counted among the others.
func (s *Store) GetAccount(ctx context.Context, userID int64, sessionToken string) (Account, error) {
	u, err := s.user(ctx, s.DB, userID)
	if err != nil {
		return Account{}, err
	}
	acc := Account{User: u.User, MustChangePassword: u.MustChangePassword}
	now := s.now()
	err = s.DB.QueryRowContext(ctx, `
		SELECT (SELECT count(*) FROM sessions WHERE user_id = ? AND token_hash <> ? AND expires_at > ?),
			(SELECT count(*) FROM api_tokens WHERE user_id = ? AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > ?))`,
		userID, hashToken(sessionToken), now, userID, now).Scan(&acc.OtherSessions, &acc.ActiveTokens)
	return acc, err
}

// UpdateAccount changes the user's own display name.
func (s *Store) UpdateAccount(ctx context.Context, a Actor, displayName string) error {
	_, err := s.UpdateUser(ctx, a, a.UserID, UserPatch{DisplayName: &displayName})
	return err
}

// PasswordChange is a user changing their own password.
type PasswordChange struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

// ChangePassword replaces the user's own password after checking the
// current one, and ends their other sessions, keeping sessionToken's. API
// tokens keep working; RevokeOwnTokens is a separate step.
func (s *Store) ChangePassword(ctx context.Context, a Actor, sessionToken string, in PasswordChange) error {
	var hash string
	var username string
	if err := s.DB.QueryRowContext(ctx, `SELECT username, password_hash FROM users WHERE id = ?`, a.UserID).Scan(&username, &hash); err != nil {
		return err
	}
	var v validator
	v.check(hash != "" && bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.CurrentPassword)) == nil, "currentPassword", "is not your current password")
	checkPassword(&v, "newPassword", in.NewPassword)
	v.check(in.NewPassword != in.CurrentPassword, "newPassword", "must differ from the current password")
	if err := v.err(); err != nil {
		return err
	}
	b, err := bcrypt.GenerateFromPassword([]byte(in.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		before, err := s.user(ctx, tx, a.UserID)
		if err != nil {
			return err
		}
		// The hash was verified before the transaction; an admin reset that
		// committed in between must win over this change.
		res, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ?, must_change_password = 0, password_expires_at = NULL, updated_at = ? WHERE id = ? AND password_hash = ?`,
			string(b), s.now(), a.UserID, hash)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			var v validator
			v.check(false, "currentPassword", "is not your current password")
			return v.err()
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?`, a.UserID, hashToken(sessionToken)); err != nil {
			return err
		}
		after := before.audit()
		after.Password = "changed"
		return s.logChange(ctx, tx, a.instance(), "user", a.UserID, "update", before.audit(), after)
	})
}

// SignOutOtherSessions ends every session of the user but sessionToken's
// and returns how many ended.
func (s *Store) SignOutOtherSessions(ctx context.Context, userID int64, sessionToken string) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?`, userID, hashToken(sessionToken))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// keepOwnersOf returns ErrLastOwner if userID owns a tree that has no other
// owner who can sign in.
func keepOwnersOf(ctx context.Context, q queryer, userID int64) error {
	var trees []int64
	rows, err := q.QueryContext(ctx, `SELECT tree_id FROM tree_members WHERE user_id = ? AND role = 'owner'`, userID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		trees = append(trees, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, tree := range trees {
		if err := keepAnOwner(ctx, q, tree, userID); err != nil {
			return err
		}
	}
	return nil
}

// keepAnAdmin returns ErrLastAdmin unless an active administrator other
// than userID remains.
func keepAnAdmin(ctx context.Context, q queryer, userID int64) error {
	var others int
	if err := q.QueryRowContext(ctx, `
		SELECT count(*) FROM users WHERE role = 'admin' AND disabled_at IS NULL AND kind = 'person' AND id <> ?`,
		userID).Scan(&others); err != nil {
		return err
	}
	if others == 0 {
		return ErrLastAdmin
	}
	return nil
}
