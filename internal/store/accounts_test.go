package store

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"testing"
	"time"
)

func newPassword(t *testing.T) string {
	t.Helper()
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}

func mustCreateUser(t *testing.T, s *Store, a Actor, in NewUserInput) CreatedUser {
	t.Helper()
	out, err := s.CreateUser(ctx, a, in)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func login(t *testing.T, s *Store, username, password string) string {
	t.Helper()
	u, err := s.Authenticate(ctx, username, password)
	if err != nil {
		t.Fatalf("login %s: %v", username, err)
	}
	token, err := s.CreateSession(ctx, u.ID, "test")
	if err != nil {
		t.Fatal(err)
	}
	return token
}

type logEntry struct {
	TreeID    *int64
	UserID    *int64
	Entity    string
	EntityID  int64
	Action    string
	Before    *string
	After     *string
	TokenName *string
}

func lastLog(t *testing.T, s *Store) logEntry {
	t.Helper()
	var e logEntry
	err := s.DB.QueryRow(`SELECT tree_id, user_id, entity_type, entity_id, action, before_json, after_json, token_name
		FROM change_log ORDER BY id DESC LIMIT 1`).Scan(&e.TreeID, &e.UserID, &e.Entity, &e.EntityID, &e.Action, &e.Before, &e.After, &e.TokenName)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestCreateUserWithTemporaryPassword(t *testing.T) {
	s := newStore(t)
	admin := setup(t, s)
	password := newPassword(t)
	out := mustCreateUser(t, s, admin, NewUserInput{Username: "ada", DisplayName: " Ada ", Password: password, TreeRole: RoleEditor})
	if out.Link != nil || out.User.DisplayName != "Ada" || out.User.Kind != UserKindPerson || out.User.Role != UserRoleUser || !out.User.MustChangePassword {
		t.Fatalf("created %+v", out)
	}
	if len(out.User.Trees) != 1 || out.User.Trees[0].Role != RoleEditor {
		t.Errorf("trees %+v", out.User.Trees)
	}
	token := login(t, s, "ada", password)
	sess, err := s.SessionByToken(ctx, token)
	if err != nil || !sess.MustChangePassword || sess.TreeRole != RoleEditor {
		t.Fatalf("session %+v, %v", sess, err)
	}

	e := lastLog(t, s)
	if e.Entity != "tree_member" || e.TreeID == nil || *e.TreeID != admin.TreeID {
		t.Errorf("member log %+v", e)
	}
	var userLog logEntry
	if err := s.DB.QueryRow(`SELECT tree_id, user_id, after_json FROM change_log WHERE entity_type = 'user'`).Scan(&userLog.TreeID, &userLog.UserID, &userLog.After); err != nil {
		t.Fatal(err)
	}
	if userLog.TreeID != nil || *userLog.UserID != admin.UserID || *userLog.After != `{"username":"ada","displayName":"Ada","kind":"person","role":"user","disabled":false,"password":"temporary"}` {
		t.Errorf("user log %+v %s", userLog, *userLog.After)
	}

	other := newPassword(t)
	err = s.ChangePassword(ctx, sess.Actor(), token, PasswordChange{CurrentPassword: password, NewPassword: other})
	if err != nil {
		t.Fatal(err)
	}
	if sess, _ := s.SessionByToken(ctx, token); sess.MustChangePassword {
		t.Error("still has to change the password")
	}
}

func TestCreateUserValidation(t *testing.T) {
	s := newStore(t)
	admin := setup(t, s)
	password := newPassword(t)
	tests := []struct {
		in    NewUserInput
		field string
	}{
		{NewUserInput{Username: "Admin", Password: password}, "username"},
		{NewUserInput{Username: "x", Password: password}, "username"},
		{NewUserInput{Username: "ada", Password: "short"}, "password"},
		{NewUserInput{Username: "ada"}, "password"},
		{NewUserInput{Username: "ada", Password: password, Invite: true}, "password"},
		{NewUserInput{Username: "ada", Password: password, Role: "root"}, "role"},
		{NewUserInput{Username: "ada", Password: password, TreeRole: "boss"}, "treeRole"},
		{NewUserInput{Username: "app", Kind: UserKindService, Password: password}, "password"},
		{NewUserInput{Username: "app", Kind: UserKindService, Invite: true}, "password"},
		{NewUserInput{Username: "app", Kind: UserKindService, Role: UserRoleAdmin}, "role"},
		{NewUserInput{Username: "app", Kind: UserKindService, TreeRole: RoleOwner}, "treeRole"},
		{NewUserInput{Username: "app", Kind: "robot"}, "kind"},
	}
	for _, tt := range tests {
		_, err := s.CreateUser(ctx, admin, tt.in)
		validationField(t, err, tt.field)
	}
	_, err := s.CreateUser(ctx, Actor{UserID: admin.UserID}, NewUserInput{Username: "ada", Invite: true, TreeRole: RoleViewer})
	validationField(t, err, "treeRole")
}

func TestInvitation(t *testing.T) {
	s := newStore(t)
	admin := setup(t, s)
	out := mustCreateUser(t, s, admin, NewUserInput{Username: "ada", Invite: true, TreeRole: RoleViewer})
	if out.Link == nil || out.Link.Purpose != LinkInvite || out.User.PendingLink == nil {
		t.Fatalf("created %+v", out)
	}
	if _, err := s.Authenticate(ctx, "ada", ""); !errors.Is(err, ErrBadCredentials) {
		t.Errorf("invited user signs in without a password: %v", err)
	}
	info, err := s.AccountLinkInfo(ctx, out.Link.Token)
	if err != nil || info.Username != "ada" || info.Purpose != LinkInvite {
		t.Fatalf("info %+v, %v", info, err)
	}
	if _, err := s.UseAccountLink(ctx, out.Link.Token, "short"); err == nil {
		t.Fatal("short password accepted")
	}
	password := newPassword(t)
	if _, err := s.UseAccountLink(ctx, out.Link.Token, password); err != nil {
		t.Fatal(err)
	}
	login(t, s, "ada", password)
	if _, err := s.UseAccountLink(ctx, out.Link.Token, password); !errors.Is(err, ErrNotFound) {
		t.Errorf("second use: %v", err)
	}
	if u, _ := s.GetUser(ctx, out.User.ID); u.PendingLink != nil || u.MustChangePassword {
		t.Errorf("after use %+v", u)
	}

	late := mustCreateUser(t, s, admin, NewUserInput{Username: "bob", Invite: true})
	now := s.Now()
	s.Now = func() time.Time { return now.Add(InviteTTL + time.Second) }
	if _, err := s.AccountLinkInfo(ctx, late.Link.Token); !errors.Is(err, ErrNotFound) {
		t.Errorf("expired link: %v", err)
	}
	if u, _ := s.GetUser(ctx, late.User.ID); u.PendingLink == nil || !u.PendingLink.Expired {
		t.Errorf("pending link %+v", u.PendingLink)
	}
}

func TestResetUserPassword(t *testing.T) {
	s := newStore(t)
	admin := setup(t, s)
	password := newPassword(t)
	ada := mustCreateUser(t, s, admin, NewUserInput{Username: "ada", Password: password, TreeRole: RoleEditor}).User
	token := login(t, s, "ada", password)

	out, err := s.ResetUserPassword(ctx, admin, ada.ID, ResetInput{Link: true})
	if err != nil || out.Link == nil || out.Link.Purpose != LinkReset {
		t.Fatalf("link %+v, %v", out, err)
	}
	if _, err := s.SessionByToken(ctx, token); !errors.Is(err, ErrNotFound) {
		t.Error("session survived the reset")
	}
	if _, err := s.Authenticate(ctx, "ada", password); !errors.Is(err, ErrBadCredentials) {
		t.Error("old password still works after a reset link")
	}

	temp := newPassword(t)
	if out, err := s.ResetUserPassword(ctx, admin, ada.ID, ResetInput{Password: temp}); err != nil || out.Link != nil {
		t.Fatalf("temporary: %v, %v", out, err)
	}
	if _, err := s.AccountLinkInfo(ctx, "anything"); !errors.Is(err, ErrNotFound) {
		t.Error(err)
	}
	if u, _ := s.GetUser(ctx, ada.ID); !u.MustChangePassword || u.PendingLink != nil {
		t.Errorf("after temporary reset %+v", u)
	}
	login(t, s, "ada", temp)

	_, err = s.ResetUserPassword(ctx, admin, ada.ID, ResetInput{Password: temp, Link: true})
	validationField(t, err, "password")
}

func TestDisableUser(t *testing.T) {
	s := newStore(t)
	admin := setup(t, s)
	password := newPassword(t)
	ada := mustCreateUser(t, s, admin, NewUserInput{Username: "ada", Password: password, TreeRole: RoleEditor}).User
	token := login(t, s, "ada", password)
	sess, _ := s.SessionByToken(ctx, token)
	apiToken, err := s.CreateAPIToken(ctx, sess.Actor(), APITokenInput{Name: "script", Scopes: EditAllScopes, Private: true})
	if err != nil {
		t.Fatal(err)
	}

	u, err := s.UpdateUser(ctx, admin, ada.ID, UserPatch{Disabled: ptr(true)})
	if err != nil || u.DisabledAt == nil {
		t.Fatalf("disable: %+v, %v", u, err)
	}
	if _, err := s.SessionByToken(ctx, token); !errors.Is(err, ErrNotFound) {
		t.Error("session survived")
	}
	if _, err := s.SessionByAPIToken(ctx, apiToken.Token); !errors.Is(err, ErrNotFound) {
		t.Error("token works while disabled")
	}
	if _, err := s.Authenticate(ctx, "ada", password); !errors.Is(err, ErrAccountDisabled) {
		t.Errorf("login while disabled: %v", err)
	}
	if _, err := s.Authenticate(ctx, "ada", "wrong password"); !errors.Is(err, ErrBadCredentials) {
		t.Errorf("wrong password while disabled: %v", err)
	}
	if _, err := s.UpdateUser(ctx, admin, ada.ID, UserPatch{Disabled: ptr(false)}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SessionByAPIToken(ctx, apiToken.Token); err != nil {
		t.Errorf("token after enabling: %v", err)
	}
	if _, err := s.UpdateUser(ctx, admin, admin.UserID, UserPatch{Disabled: ptr(true)}); !errors.Is(err, ErrSelf) {
		t.Errorf("disable self: %v", err)
	}
}

func TestLastAdminGuard(t *testing.T) {
	s := newStore(t)
	admin := setup(t, s)
	for _, p := range []UserPatch{{Role: ptr(UserRoleUser)}, {Disabled: ptr(true)}} {
		if _, err := s.UpdateUser(ctx, Actor{UserID: 999}, admin.UserID, p); !errors.Is(err, ErrLastAdmin) {
			t.Errorf("%+v: %v", p, err)
		}
	}
	if err := s.DeleteUser(ctx, Actor{UserID: 999}, admin.UserID); !errors.Is(err, ErrLastAdmin) {
		t.Errorf("delete: %v", err)
	}

	second := mustCreateUser(t, s, admin, NewUserInput{Username: "root2", Role: UserRoleAdmin, Password: newPassword(t)}).User
	if _, err := s.UpdateUser(ctx, admin, second.ID, UserPatch{Disabled: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	// A disabled administrator does not count.
	if _, err := s.UpdateUser(ctx, Actor{UserID: second.ID}, admin.UserID, UserPatch{Role: ptr(UserRoleUser)}); !errors.Is(err, ErrLastAdmin) {
		t.Errorf("demote with only a disabled admin left: %v", err)
	}
	if _, err := s.UpdateUser(ctx, admin, second.ID, UserPatch{Disabled: ptr(false)}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateUser(ctx, admin, admin.UserID, UserPatch{Role: ptr(UserRoleUser)}); err != nil {
		t.Errorf("demote with another admin: %v", err)
	}
}

func TestDeleteUser(t *testing.T) {
	s := newStore(t)
	admin := setup(t, s)
	if err := s.DeleteUser(ctx, admin, admin.UserID); !errors.Is(err, ErrSelf) {
		t.Errorf("delete self: %v", err)
	}
	owner := mustCreateUser(t, s, admin, NewUserInput{Username: "ada", Password: newPassword(t), TreeRole: RoleOwner}).User
	other := otherTree(t, s)
	if err := s.DeleteUser(ctx, admin, other.UserID); !errors.Is(err, ErrLastOwner) {
		t.Errorf("last owner: %v", err)
	}
	// ada shares ownership of the admin's tree with the admin.
	p := mustPerson(t, s, Actor{UserID: owner.ID, TreeID: admin.TreeID, Role: RoleOwner}, "Grace", "Example")
	if err := s.DeleteUser(ctx, admin, owner.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetUser(ctx, owner.ID); !errors.Is(err, ErrNotFound) {
		t.Error("still there")
	}
	if _, err := s.GetPerson(ctx, admin, p.ID); err != nil {
		t.Errorf("their person went with them: %v", err)
	}
	e := lastLog(t, s)
	if e.Entity != "user" || e.Action != "delete" || e.TreeID != nil || e.EntityID != owner.ID {
		t.Errorf("log %+v", e)
	}
	if err := s.DeleteUser(ctx, admin, owner.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("twice: %v", err)
	}
}

// A tree must keep an owner who can sign in: a disabled owner does not
// count, and the only active owner cannot be disabled.
func TestDisabledOwnersDoNotCount(t *testing.T) {
	s := newStore(t)
	admin := setup(t, s)
	ada := mustCreateUser(t, s, admin, NewUserInput{Username: "ada", Password: newPassword(t), TreeRole: RoleOwner}).User
	other := otherTree(t, s)
	if _, err := s.UpdateUser(ctx, admin, other.UserID, UserPatch{Disabled: ptr(true)}); !errors.Is(err, ErrLastOwner) {
		t.Errorf("disable the only owner: %v", err)
	}
	if _, err := s.UpdateUser(ctx, admin, ada.ID, UserPatch{Disabled: ptr(true)}); err != nil {
		t.Fatalf("disable one of two owners: %v", err)
	}
	if _, err := s.SetMemberRole(ctx, admin, admin.TreeID, admin.UserID, RoleEditor); !errors.Is(err, ErrLastOwner) {
		t.Errorf("demote with only a disabled owner left: %v", err)
	}
	if err := s.RemoveMember(ctx, admin, admin.TreeID, admin.UserID); !errors.Is(err, ErrLastOwner) {
		t.Errorf("remove with only a disabled owner left: %v", err)
	}
	second := mustCreateUser(t, s, admin, NewUserInput{Username: "root2", Role: UserRoleAdmin, Password: newPassword(t)}).User
	if err := s.DeleteUser(ctx, Actor{UserID: second.ID}, admin.UserID); !errors.Is(err, ErrLastOwner) {
		t.Errorf("delete with only a disabled owner left: %v", err)
	}
	if _, err := s.UpdateUser(ctx, admin, ada.ID, UserPatch{Disabled: ptr(false)}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetMemberRole(ctx, admin, admin.TreeID, admin.UserID, RoleEditor); err != nil {
		t.Errorf("demote with another active owner: %v", err)
	}
}

func TestMembers(t *testing.T) {
	s := newStore(t)
	admin := setup(t, s)
	mustCreateUser(t, s, admin, NewUserInput{Username: "ada", Password: newPassword(t)})
	svc := mustCreateUser(t, s, admin, NewUserInput{Username: "diary", Kind: UserKindService}).User

	_, err := s.AddMember(ctx, admin, admin.TreeID, MemberInput{Username: "nobody", Role: RoleViewer})
	validationField(t, err, "username")
	_, err = s.AddMember(ctx, admin, admin.TreeID, MemberInput{Username: "admin", Role: RoleViewer})
	validationField(t, err, "username")
	_, err = s.AddMember(ctx, admin, admin.TreeID, MemberInput{Username: "diary", Role: RoleOwner})
	validationField(t, err, "role")

	m, err := s.AddMember(ctx, admin, admin.TreeID, MemberInput{Username: "ADA", Role: RoleViewer})
	if err != nil || m.Username != "ada" || m.Role != RoleViewer {
		t.Fatalf("add: %+v, %v", m, err)
	}
	if _, err := s.AddMember(ctx, admin, admin.TreeID, MemberInput{Username: "diary", Role: RoleEditor}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetMemberRole(ctx, admin, admin.TreeID, svc.ID, RoleOwner); err == nil {
		t.Error("service account made owner")
	}
	if _, err := s.SetMemberRole(ctx, admin, admin.TreeID, admin.UserID, RoleEditor); !errors.Is(err, ErrLastOwner) {
		t.Errorf("demote last owner: %v", err)
	}
	if err := s.RemoveMember(ctx, admin, admin.TreeID, admin.UserID); !errors.Is(err, ErrLastOwner) {
		t.Errorf("remove last owner: %v", err)
	}
	if _, err := s.SetMemberRole(ctx, admin, admin.TreeID, m.UserID, RoleOwner); err != nil {
		t.Fatal(err)
	}
	e := lastLog(t, s)
	if e.Entity != "tree_member" || e.Action != "update" || *e.TreeID != admin.TreeID || *e.After != `{"username":"ada","role":"owner"}` {
		t.Errorf("log %+v", e)
	}
	if err := s.RemoveMember(ctx, admin, admin.TreeID, admin.UserID); err != nil {
		t.Errorf("remove with another owner: %v", err)
	}
	list, err := s.ListMembers(ctx, admin.TreeID)
	if err != nil || len(list) != 2 || list[0].Username != "ada" || list[1].Kind != UserKindService {
		t.Errorf("members %+v, %v", list, err)
	}
	if role, err := s.TreeRoleOf(ctx, admin.TreeID, admin.UserID); err != nil || role != "" {
		t.Errorf("role after removal %q, %v", role, err)
	}
	if _, err := s.TreeRoleOf(ctx, 999, admin.UserID); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown tree: %v", err)
	}
}

func TestSessionFindsANewTree(t *testing.T) {
	s := newStore(t)
	admin := setup(t, s)
	password := newPassword(t)
	mustCreateUser(t, s, admin, NewUserInput{Username: "ada", Password: password})
	token := login(t, s, "ada", password)
	if sess, _ := s.SessionByToken(ctx, token); sess.TreeID != 0 {
		t.Fatalf("tree before being added: %d", sess.TreeID)
	}
	if _, err := s.AddMember(ctx, admin, admin.TreeID, MemberInput{Username: "ada", Role: RoleViewer}); err != nil {
		t.Fatal(err)
	}
	if sess, _ := s.SessionByToken(ctx, token); sess.TreeID != admin.TreeID || sess.TreeRole != RoleViewer {
		t.Errorf("session after being added: %+v", sess)
	}
}

func TestServiceAccount(t *testing.T) {
	s := newStore(t)
	admin := setup(t, s)
	svc := mustCreateUser(t, s, admin, NewUserInput{Username: "diary", DisplayName: "Voice diary", Kind: UserKindService, TreeRole: RoleViewer}).User
	person := mustCreateUser(t, s, admin, NewUserInput{Username: "ada", Password: newPassword(t)}).User

	if _, err := s.Authenticate(ctx, "diary", ""); !errors.Is(err, ErrBadCredentials) {
		t.Errorf("service login: %v", err)
	}
	if _, err := s.ResetUserPassword(ctx, admin, svc.ID, ResetInput{Link: true}); !errors.Is(err, ErrServiceAccount) {
		t.Errorf("reset link: %v", err)
	}
	if _, err := s.SetPassword(ctx, svc.ID, newPassword(t)); !errors.Is(err, ErrServiceAccount) {
		t.Errorf("set password: %v", err)
	}
	if _, err := s.UpdateUser(ctx, admin, svc.ID, UserPatch{Role: ptr(UserRoleAdmin)}); err == nil {
		t.Error("service account made admin")
	}
	if _, err := s.CreateServiceToken(ctx, admin, person.ID, ServiceTokenInput{APITokenInput{Name: "x", Scopes: ReadAllScopes, Private: true}, admin.TreeID}); !errors.Is(err, ErrNotService) {
		t.Errorf("token for a person: %v", err)
	}
	_, err := s.CreateServiceToken(ctx, admin, svc.ID, ServiceTokenInput{APITokenInput{Name: "phone", Scopes: EditAllScopes, Private: true}, admin.TreeID})
	validationField(t, err, "scopes")
	_, err = s.CreateServiceToken(ctx, admin, svc.ID, ServiceTokenInput{APITokenInput{Name: "phone", Scopes: ReadAllScopes, Private: true}, 999})
	validationField(t, err, "treeId")

	if _, err := s.SetMemberRole(ctx, admin, admin.TreeID, svc.ID, RoleEditor); err != nil {
		t.Fatal(err)
	}
	tok, err := s.CreateServiceToken(ctx, admin, svc.ID, ServiceTokenInput{APITokenInput{Name: "phone", Scopes: EditAllScopes, Private: true}, admin.TreeID})
	if err != nil || tok.Token == "" || tok.TreeID != admin.TreeID {
		t.Fatalf("token %+v, %v", tok, err)
	}
	e := lastLog(t, s)
	if e.Entity != "api_token" || *e.UserID != admin.UserID || *e.TreeID != admin.TreeID {
		t.Errorf("token log %+v", e)
	}

	sess, err := s.SessionByAPIToken(ctx, tok.Token)
	if err != nil || sess.User.ID != svc.ID || sess.TreeRole != RoleEditor || sess.User.Kind != UserKindService {
		t.Fatalf("session %+v, %v", sess, err)
	}
	mustPerson(t, s, sess.Actor(), "Grace", "Example")
	e = lastLog(t, s)
	if *e.UserID != svc.ID || e.TokenName == nil || *e.TokenName != "phone" {
		t.Errorf("change by the service %+v", e)
	}

	list, err := s.ListServiceTokens(ctx, svc.ID)
	if err != nil || len(list) != 1 || list[0].Token != "" || list[0].TreeName == "" {
		t.Errorf("list %+v, %v", list, err)
	}

	if _, err := s.UpdateUser(ctx, admin, svc.ID, UserPatch{Disabled: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SessionByAPIToken(ctx, tok.Token); !errors.Is(err, ErrNotFound) {
		t.Error("token works while disabled")
	}
	if _, err := s.UpdateUser(ctx, admin, svc.ID, UserPatch{Disabled: ptr(false)}); err != nil {
		t.Fatal(err)
	}
	if err := s.RevokeServiceToken(ctx, admin, person.ID, tok.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("revoke through another account: %v", err)
	}
	if err := s.RevokeServiceToken(ctx, admin, svc.ID, tok.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SessionByAPIToken(ctx, tok.Token); !errors.Is(err, ErrNotFound) {
		t.Error("token works after revoking")
	}

	again, err := s.CreateServiceToken(ctx, admin, svc.ID, ServiceTokenInput{APITokenInput{Name: "phone 2", Scopes: ReadAllScopes, Private: true}, admin.TreeID})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteUser(ctx, admin, svc.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SessionByAPIToken(ctx, again.Token); !errors.Is(err, ErrNotFound) {
		t.Error("token works after deleting the account")
	}
}

func TestAccount(t *testing.T) {
	s := newStore(t)
	admin := setup(t, s)
	password := newPassword(t)
	ada := mustCreateUser(t, s, admin, NewUserInput{Username: "ada", Password: password, TreeRole: RoleViewer}).User
	here := login(t, s, "ada", password)
	login(t, s, "ada", password)
	elsewhere := login(t, s, "ada", password)
	sess, _ := s.SessionByToken(ctx, here)

	acc, err := s.GetAccount(ctx, ada.ID, here)
	if err != nil || acc.OtherSessions != 2 || !acc.MustChangePassword {
		t.Fatalf("account %+v, %v", acc, err)
	}
	if err := s.UpdateAccount(ctx, sess.Actor(), "Ada Lovelace"); err != nil {
		t.Fatal(err)
	}
	if u, _ := s.GetUser(ctx, ada.ID); u.DisplayName != "Ada Lovelace" {
		t.Errorf("display name %q", u.DisplayName)
	}

	err = s.ChangePassword(ctx, sess.Actor(), here, PasswordChange{CurrentPassword: "wrong one!", NewPassword: newPassword(t)})
	validationField(t, err, "currentPassword")
	err = s.ChangePassword(ctx, sess.Actor(), here, PasswordChange{CurrentPassword: password, NewPassword: password})
	validationField(t, err, "newPassword")
	if err := s.ChangePassword(ctx, sess.Actor(), here, PasswordChange{CurrentPassword: password, NewPassword: newPassword(t)}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SessionByToken(ctx, here); err != nil {
		t.Errorf("current session ended: %v", err)
	}
	if _, err := s.SessionByToken(ctx, elsewhere); !errors.Is(err, ErrNotFound) {
		t.Error("other session survived the password change")
	}

	newPw := newPassword(t)
	if _, err := s.SetPassword(ctx, ada.ID, newPw); err != nil {
		t.Fatal(err)
	}
	here = login(t, s, "ada", newPw)
	login(t, s, "ada", newPw)
	if n, err := s.SignOutOtherSessions(ctx, ada.ID, here); err != nil || n != 1 {
		t.Errorf("signed out %d, %v", n, err)
	}
	e := lastLog(t, s)
	if e.UserID != nil || e.TreeID != nil || *e.After != `{"username":"ada","displayName":"Ada Lovelace","kind":"person","role":"user","disabled":false,"password":"chosen"}` {
		t.Errorf("command line log %+v", e)
	}
}
