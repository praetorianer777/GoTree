package api

import (
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/praetorianer777/gotree/internal/store"
)

func TestTemporaryPasswordIsEnforcedOnTheServer(t *testing.T) {
	ts := newServer(t, builtFrontend)
	admin := loggedIn(t, ts)
	temp := generatedPassword(t)
	admin.call("POST", "/api/users", map[string]any{"username": "ada", "password": temp, "treeRole": "editor"}, http.StatusCreated, nil)
	ada := signIn(t, ts, "ada", temp)

	for _, tc := range []struct{ method, path string }{
		{"GET", "/api/persons"},
		{"POST", "/api/persons"},
		{"GET", "/api/tokens"},
		{"POST", "/api/tokens"},
		{"POST", "/api/account/sign-out-others"},
		{"GET", "/api/trees/1/members"},
		{"GET", "/api/backup"},
	} {
		var errBody errorBody
		ada.call(tc.method, tc.path, map[string]any{}, http.StatusForbidden, &errBody)
		if errBody.Code != codePasswordChange {
			t.Errorf("%s %s: %+v", tc.method, tc.path, errBody)
		}
	}
	ada.call("GET", "/api/auth/state", nil, http.StatusOK, nil)
	ada.call("GET", "/api/account", nil, http.StatusOK, nil)
	ada.call("PATCH", "/api/account", map[string]string{"displayName": "Ada"}, http.StatusOK, nil)
	ada.call("POST", "/api/account/password", map[string]string{"currentPassword": temp, "newPassword": generatedPassword(t)}, http.StatusNoContent, nil)
	ada.call("GET", "/api/persons", nil, http.StatusOK, nil)
}

func TestExpiredTemporaryPassword(t *testing.T) {
	ts := newServer(t, builtFrontend)
	admin := loggedIn(t, ts)
	temp := generatedPassword(t)
	admin.call("POST", "/api/users", map[string]any{"username": "ada", "password": temp}, http.StatusCreated, nil)
	st := testServers[ts].Store
	st.Now = func() time.Time { return time.Now().Add(store.TemporaryPasswordTTL + time.Minute) }
	var errBody errorBody
	newClient(t, ts).call("POST", "/api/auth/login", map[string]string{"username": "ada", "password": temp}, http.StatusUnauthorized, &errBody)
	if errBody.Error != store.ErrPasswordExpired.Error() || errBody.Code != codePasswordExpired {
		t.Errorf("error %q", errBody.Error)
	}
}

func TestCreatingATokenNeedsThePassword(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	in := map[string]any{"name": "Script", "scopes": []string{"persons:read"}}
	var errBody errorBody
	c.call("POST", "/api/tokens", in, http.StatusUnprocessableEntity, &errBody)
	if errBody.Fields["currentPassword"] == "" {
		t.Errorf("without a password: %+v", errBody)
	}
	in["currentPassword"] = "not my password"
	c.call("POST", "/api/tokens", in, http.StatusUnprocessableEntity, &errBody)
	if errBody.Fields["currentPassword"] == "" {
		t.Errorf("wrong password: %+v", errBody)
	}
	createScopedToken(c, map[string]any{"name": "Script", "scopes": []string{"persons:read"}})
}

func TestPasswordChangeKeepsTokensUntilRevoked(t *testing.T) {
	ts := newServer(t, builtFrontend)
	admin := loggedIn(t, ts)
	tok := createToken(admin, "Script", "read").Token
	newPw := generatedPassword(t)
	admin.call("POST", "/api/account/password", map[string]string{"currentPassword": testPassword, "newPassword": newPw}, http.StatusNoContent, nil)
	if status, _ := bearer(t, ts, tok)("GET", "/api/persons", nil); status != http.StatusOK {
		t.Fatalf("token after the own change: %d", status)
	}
	var acc store.Account
	admin.call("GET", "/api/account", nil, http.StatusOK, &acc)
	if acc.ActiveTokens != 1 {
		t.Errorf("active tokens %d", acc.ActiveTokens)
	}
	var out revokedTokens
	admin.call("POST", "/api/account/revoke-tokens", nil, http.StatusOK, &out)
	if out.Revoked != 1 {
		t.Errorf("revoked %d", out.Revoked)
	}
	if status, _ := bearer(t, ts, tok)("GET", "/api/persons", nil); status != http.StatusUnauthorized {
		t.Errorf("token after revoking all: %d", status)
	}
}

func TestAdminResetRevokesTokensAndSeesThem(t *testing.T) {
	ts := newServer(t, builtFrontend)
	admin := loggedIn(t, ts)
	var created store.CreatedUser
	temp := generatedPassword(t)
	admin.call("POST", "/api/users", map[string]any{"username": "ada", "password": temp, "treeRole": "editor"}, http.StatusCreated, &created)
	ada := signInAndChange(t, ts, "ada", temp)
	tok := createToken(ada, "Ada's script", "read").Token

	path := fmt.Sprintf("/api/users/%d", created.User.ID)
	var list []store.ServiceToken
	admin.call("GET", path+"/tokens", nil, http.StatusOK, &list)
	if len(list) != 1 || list[0].Name != "Ada's script" || list[0].RevokedAt != nil {
		t.Fatalf("an admin sees %+v", list)
	}

	var reset store.ResetResult
	admin.call("POST", path+"/password", map[string]any{"link": true}, http.StatusOK, &reset)
	if reset.RevokedTokens != 1 || reset.Link == nil {
		t.Errorf("reset %+v", reset)
	}
	if status, _ := bearer(t, ts, tok)("GET", "/api/persons", nil); status != http.StatusUnauthorized {
		t.Errorf("token after the reset: %d", status)
	}
	admin.call("GET", path+"/tokens", nil, http.StatusOK, &list)
	if len(list) != 1 || list[0].RevokedAt == nil {
		t.Errorf("after the reset %+v", list)
	}
}

// A reset leaves the person's share links and calendar addresses working,
// since relatives use them, but tells the admin they exist.
func TestAdminResetReportsSharingThatStillWorks(t *testing.T) {
	ts := newServer(t, builtFrontend)
	admin := loggedIn(t, ts)
	var created store.CreatedUser
	temp := generatedPassword(t)
	admin.call("POST", "/api/users", map[string]any{"username": "olga", "password": temp, "treeRole": "owner"}, http.StatusCreated, &created)
	olga := signInAndChange(t, ts, "olga", temp)
	var withdrawn store.ShareLink
	olga.call("POST", "/api/share-links", map[string]any{"label": "Cousins", "scope": "tree", "privacy": "living_names", "expiresOn": ""}, http.StatusCreated, nil)
	olga.call("POST", "/api/share-links", map[string]any{"label": "Old", "scope": "tree", "privacy": "deceased", "expiresOn": ""}, http.StatusCreated, &withdrawn)
	olga.call("DELETE", fmt.Sprintf("/api/share-links/%d", withdrawn.ID), nil, http.StatusNoContent, nil)
	olga.call("POST", "/api/calendar-feeds", map[string]any{"label": "Phone", "includeLiving": true}, http.StatusCreated, nil)
	admin.call("POST", "/api/share-links", map[string]any{"label": "Admin's", "scope": "tree", "privacy": "deceased", "expiresOn": ""}, http.StatusCreated, nil)

	var reset store.ResetResult
	admin.call("POST", fmt.Sprintf("/api/users/%d/password", created.User.ID), map[string]any{"link": true}, http.StatusOK, &reset)
	if reset.ShareLinks != 1 || reset.CalendarFeeds != 1 {
		t.Errorf("reset %+v, want 1 share link and 1 calendar feed", reset)
	}
}

// Someone holding a session and the password keeps changing it; an admin
// reset in between must not be undone by a change that was already running.
func TestPasswordChangeInFlightDoesNotUndoAReset(t *testing.T) {
	for run := 0; run < 3; run++ {
		ts := newServer(t, builtFrontend)
		admin := loggedIn(t, ts)
		temp := generatedPassword(t)
		var created store.CreatedUser
		admin.call("POST", "/api/users", map[string]any{"username": "ada", "password": temp, "treeRole": "editor"}, http.StatusCreated, &created)
		ada := signInAndChange(t, ts, "ada", temp)
		var stop atomic.Bool
		var last atomic.Value
		last.Store(ada.password)
		done := make(chan struct{})
		go func() {
			defer close(done)
			cur := ada.password
			for i := 0; !stop.Load(); i++ {
				next := fmt.Sprintf("attacker-pass-%d", i)
				if status, _ := ada.do("POST", "/api/account/password", map[string]string{"currentPassword": cur, "newPassword": next}); status != http.StatusNoContent {
					return
				}
				cur = next
				last.Store(cur)
			}
		}()
		time.Sleep(300 * time.Millisecond)
		admin.call("POST", fmt.Sprintf("/api/users/%d/password", created.User.ID), map[string]any{"link": true}, http.StatusOK, nil)
		stop.Store(true)
		<-done
		if status, _ := newClient(t, ts).do("POST", "/api/auth/login", map[string]string{"username": "ada", "password": last.Load().(string)}); status == http.StatusNoContent {
			t.Fatalf("run %d: the password changed during the reset still signs in", run)
		}
	}
}
