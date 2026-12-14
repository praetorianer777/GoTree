package store

import (
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"
)

func mustToken(t *testing.T, s *Store, a Actor, in APITokenInput) APIToken {
	t.Helper()
	tok, err := s.CreateAPIToken(ctx, a, in)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func TestAPITokenLifecycle(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)

	_, err := s.CreateAPIToken(ctx, a, APITokenInput{Name: " ", Scopes: ReadAllScopes, Private: true})
	validationField(t, err, "name")
	_, err = s.CreateAPIToken(ctx, a, APITokenInput{Name: "x", Scopes: []Scope{"persons:admin"}})
	validationField(t, err, "scopes")
	_, err = s.CreateAPIToken(ctx, a, APITokenInput{Name: "x"})
	validationField(t, err, "scopes")
	_, err = s.CreateAPIToken(ctx, a, APITokenInput{Name: "x", Scopes: []Scope{ScopePersonsRead}, OwnContentOnly: true})
	validationField(t, err, "ownContentOnly")
	_, err = s.CreateAPIToken(ctx, a, APITokenInput{Name: "x", Scopes: ReadAllScopes, Private: true, ExpiresOn: "2026-10-01"})
	validationField(t, err, "expiresOn")

	tok := mustToken(t, s, a, APITokenInput{Name: "Diary app", Scopes: EditAllScopes, Private: true, ExpiresOn: "2026-10-31"})
	if !strings.HasPrefix(tok.Token, APITokenPrefix) || len(tok.Token) < 40 {
		t.Fatalf("token %q", tok.Token)
	}
	if tok.ExpiresAt == nil || *tok.ExpiresAt != "2026-11-01T00:00:00Z" {
		t.Errorf("expires %v, want the end of the day", tok.ExpiresAt)
	}
	var stored []byte
	if err := s.DB.QueryRow(`SELECT token_hash FROM api_tokens WHERE id = ?`, tok.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(stored), tok.Token) || len(stored) != 32 {
		t.Error("only a SHA-256 hash of the token may be stored")
	}

	sess, err := s.SessionByAPIToken(ctx, tok.Token)
	if err != nil {
		t.Fatal(err)
	}
	if sess.TreeID != a.TreeID || sess.TreeRole != RoleEditor || sess.TokenName != "Diary app" || sess.User.ID != a.UserID {
		t.Errorf("session %+v", sess)
	}
	list, err := s.ListAPITokens(ctx, a)
	if err != nil || len(list) != 1 || list[0].LastUsedAt == nil || list[0].Token != "" {
		t.Fatalf("list %+v, %v", list, err)
	}

	if _, err := s.SessionByAPIToken(ctx, tok.Token+"x"); !errors.Is(err, ErrNotFound) {
		t.Errorf("wrong token: %v", err)
	}
	if _, err := s.SessionByAPIToken(ctx, ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("empty token: %v", err)
	}

	if err := s.RevokeAPIToken(ctx, a, tok.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SessionByAPIToken(ctx, tok.Token); !errors.Is(err, ErrNotFound) {
		t.Errorf("revoked token: %v", err)
	}
	list, _ = s.ListAPITokens(ctx, a)
	if len(list) != 1 || list[0].RevokedAt == nil {
		t.Errorf("a revoked token stays listed: %+v", list)
	}
}

func TestAPITokenExpires(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	tok := mustToken(t, s, a, APITokenInput{Name: "Backup", Scopes: ReadAllScopes, Private: true, ExpiresOn: "2026-10-05"})
	if _, err := s.SessionByAPIToken(ctx, tok.Token); err != nil {
		t.Fatalf("valid through the day: %v", err)
	}
	s.Now = func() time.Time { return time.Date(2026, 10, 6, 0, 0, 0, 0, time.UTC) }
	if _, err := s.SessionByAPIToken(ctx, tok.Token); !errors.Is(err, ErrNotFound) {
		t.Errorf("expired token: %v", err)
	}
}

func TestAPITokenRoleNeverExceedsTheUsers(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	read := mustToken(t, s, a, APITokenInput{Name: "read", Scopes: ReadAllScopes, Private: true})
	edit := mustToken(t, s, a, APITokenInput{Name: "edit", Scopes: EditAllScopes, Private: true})

	sess, _ := s.SessionByAPIToken(ctx, read.Token)
	if sess.TreeRole != RoleViewer {
		t.Errorf("read token of an owner: role %q, want viewer", sess.TreeRole)
	}

	viewer := a
	viewer.Role = RoleViewer
	_, err := s.CreateAPIToken(ctx, viewer, APITokenInput{Name: "x", Scopes: EditAllScopes, Private: true})
	validationField(t, err, "scopes")
	mustToken(t, s, viewer, APITokenInput{Name: "x", Scopes: ReadAllScopes, Private: true})

	// Demoting the user demotes their edit token too.
	if _, err := s.DB.Exec(`UPDATE tree_members SET role = 'viewer'`); err != nil {
		t.Fatal(err)
	}
	sess, _ = s.SessionByAPIToken(ctx, edit.Token)
	if sess.TreeRole != RoleViewer || sess.Scopes.Writes() || !sess.Scopes.Has(ScopeStoriesRead) {
		t.Errorf("edit token of a viewer: role %q, scopes %v, want viewer with read scopes", sess.TreeRole, sess.Scopes)
	}
	if _, err := s.DB.Exec(`DELETE FROM tree_members`); err != nil {
		t.Fatal(err)
	}
	sess, err = s.SessionByAPIToken(ctx, edit.Token)
	if err != nil || sess.TreeID != 0 {
		t.Errorf("without a membership the token has no tree: %+v, %v", sess, err)
	}
}

func TestAPITokensAreTheUsersOwn(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	other := otherTree(t, s)
	tok := mustToken(t, s, a, APITokenInput{Name: "mine", Scopes: ReadAllScopes, Private: true})
	if list, _ := s.ListAPITokens(ctx, other); len(list) != 0 {
		t.Errorf("another user sees %d tokens", len(list))
	}
	if err := s.RevokeAPIToken(ctx, other, tok.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("another user revoked the token: %v", err)
	}
}

func TestChangeLogRecordsTheTokenName(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	tok := mustToken(t, s, a, APITokenInput{Name: "Voice diary", Scopes: EditAllScopes, Private: true})
	sess, err := s.SessionByAPIToken(ctx, tok.Token)
	if err != nil {
		t.Fatal(err)
	}
	viaToken := mustPerson(t, s, sess.Actor(), "Anna", "Weber")
	inBrowser := mustPerson(t, s, a, "Karl", "Weber")

	name := func(id int64) sql.NullString {
		t.Helper()
		var n sql.NullString
		if err := s.DB.QueryRow(`SELECT token_name FROM change_log WHERE entity_type = 'person' AND entity_id = ?`, id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := name(viaToken.ID); n.String != "Voice diary" {
		t.Errorf("change via token logged with %+v", n)
	}
	if n := name(inBrowser.ID); n.Valid {
		t.Errorf("change in the browser logged with token %q", n.String)
	}
}
