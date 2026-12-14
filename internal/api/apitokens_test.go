package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/praetorianer777/gotree/internal/store"
)

// bearer returns a client without cookies that sends the token.
func bearer(t *testing.T, ts *httptest.Server, token string) func(method, path string, body any, headers ...string) (int, []byte) {
	t.Helper()
	c := &client{t: t, base: ts.URL, http: &http.Client{}}
	return func(method, path string, body any, headers ...string) (int, []byte) {
		t.Helper()
		return c.do(method, path, body, append([]string{"Authorization", "Bearer " + token}, headers...)...)
	}
}

// createToken makes a token that can do what the read and edit tokens
// before scopes could: "read" or "edit" everything, with private data.
func createToken(c *client, name, role string) store.APIToken {
	c.t.Helper()
	scopes := store.ReadAllScopes
	if role == "edit" {
		scopes = store.EditAllScopes
	}
	return createScopedToken(c, map[string]any{"name": name, "scopes": scopes, "private": true})
}

func createScopedToken(c *client, in map[string]any) store.APIToken {
	c.t.Helper()
	if _, ok := in["currentPassword"]; !ok {
		in["currentPassword"] = c.password
	}
	var tok store.APIToken
	c.call("POST", "/api/tokens", in, http.StatusCreated, &tok)
	if tok.Token == "" {
		c.t.Fatal("the token must be returned once on creation")
	}
	return tok
}

func TestBearerTokenRoles(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	read := bearer(t, ts, createToken(c, "Reader", "read").Token)
	edit := bearer(t, ts, createToken(c, "Writer", "edit").Token)

	if status, body := read("GET", "/api/persons", nil); status != http.StatusOK {
		t.Fatalf("read token GET: %d %s", status, body)
	}
	if status, _ := read("POST", "/api/persons", map[string]string{"givenNames": "X"}); status != http.StatusForbidden {
		t.Errorf("read token POST: status %d, want 403", status)
	}
	// A bearer request needs no cookie and is not subject to the
	// cross-origin check.
	status, body := edit("POST", "/api/persons", map[string]string{"givenNames": "Anna"},
		"Origin", "https://app.example", "Sec-Fetch-Site", "cross-site")
	if status != http.StatusCreated {
		t.Fatalf("edit token POST: %d %s", status, body)
	}
	var p struct{ ID int64 }
	_ = json.Unmarshal(body, &p)

	var name string
	if err := testServers[ts].Store.DB.QueryRow(
		`SELECT token_name FROM change_log WHERE entity_type = 'person' AND entity_id = ?`, p.ID).Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "Writer" {
		t.Errorf("change_log token_name %q, want Writer", name)
	}
}

func TestBadBearerTokensFail(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	db := testServers[ts].Store.DB

	expired := createToken(c, "Expired", "read")
	if _, err := db.Exec(`UPDATE api_tokens SET expires_at = '2000-01-01T00:00:00Z' WHERE id = ?`, expired.ID); err != nil {
		t.Fatal(err)
	}
	revoked := createToken(c, "Revoked", "read")
	c.call("DELETE", fmt.Sprintf("/api/tokens/%d", revoked.ID), nil, http.StatusNoContent, nil)

	for name, token := range map[string]string{
		"expired": expired.Token,
		"revoked": revoked.Token,
		"wrong":   store.APITokenPrefix + "nope",
		"empty":   "",
	} {
		status, _ := bearer(t, ts, token)("GET", "/api/persons", nil)
		if status != http.StatusUnauthorized {
			t.Errorf("%s token: status %d, want 401", name, status)
		}
	}
	// A bad bearer token does not fall back to the cookie.
	status, _ := c.do("GET", "/api/persons", nil, "Authorization", "Bearer nope")
	if status != http.StatusUnauthorized {
		t.Errorf("bad token with a cookie: status %d, want 401", status)
	}
}

func TestTokensCannotMintTokens(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	edit := bearer(t, ts, createToken(c, "Writer", "edit").Token)
	for _, tc := range []struct {
		method, path string
		body         any
	}{
		{"GET", "/api/tokens", nil},
		{"POST", "/api/tokens", map[string]any{"name": "more", "scopes": []string{"persons:write"}}},
		{"DELETE", "/api/tokens/1", nil},
	} {
		if status, _ := edit(tc.method, tc.path, tc.body); status != http.StatusForbidden {
			t.Errorf("%s %s with a token: status %d, want 403", tc.method, tc.path, status)
		}
	}
	var list []store.APIToken
	c.call("GET", "/api/tokens", nil, http.StatusOK, &list)
	if len(list) != 1 || list[0].RevokedAt != nil {
		t.Errorf("tokens after the attempts: %+v", list)
	}
}

func TestViewerCreatesOnlyReadTokens(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	if _, err := testServers[ts].Store.DB.Exec(`UPDATE tree_members SET role = 'viewer'`); err != nil {
		t.Fatal(err)
	}
	createToken(c, "Reader", "read")
	var errBody errorBody
	c.call("POST", "/api/tokens", map[string]any{"name": "Writer", "scopes": []string{"stories:write"}, "currentPassword": testPassword}, http.StatusUnprocessableEntity, &errBody)
	if errBody.Fields["scopes"] == "" {
		t.Errorf("errors %+v", errBody)
	}
}

func TestBearerThrottle(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	good := createToken(c, "Good", "read").Token
	bad := bearer(t, ts, store.APITokenPrefix+"guess")
	for range 10 {
		if status, _ := bad("GET", "/api/persons", nil); status != http.StatusUnauthorized {
			t.Fatalf("status %d, want 401", status)
		}
	}
	if status, _ := bearer(t, ts, good)("GET", "/api/persons", nil); status != http.StatusTooManyRequests {
		t.Errorf("throttled address: status %d, want 429", status)
	}
	// Logins have their own budget.
	newClient(t, ts).call("POST", "/api/auth/login", map[string]string{"username": "admin", "password": testPassword}, http.StatusNoContent, nil)
	c.call("GET", "/api/persons", nil, http.StatusOK, nil)
}

func TestOpenAPIIsServed(t *testing.T) {
	ts := newServer(t, builtFrontend)
	resp, body := get(t, ts.URL+"/api/openapi.json")
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("status %d, Content-Type %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	var doc struct {
		OpenAPI    string         `json:"openapi"`
		Paths      map[string]any `json:"paths"`
		Components struct {
			SecuritySchemes map[string]any `json:"securitySchemes"`
		} `json:"components"`
	}
	if err := json.Unmarshal([]byte(body), &doc); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(doc.OpenAPI, "3.") || doc.Paths["/api/tokens"] == nil || doc.Paths["/api/persons"] == nil {
		t.Errorf("openapi %q, %d paths", doc.OpenAPI, len(doc.Paths))
	}
	if doc.Components.SecuritySchemes["bearerAuth"] == nil {
		t.Error("bearer auth is not described")
	}
}

func TestTokensCannotDownloadTheBackup(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	for _, role := range []string{"read", "edit"} {
		status, body := bearer(t, ts, createToken(c, "Admin "+role, role).Token)("GET", "/api/backup", nil)
		if status != http.StatusForbidden {
			t.Errorf("admin %s token: status %d, want 403: %s", role, status, body)
		}
	}
	if status, _ := c.do("GET", "/api/backup", nil); status != http.StatusOK {
		t.Errorf("admin session: status %d, want 200", status)
	}
}
