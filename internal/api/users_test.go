package api

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/praetorianer777/gotree/internal/store"
)

func generatedPassword(t *testing.T) string {
	t.Helper()
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}

func signIn(t *testing.T, ts *httptest.Server, username, password string) *client {
	t.Helper()
	c := newClient(t, ts)
	c.call("POST", "/api/auth/login", map[string]string{"username": username, "password": password}, http.StatusNoContent, nil)
	c.password = password
	return c
}

// signInAndChange signs in with a temporary password and replaces it, as
// the server insists before anything else.
func signInAndChange(t *testing.T, ts *httptest.Server, username, temp string) *client {
	t.Helper()
	c := signIn(t, ts, username, temp)
	c.password = generatedPassword(t)
	c.call("POST", "/api/account/password", map[string]string{"currentPassword": temp, "newPassword": c.password}, http.StatusNoContent, nil)
	return c
}

func TestUserManagementIsForAdminsInTheBrowser(t *testing.T) {
	ts := newServer(t, builtFrontend)
	admin := loggedIn(t, ts)
	password := generatedPassword(t)
	admin.call("POST", "/api/users", map[string]any{"username": "ada", "password": password, "treeRole": "owner"}, http.StatusCreated, nil)
	ada := signInAndChange(t, ts, "ada", password)
	if status, _ := ada.do("GET", "/api/users", nil); status != http.StatusForbidden {
		t.Errorf("non-admin lists users: %d", status)
	}

	token := bearer(t, ts, createToken(admin, "Admin script", "edit").Token)
	for _, path := range []string{"/api/users", "/api/account", "/api/trees/1/members"} {
		if status, _ := token("GET", path, nil); status != http.StatusForbidden {
			t.Errorf("token GET %s: %d, want 403", path, status)
		}
	}
	if status, _ := token("POST", "/api/users", map[string]any{"username": "evil", "kind": "service"}); status != http.StatusForbidden {
		t.Errorf("token creates a user: %d", status)
	}
}

func TestInvitationLink(t *testing.T) {
	ts := newServer(t, builtFrontend)
	admin := loggedIn(t, ts)
	var created store.CreatedUser
	admin.call("POST", "/api/users", map[string]any{"username": "ada", "displayName": "Ada", "invite": true, "treeRole": "viewer"}, http.StatusCreated, &created)
	if created.Link == nil || created.Link.Token == "" {
		t.Fatalf("created %+v", created)
	}
	path := "/api/auth/links/" + created.Link.Token

	guest := newClient(t, ts)
	var info store.LinkInfo
	guest.call("GET", path, nil, http.StatusOK, &info)
	if info.Username != "ada" || info.Purpose != "invite" {
		t.Errorf("info %+v", info)
	}
	guest.call("POST", path, map[string]string{"password": "short"}, http.StatusUnprocessableEntity, nil)
	var state authState
	guest.call("POST", path, map[string]string{"password": generatedPassword(t)}, http.StatusOK, &state)
	if state.User == nil || state.User.Username != "ada" || state.Tree == nil || state.Tree.Role != "viewer" || state.PasswordChangeRequired {
		t.Errorf("state %+v", state)
	}
	guest.call("GET", "/api/persons", nil, http.StatusOK, nil)
	guest.call("POST", path, map[string]string{"password": generatedPassword(t)}, http.StatusNotFound, nil)
	guest.call("GET", "/api/auth/links/unknown", nil, http.StatusNotFound, nil)
}

func TestTemporaryPasswordAndAccount(t *testing.T) {
	ts := newServer(t, builtFrontend)
	admin := loggedIn(t, ts)
	temp := generatedPassword(t)
	var created store.CreatedUser
	admin.call("POST", "/api/users", map[string]any{"username": "ada", "password": temp}, http.StatusCreated, &created)

	ada := signIn(t, ts, "ada", temp)
	other := signIn(t, ts, "ada", temp)
	var state authState
	ada.call("GET", "/api/auth/state", nil, http.StatusOK, &state)
	if !state.PasswordChangeRequired || state.Tree != nil {
		t.Errorf("state %+v", state)
	}
	// Without a tree the account still works.
	var acc store.Account
	ada.call("GET", "/api/account", nil, http.StatusOK, &acc)
	if acc.Username != "ada" || acc.OtherSessions != 1 || !acc.MustChangePassword {
		t.Errorf("account %+v", acc)
	}
	ada.call("PATCH", "/api/account", map[string]string{"displayName": "Ada Example"}, http.StatusOK, &acc)
	if acc.DisplayName != "Ada Example" {
		t.Errorf("display name %q", acc.DisplayName)
	}

	var errBody errorBody
	ada.call("POST", "/api/account/password", map[string]string{"currentPassword": "not it at all", "newPassword": generatedPassword(t)}, http.StatusUnprocessableEntity, &errBody)
	if errBody.Fields["currentPassword"] == "" {
		t.Errorf("error %+v", errBody)
	}
	ada.call("POST", "/api/account/password", map[string]string{"currentPassword": temp, "newPassword": generatedPassword(t)}, http.StatusNoContent, nil)
	ada.call("GET", "/api/auth/state", nil, http.StatusOK, &state)
	if state.User == nil || state.PasswordChangeRequired {
		t.Errorf("after the change %+v", state)
	}
	other.call("GET", "/api/account", nil, http.StatusUnauthorized, nil)

	var out signedOut
	ada.call("POST", "/api/account/sign-out-others", nil, http.StatusOK, &out)
	if out.SignedOut != 0 {
		t.Errorf("signed out %d", out.SignedOut)
	}
}

func TestDisableAndGuards(t *testing.T) {
	ts := newServer(t, builtFrontend)
	admin := loggedIn(t, ts)
	password := generatedPassword(t)
	var created store.CreatedUser
	admin.call("POST", "/api/users", map[string]any{"username": "ada", "password": password, "treeRole": "editor"}, http.StatusCreated, &created)
	ada := signInAndChange(t, ts, "ada", password)
	path := fmt.Sprintf("/api/users/%d", created.User.ID)
	ada.call("GET", "/api/persons", nil, http.StatusOK, nil)

	admin.call("PATCH", path, map[string]any{"disabled": true}, http.StatusOK, nil)
	ada.call("GET", "/api/persons", nil, http.StatusUnauthorized, nil)
	var errBody errorBody
	newClient(t, ts).call("POST", "/api/auth/login", map[string]string{"username": "ada", "password": ada.password}, http.StatusForbidden, &errBody)
	if errBody.Error != store.ErrAccountDisabled.Error() {
		t.Errorf("login error %q", errBody.Error)
	}

	var me authState
	admin.call("GET", "/api/auth/state", nil, http.StatusOK, &me)
	self := fmt.Sprintf("/api/users/%d", me.User.ID)
	admin.call("DELETE", self, nil, http.StatusConflict, &errBody)
	if errBody.Error != store.ErrSelf.Error() {
		t.Errorf("delete self: %q", errBody.Error)
	}
	admin.call("PATCH", self, map[string]any{"role": "user"}, http.StatusConflict, &errBody)
	if errBody.Error != store.ErrLastAdmin.Error() {
		t.Errorf("demote last admin: %q", errBody.Error)
	}

	var link store.ResetResult
	admin.call("POST", path+"/password", map[string]any{"link": true}, http.StatusOK, &link)
	if link.Link == nil || link.Link.Purpose != "reset" {
		t.Errorf("reset %+v", link)
	}
	admin.call("DELETE", path, nil, http.StatusNoContent, nil)
	admin.call("GET", path, nil, http.StatusNotFound, nil)
}

// A session alone cannot mint a lasting credential or a new administrator:
// these steps take the admin's password, as /api/tokens does.
func TestAdminPowersNeedThePassword(t *testing.T) {
	ts := newServer(t, builtFrontend)
	admin := loggedIn(t, ts)
	var me authState
	admin.call("GET", "/api/auth/state", nil, http.StatusOK, &me)
	var svc store.CreatedUser
	admin.call("POST", "/api/users", map[string]any{"username": "diary", "kind": "service", "treeRole": "editor"}, http.StatusCreated, &svc)
	tokens := fmt.Sprintf("/api/users/%d/tokens", svc.User.ID)
	token := map[string]any{"name": "Phone", "scopes": store.EditAllScopes, "private": true, "treeId": me.Tree.ID}
	newAdmin := map[string]any{"username": "root2", "password": generatedPassword(t), "role": "admin"}
	temp := generatedPassword(t)
	var ada store.CreatedUser
	admin.call("POST", "/api/users", map[string]any{"username": "ada", "password": temp, "treeRole": "editor"}, http.StatusCreated, &ada)
	promote := map[string]any{"role": "admin"}
	adaPath := fmt.Sprintf("/api/users/%d", ada.User.ID)

	for _, pw := range []string{"", "wrong password"} {
		var errBody errorBody
		token["currentPassword"], newAdmin["currentPassword"], promote["currentPassword"] = pw, pw, pw
		admin.call("POST", tokens, token, http.StatusUnprocessableEntity, &errBody)
		admin.call("POST", "/api/users", newAdmin, http.StatusUnprocessableEntity, &errBody)
		admin.call("PATCH", adaPath, promote, http.StatusUnprocessableEntity, &errBody)
		if errBody.Fields["currentPassword"] == "" {
			t.Errorf("password %q: %+v", pw, errBody)
		}
	}
	token["currentPassword"], newAdmin["currentPassword"], promote["currentPassword"] = admin.password, admin.password, admin.password
	admin.call("POST", tokens, token, http.StatusCreated, nil)
	admin.call("POST", "/api/users", newAdmin, http.StatusCreated, nil)
	admin.call("PATCH", adaPath, promote, http.StatusOK, nil)
	// Steps that grant no admin power need no password.
	admin.call("POST", "/api/users", map[string]any{"username": "bob", "password": generatedPassword(t), "treeRole": "viewer"}, http.StatusCreated, nil)
	admin.call("PATCH", adaPath, map[string]any{"role": "user"}, http.StatusOK, nil)
}

func TestTreeMembers(t *testing.T) {
	ts := newServer(t, builtFrontend)
	admin := loggedIn(t, ts)
	var me authState
	admin.call("GET", "/api/auth/state", nil, http.StatusOK, &me)
	members := fmt.Sprintf("/api/trees/%d/members", me.Tree.ID)
	viewerPw, ownerPw, outsiderPw := generatedPassword(t), generatedPassword(t), generatedPassword(t)
	admin.call("POST", "/api/users", map[string]any{"username": "vic", "password": viewerPw, "treeRole": "viewer"}, http.StatusCreated, nil)
	admin.call("POST", "/api/users", map[string]any{"username": "olga", "password": ownerPw}, http.StatusCreated, nil)
	admin.call("POST", "/api/users", map[string]any{"username": "out", "password": outsiderPw}, http.StatusCreated, nil)

	var olga store.Member
	admin.call("POST", members, map[string]string{"username": "olga", "role": "owner"}, http.StatusCreated, &olga)
	owner := signInAndChange(t, ts, "olga", ownerPw)
	var list []store.Member
	owner.call("GET", members, nil, http.StatusOK, &list)
	if len(list) != 3 {
		t.Errorf("members %+v", list)
	}
	if status, _ := signInAndChange(t, ts, "vic", viewerPw).do("GET", members, nil); status != http.StatusForbidden {
		t.Errorf("viewer: %d", status)
	}
	if status, _ := signInAndChange(t, ts, "out", outsiderPw).do("GET", members, nil); status != http.StatusNotFound {
		t.Errorf("outsider: %d", status)
	}
	owner.call("PATCH", fmt.Sprintf("%s/%d", members, me.User.ID), map[string]string{"role": "editor"}, http.StatusOK, nil)
	var errBody errorBody
	owner.call("DELETE", fmt.Sprintf("%s/%d", members, olga.UserID), nil, http.StatusConflict, &errBody)
	if errBody.Error != store.ErrLastOwner.Error() {
		t.Errorf("remove last owner: %q", errBody.Error)
	}
	// The admin is no owner any more, but still manages members.
	admin.call("DELETE", fmt.Sprintf("%s/%d", members, me.User.ID), nil, http.StatusNoContent, nil)
	admin.call("GET", "/api/trees/999/members", nil, http.StatusNotFound, nil)
}

// Removing a member revokes their tokens for the tree, so adding them
// back later does not bring a lost or stolen token back to life.
func TestRemovingAMemberRevokesTheirTokens(t *testing.T) {
	ts := newServer(t, builtFrontend)
	admin := loggedIn(t, ts)
	temp := generatedPassword(t)
	var created store.CreatedUser
	admin.call("POST", "/api/users", map[string]any{"username": "ada", "password": temp, "treeRole": "editor"}, http.StatusCreated, &created)
	ada := signInAndChange(t, ts, "ada", temp)
	tok := bearer(t, ts, createToken(ada, "Laptop", "edit").Token)
	if status, _ := tok("GET", "/api/persons", nil); status != http.StatusOK {
		t.Fatalf("token before removal: %d", status)
	}
	admin.call("DELETE", fmt.Sprintf("/api/trees/1/members/%d", created.User.ID), nil, http.StatusNoContent, nil)
	admin.call("POST", "/api/trees/1/members", map[string]any{"username": "ada", "role": "editor"}, http.StatusCreated, nil)
	if status, body := tok("POST", "/api/persons", map[string]any{"givenNames": "Revived"}); status != http.StatusUnauthorized {
		t.Errorf("token after removing and re-adding: %d %s", status, body)
	}
	var list []store.ServiceToken
	admin.call("GET", fmt.Sprintf("/api/users/%d/tokens", created.User.ID), nil, http.StatusOK, &list)
	if len(list) != 1 || list[0].RevokedAt == nil {
		t.Errorf("tokens after removal %+v", list)
	}
}

func TestServiceAccountTokens(t *testing.T) {
	ts := newServer(t, builtFrontend)
	admin := loggedIn(t, ts)
	var me authState
	admin.call("GET", "/api/auth/state", nil, http.StatusOK, &me)
	var created store.CreatedUser
	admin.call("POST", "/api/users", map[string]any{"username": "diary", "kind": "service", "treeRole": "editor"}, http.StatusCreated, &created)
	newClient(t, ts).call("POST", "/api/auth/login", map[string]string{"username": "diary", "password": ""}, http.StatusUnauthorized, nil)
	admin.call("POST", fmt.Sprintf("/api/users/%d/password", created.User.ID), map[string]any{"link": true}, http.StatusConflict, nil)

	tokens := fmt.Sprintf("/api/users/%d/tokens", created.User.ID)
	var tok store.ServiceToken
	admin.call("POST", tokens, map[string]any{"name": "Phone", "scopes": store.EditAllScopes, "private": true, "treeId": me.Tree.ID, "currentPassword": admin.password}, http.StatusCreated, &tok)
	if tok.Token == "" {
		t.Fatal("no token")
	}
	svc := bearer(t, ts, tok.Token)
	if status, body := svc("POST", "/api/persons", map[string]string{"givenNames": "Grace"}); status != http.StatusCreated {
		t.Fatalf("service creates a person: %d %s", status, body)
	}
	if status, _ := svc("GET", "/api/tokens", nil); status != http.StatusForbidden {
		t.Errorf("service lists tokens: %d", status)
	}
	var list []store.ServiceToken
	admin.call("GET", tokens, nil, http.StatusOK, &list)
	if len(list) != 1 || list[0].Token != "" {
		t.Errorf("tokens %+v", list)
	}
	admin.call("PATCH", fmt.Sprintf("/api/users/%d", created.User.ID), map[string]any{"disabled": true}, http.StatusOK, nil)
	if status, _ := svc("GET", "/api/persons", nil); status != http.StatusUnauthorized {
		t.Errorf("disabled service: %d", status)
	}
	admin.call("DELETE", fmt.Sprintf("%s/%d", tokens, tok.ID), nil, http.StatusNoContent, nil)
}
