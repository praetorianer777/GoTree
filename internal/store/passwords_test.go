package store

import (
	"errors"
	"testing"
	"time"
)

func editorSession(t *testing.T, s *Store, admin Actor, username, password string) Session {
	t.Helper()
	mustCreateUser(t, s, admin, NewUserInput{Username: username, Password: password, TreeRole: RoleEditor})
	sess, err := s.SessionByToken(ctx, login(t, s, username, password))
	if err != nil {
		t.Fatal(err)
	}
	return sess
}

func scriptToken(t *testing.T, s *Store, a Actor) APIToken {
	t.Helper()
	return mustToken(t, s, a, APITokenInput{Name: "Script", Scopes: []Scope{"persons:read"}})
}

func TestResetRevokesTokens(t *testing.T) {
	s := newStore(t)
	admin := setup(t, s)
	sess := editorSession(t, s, admin, "ada", newPassword(t))
	tok := scriptToken(t, s, sess.Actor())

	out, err := s.ResetUserPassword(ctx, admin, sess.User.ID, ResetInput{Password: newPassword(t)})
	if err != nil || out.RevokedTokens != 1 {
		t.Fatalf("reset %+v, %v", out, err)
	}
	if _, err := s.SessionByAPIToken(ctx, tok.Token); !errors.Is(err, ErrNotFound) {
		t.Errorf("token survived the admin reset: %v", err)
	}
	if e := lastLog(t, s); e.Entity != "user" {
		t.Errorf("last log %+v", e)
	}

	password := newPassword(t)
	// A new password through the command line revokes too.
	if _, err := s.SetPassword(ctx, sess.User.ID, password); err != nil {
		t.Fatal(err)
	}
	sess, err = s.SessionByToken(ctx, login(t, s, "ada", password))
	if err != nil {
		t.Fatal(err)
	}
	tok = scriptToken(t, s, sess.Actor())
	if n, err := s.SetPassword(ctx, sess.User.ID, newPassword(t)); err != nil || n != 1 {
		t.Errorf("set password revoked %d, %v", n, err)
	}
	if _, err := s.SessionByAPIToken(ctx, tok.Token); !errors.Is(err, ErrNotFound) {
		t.Errorf("token survived reset-password: %v", err)
	}
}

func TestOwnPasswordChangeKeepsTokens(t *testing.T) {
	s := newStore(t)
	admin := setup(t, s)
	password := newPassword(t)
	sess := editorSession(t, s, admin, "ada", password)
	here := login(t, s, "ada", password)
	tok := scriptToken(t, s, sess.Actor())
	if err := s.ChangePassword(ctx, sess.Actor(), here, PasswordChange{CurrentPassword: password, NewPassword: newPassword(t)}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SessionByAPIToken(ctx, tok.Token); err != nil {
		t.Errorf("own change revoked the token: %v", err)
	}
	acc, err := s.GetAccount(ctx, sess.User.ID, here)
	if err != nil || acc.ActiveTokens != 1 {
		t.Fatalf("account %+v, %v", acc, err)
	}
	if n, err := s.RevokeOwnTokens(ctx, sess.Actor()); err != nil || n != 1 {
		t.Fatalf("revoked %d, %v", n, err)
	}
	if _, err := s.SessionByAPIToken(ctx, tok.Token); !errors.Is(err, ErrNotFound) {
		t.Error("token works after revoking all")
	}
	if acc, _ := s.GetAccount(ctx, sess.User.ID, here); acc.ActiveTokens != 0 {
		t.Errorf("active tokens %d", acc.ActiveTokens)
	}
}

func TestTemporaryPasswordExpires(t *testing.T) {
	s := newStore(t)
	admin := setup(t, s)
	temp := newPassword(t)
	created := mustCreateUser(t, s, admin, NewUserInput{Username: "ada", Password: temp})
	start := s.Now()
	s.Now = func() time.Time { return start.Add(TemporaryPasswordTTL - time.Minute) }
	login(t, s, "ada", temp)

	s.Now = func() time.Time { return start.Add(TemporaryPasswordTTL + time.Minute) }
	if _, err := s.Authenticate(ctx, "ada", temp); !errors.Is(err, ErrPasswordExpired) {
		t.Errorf("expired temporary password: %v", err)
	}
	if _, err := s.Authenticate(ctx, "ada", "wrong password!"); !errors.Is(err, ErrBadCredentials) {
		t.Errorf("a wrong password must not learn about the expiry: %v", err)
	}

	// A new temporary password from a reset gets a new expiry.
	temp = newPassword(t)
	if _, err := s.ResetUserPassword(ctx, admin, created.User.ID, ResetInput{Password: temp}); err != nil {
		t.Fatal(err)
	}
	sess, err := s.SessionByToken(ctx, login(t, s, "ada", temp))
	if err != nil || !sess.MustChangePassword {
		t.Fatalf("session %+v, %v", sess, err)
	}
	newPw := newPassword(t)
	if err := s.ChangePassword(ctx, sess.Actor(), "", PasswordChange{CurrentPassword: temp, NewPassword: newPw}); err != nil {
		t.Fatal(err)
	}
	s.Now = func() time.Time { return start.Add(10 * TemporaryPasswordTTL) }
	login(t, s, "ada", newPw)
}

func TestBootstrapAdminMustChangePassword(t *testing.T) {
	s := newStore(t)
	u, err := s.Setup(ctx, SetupInput{Username: "admin", Password: "correct horse battery", MustChangePassword: true})
	if err != nil {
		t.Fatal(err)
	}
	s.Now = func() time.Time { return time.Now().Add(365 * 24 * time.Hour) }
	sess, err := s.SessionByToken(ctx, login(t, s, "admin", "correct horse battery"))
	if err != nil || !sess.MustChangePassword || sess.User.ID != u.ID {
		t.Fatalf("session %+v, %v", sess, err)
	}
	if ok, err := s.CheckPassword(ctx, u.ID, "correct horse battery"); !ok || err != nil {
		t.Errorf("check password %v, %v", ok, err)
	}
	if ok, _ := s.CheckPassword(ctx, u.ID, "wrong"); ok {
		t.Error("wrong password accepted")
	}
}
