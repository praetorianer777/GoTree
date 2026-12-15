package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/praetorianer777/gotree/docs"
	"github.com/praetorianer777/gotree/internal/store"
)

// publicRoute matches the routes that need no session at all.
var publicRoute = regexp.MustCompile(`^/api/(health|openapi\.json|auth/.*|share/\{token\}.*)$`)

const browserOnly = "API tokens cannot do this; sign in"

// routeAccess is what a token without any scope learns about each route a
// session can reach: the scopes (and "private") it misses, or that only a
// browser session may use the route.
func routeAccess(t *testing.T) map[string][]string {
	t.Helper()
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	srv := testServers[ts]
	tok := createToken(c, "Nothing", "read")
	if _, err := srv.Store.DB.Exec(`UPDATE api_tokens SET scopes = '', private = 0 WHERE id = ?`, tok.ID); err != nil {
		t.Fatal(err)
	}
	call := bearer(t, ts, tok.Token)
	params := strings.NewReplacer("{token}", "x", "{externalId}", "x", "{type}", "person", "{file}", "x")
	anyParam := regexp.MustCompile(`\{[^}]+\}`)

	out := map[string][]string{}
	err := chi.Walk(srv.Handler().(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		route = strings.TrimSuffix(strings.ReplaceAll(route, "/*/", "/"), "/")
		if !strings.HasPrefix(route, "/api/") || publicRoute.MatchString(route) {
			return nil
		}
		key := method + " " + route
		path := anyParam.ReplaceAllString(params.Replace(route), "1")
		status, body := call(method, path, nil)
		var e errorBody
		_ = json.Unmarshal(body, &e)
		switch {
		case status == http.StatusForbidden && e.Error == browserOnly:
			out[key] = nil
		case status == http.StatusForbidden && len(e.MissingScopes) > 0:
			out[key] = e.MissingScopes
		default:
			t.Errorf("%s: a token without scopes got %d %s; declare the scopes it needs (see access)", key, status, body)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Every route a token can reach declares the scopes it needs, write routes
// need a write scope, and the OpenAPI document says the same.
func TestEveryTokenRouteDeclaresScopes(t *testing.T) {
	routes := routeAccess(t)
	if len(routes) < 100 {
		t.Fatalf("only %d routes walked", len(routes))
	}
	var doc struct {
		Paths map[string]map[string]struct {
			Security        []map[string][]string `json:"security"`
			RequiresPrivate bool                  `json:"x-requires-private"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(docs.OpenAPI, &doc); err != nil {
		t.Fatal(err)
	}
	for key, missing := range routes {
		method, route, _ := strings.Cut(key, " ")
		var scopes []string
		private := false
		for _, m := range missing {
			if m == privateScope {
				private = true
				continue
			}
			if !store.Scope(m).Valid() {
				t.Errorf("%s needs the unknown scope %q", key, m)
			}
			scopes = append(scopes, m)
		}
		if missing != nil && method != http.MethodGet && !slices.ContainsFunc(scopes, func(s string) bool { return store.Scope(s).Write() }) {
			t.Errorf("%s changes data but needs no write scope: %v", key, scopes)
		}

		op, ok := doc.Paths[route][strings.ToLower(method)]
		if !ok {
			t.Errorf("%s is not in docs/openapi.json", key)
			continue
		}
		want := []map[string][]string{{"bearerAuth": scopes}, {"cookieAuth": {}}}
		if missing == nil {
			want = []map[string][]string{{"cookieAuth": {}}}
		}
		if fmt.Sprint(op.Security) != fmt.Sprint(want) || op.RequiresPrivate != private {
			t.Errorf("%s: openapi security %v, x-requires-private %v; want %v, %v", key, op.Security, op.RequiresPrivate, want, private)
		}
	}
}

func TestMissingScopesAreNamed(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	tok := createScopedToken(c, map[string]any{"name": "Stories", "scopes": []string{"stories:read"}})
	resp, body := doBearer(t, ts.URL, tok.Token, "POST", "/api/persons", `{"givenNames":"Anna"}`)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status %d", resp.StatusCode)
	}
	if h := resp.Header.Get("WWW-Authenticate"); h != `Bearer error="insufficient_scope", scope="persons:write"` {
		t.Errorf("WWW-Authenticate %q", h)
	}
	var e errorBody
	_ = json.Unmarshal(body, &e)
	if !slices.Equal(e.MissingScopes, []string{"persons:write"}) || !strings.Contains(e.Error, "persons:write") {
		t.Errorf("body %s", body)
	}
	resp, body = doBearer(t, ts.URL, tok.Token, "GET", "/api/research/tasks", "")
	_ = json.Unmarshal(body, &e)
	if resp.StatusCode != http.StatusForbidden || !slices.Equal(e.MissingScopes, []string{"research:read", "private"}) {
		t.Errorf("research without scope and flag: %d %s", resp.StatusCode, body)
	}
	if resp, _ := doBearer(t, ts.URL, tok.Token, "GET", "/api/stories", ""); resp.StatusCode != http.StatusOK {
		t.Errorf("stories:read lists stories: %d", resp.StatusCode)
	}
}

func TestWriteScopesFollowTheUsersRole(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	tok := createScopedToken(c, map[string]any{"name": "Writer", "scopes": []string{"persons:write"}})
	if _, err := testServers[ts].Store.DB.Exec(`UPDATE tree_members SET role = 'viewer'`); err != nil {
		t.Fatal(err)
	}
	resp, body := doBearer(t, ts.URL, tok.Token, "POST", "/api/persons", `{"givenNames":"Anna"}`)
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(string(body), "persons:write") {
		t.Errorf("write scope of a viewer: %d %s", resp.StatusCode, body)
	}
	if resp, _ := doBearer(t, ts.URL, tok.Token, "GET", "/api/persons", ""); resp.StatusCode != http.StatusOK {
		t.Errorf("a write scope still reads: %d", resp.StatusCode)
	}
}

// companionScopes are the scopes of the companion app preset in
// web/src/settings/tokenScopes.ts.
var companionScopes = []string{"stories:write", "media:write", "persons:read", "tree:read"}

// The companion app of the issue: it sends stories and recordings, reads
// people, sees nothing private and changes nothing it did not send.
func TestCompanionAppToken(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	tok := createScopedToken(c, map[string]any{
		"name": "Voice diary", "scopes": companionScopes, "ownContentOnly": true,
	})
	if tok.Private || !tok.OwnContentOnly || len(tok.Scopes) != len(companionScopes) {
		t.Fatalf("token %+v", tok)
	}
	app := func(method, path, body string) (int, []byte) {
		resp, out := doBearer(t, ts.URL, tok.Token, method, path, body)
		return resp.StatusCode, out
	}

	var lena store.Person
	c.call("POST", "/api/persons", map[string]any{"givenNames": "Lena", "notes": "private address"}, http.StatusCreated, &lena)
	c.call("POST", "/api/events", map[string]any{"personId": lena.ID, "type": "BIRT", "date": "12 MAR 1990"}, http.StatusCreated, nil)
	var family, secret store.Story
	c.call("POST", "/api/stories", map[string]any{"title": "Family story"}, http.StatusCreated, &family)
	c.call("POST", "/api/stories", map[string]any{"title": "Secret", "privacy": "private"}, http.StatusCreated, &secret)

	status, body := app("GET", fmt.Sprintf("/api/persons/%d", lena.ID), "")
	var d store.PersonDetail
	_ = json.Unmarshal(body, &d)
	if status != http.StatusOK || d.GivenNames != "Lena" || d.Notes != "" || len(d.Events) != 0 {
		t.Errorf("living person without the private flag: %d %s", status, body)
	}
	status, body = app("GET", "/api/persons", "")
	if status != http.StatusOK || strings.Contains(string(body), "1990") {
		t.Errorf("person list shows a living person's birth: %s", body)
	}
	if status, _ := app("GET", fmt.Sprintf("/api/stories/%d", secret.ID), ""); status != http.StatusNotFound {
		t.Errorf("private story: %d", status)
	}

	status, body = app("PUT", "/api/stories/by-external/diary-1", `{"title":"Day one","privacy":"private","links":[{"entityType":"person","entityId":`+fmt.Sprint(lena.ID)+`}]}`)
	var mine store.Story
	_ = json.Unmarshal(body, &mine)
	if status != http.StatusCreated || strings.Contains(string(body), "1990") {
		t.Fatalf("send story: %d %s", status, body)
	}
	if status, body := app("PUT", "/api/stories/by-external/diary-1", `{"title":"Day one, again","privacy":"private"}`); status != http.StatusOK {
		t.Errorf("send own private story again: %d %s", status, body)
	}
	if status, body := app("PUT", fmt.Sprintf("/api/stories/%d", family.ID), `{"title":"Hijacked"}`); status != http.StatusForbidden {
		t.Errorf("change another's story: %d %s", status, body)
	}
	if status, _ := app("DELETE", fmt.Sprintf("/api/stories/%d", family.ID), ""); status != http.StatusForbidden {
		t.Errorf("delete another's story: %d", status)
	}
	if status, _ := app("POST", "/api/persons", `{"givenNames":"X"}`); status != http.StatusForbidden {
		t.Errorf("create a person: %d", status)
	}

	status, body = uploadBearer(t, ts.URL, tok.Token, fmt.Sprintf("/api/media?entityType=story&entityId=%d", mine.ID), "day1.jpg", jpegBytes(t, 20, 20))
	var rec store.Media
	_ = json.Unmarshal(body, &rec)
	if status != http.StatusCreated {
		t.Fatalf("upload to own story: %d %s", status, body)
	}
	if status, _ := uploadBearer(t, ts.URL, tok.Token, fmt.Sprintf("/api/media?entityType=story&entityId=%d", family.ID), "x.jpg", jpegBytes(t, 21, 21)); status != http.StatusForbidden {
		t.Errorf("upload to another's story: %d", status)
	}
	if status, body := app("PUT", fmt.Sprintf("/api/media/%d", rec.ID), `{"title":"Day one","transcript":"Hello"}`); status != http.StatusOK {
		t.Errorf("update own medium: %d %s", status, body)
	}
	status, body = c.upload("/api/media", "theirs.jpg", jpegBytes(t, 30, 30))
	var theirs store.Media
	_ = json.Unmarshal(body, &theirs)
	if status, _ := app("DELETE", fmt.Sprintf("/api/media/%d", theirs.ID), ""); status != http.StatusForbidden {
		t.Errorf("delete another's medium: %d", status)
	}
	if status, _ := app("DELETE", "/api/stories/by-external/diary-1", ""); status != http.StatusNoContent {
		t.Errorf("delete own story: %d", status)
	}
}

// Issue #121: Tagebuch, with the companion app preset, finds out who
// "grandma" and "my wife" are from the relatives of the account's person,
// and sends an entry about them, without learning more of the living than
// their names.
func TestCompanionAppPresetResolvesRelatives(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	tok := createScopedToken(c, map[string]any{"name": "Tagebuch", "scopes": companionScopes, "ownContentOnly": true})
	app := bearer(t, ts, tok.Token)

	relative := func(of int64, relation, given, sex string) int64 {
		t.Helper()
		var r store.RelativeResult
		c.call("POST", fmt.Sprintf("/api/persons/%d/relatives", of), map[string]any{
			"relation": relation, "person": map[string]any{"givenNames": given, "surname": "Living", "sex": sex, "notes": given + "-NOTE"},
		}, http.StatusCreated, &r)
		c.call("POST", "/api/events", map[string]any{"personId": r.Person.ID, "type": "BIRT", "date": "1 MAY 19" + fmt.Sprint(40+r.Person.ID),
			"description": given + "-PLACE"}, http.StatusCreated, nil)
		return r.Person.ID
	}
	me := mustID(t, c, "/api/persons", map[string]any{"givenNames": "Me", "surname": "Living", "sex": "M", "notes": "ME-NOTE"})
	mother := relative(me, "parent", "Mother", "F")
	grandma := relative(mother, "parent", "Grandma", "F")
	wife := relative(me, "partner", "Wife", "F")
	sister := relative(me, "sibling", "Sister", "F")
	secrets := []string{"-NOTE", "-PLACE", "MAY 19", `"birthDate":"1`}

	expect := func(name string, status int, body []byte, want int) {
		t.Helper()
		if status != want {
			t.Errorf("%s: status %d, want %d: %s", name, status, want, body)
		}
		if hit := leaked(body, secrets...); len(hit) > 0 {
			t.Errorf("%s leaks %v: %s", name, hit, body)
		}
	}

	status, body := app("GET", "/api/persons?q=Living", nil)
	expect("persons", status, body, http.StatusOK)
	status, body = app("GET", fmt.Sprintf("/api/persons/%d", me), nil)
	expect("person", status, body, http.StatusOK)

	status, body = app("GET", fmt.Sprintf("/api/tree/%d?up=4&down=2&siblings=1", me), nil)
	expect("tree", status, body, http.StatusOK)
	var tree store.TreeGraph
	_ = json.Unmarshal(body, &tree)
	for _, id := range []int64{me, mother, grandma, wife, sister} {
		if p, ok := tree.Persons[id]; !ok || p.GivenNames == "" || p.Sex != "F" && id != me {
			t.Errorf("tree lacks person %d with name and sex: %+v", id, p)
		}
	}

	relPath := fmt.Sprintf("/api/relationship?a=%d&b=%d", me, grandma)
	if _, body := c.do("GET", relPath, nil); leaked(body, "MAY 19") == nil {
		t.Fatalf("the browser should see Grandma's birth, or the checks below prove nothing: %s", body)
	}
	status, body = app("GET", relPath, nil)
	expect("relationship to grandma", status, body, http.StatusOK)
	var rel store.RelationshipReport
	_ = json.Unmarshal(body, &rel)
	if rel.Kind != "blood" || rel.Kinship == nil || rel.Kinship.Up != 2 || rel.Kinship.Down != 0 ||
		!slices.Equal(rel.Kinship.Path, []int64{me, mother, grandma}) ||
		rel.Persons[grandma].GivenNames != "Grandma" || rel.Persons[grandma].Sex != "F" {
		t.Errorf("relationship to grandma: %s", body)
	}
	status, body = app("GET", fmt.Sprintf("/api/relationship?a=%d&b=%d", me, wife), nil)
	expect("relationship to wife", status, body, http.StatusOK)
	_ = json.Unmarshal(body, &rel)
	if rel.Kind != "spouse" || rel.Persons[wife].GivenNames != "Wife" {
		t.Errorf("relationship to wife: %s", body)
	}

	status, body = app("PUT", "/api/stories/by-external/entry-1", map[string]any{"title": "Visit at Grandma's", "privacy": "private",
		"links": []map[string]any{{"entityType": "person", "entityId": grandma}, {"entityType": "person", "entityId": wife}}})
	expect("story", status, body, http.StatusCreated)
	var story idOnly
	_ = json.Unmarshal(body, &story)
	status, body = uploadBearer(t, ts.URL, tok.Token, fmt.Sprintf("/api/media?entityType=story&entityId=%d", story.ID), "entry-1.jpg", jpegBytes(t, 20, 20))
	expect("upload", status, body, http.StatusCreated)
	var rec idOnly
	_ = json.Unmarshal(body, &rec)
	status, body = app("PUT", fmt.Sprintf("/api/media/%d", rec.ID), map[string]any{"title": "Entry 1", "transcript": "We visited Grandma."})
	expect("update recording", status, body, http.StatusOK)
	status, body = app("GET", "/api/stories/by-external/entry-1", nil)
	expect("read the entry back", status, body, http.StatusOK)

	for _, check := range []string{"/api/checks", "/api/missing", "/api/map"} {
		if status, _ := app("GET", check, nil); status != http.StatusForbidden {
			t.Errorf("%s without the private flag: %d", check, status)
		}
	}
}

func doBearer(t *testing.T, base, token, method, path, body string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, base+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp, out
}

func uploadBearer(t *testing.T, base, token, path, name string, data []byte) (int, []byte) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("file", name)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write(data)
	mw.Close()
	req, _ := http.NewRequest("POST", base+path, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, out
}
