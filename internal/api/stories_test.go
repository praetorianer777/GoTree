package api

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/praetorianer777/gotree/internal/store"
)

func TestStoryEndpoints(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	var anna store.Person
	c.call("POST", "/api/persons", map[string]any{"givenNames": "Anna"}, http.StatusCreated, &anna)
	c.call("POST", "/api/events", map[string]any{"personId": anna.ID, "type": "DEAT", "date": "1 MAR 1950"}, http.StatusCreated, nil)

	body := map[string]any{
		"title": "The flood", "text": "Water everywhere.", "date": "1 MAR 1930", "placeId": nil, "kind": "memory", "mood": "negative",
		"authorId": anna.ID, "privacy": "family", "links": []map[string]any{{"entityType": "person", "entityId": anna.ID}},
	}
	var st store.Story
	c.call("POST", "/api/stories", body, http.StatusCreated, &st)
	body["title"], body["privacy"] = "Diary", "private"
	var private store.Story
	c.call("POST", "/api/stories", body, http.StatusCreated, &private)

	var list []store.StoryRef
	c.call("GET", fmt.Sprintf("/api/stories?person=%d&mood=negative&year=1930&q=water", anna.ID), nil, http.StatusOK, &list)
	if len(list) != 2 {
		t.Errorf("list: %+v", list)
	}
	if status, out := c.upload(fmt.Sprintf("/api/media?entityType=story&entityId=%d", st.ID), "flood.jpg", jpegBytes(t, 20, 20)); status != http.StatusCreated {
		t.Fatalf("upload: %d %s", status, out)
	}

	var link store.ShareLink
	c.call("POST", "/api/share-links", map[string]any{"label": "x", "scope": "tree", "privacy": "deceased", "expiresOn": ""}, http.StatusCreated, &link)
	visitor := newClient(t, ts)
	base := "/api/share/" + link.Token
	visitor.call("GET", fmt.Sprintf("%s/persons/%d/stories", base, anna.ID), nil, http.StatusOK, &list)
	if len(list) != 1 || list[0].ID != st.ID {
		t.Errorf("shared stories: %+v", list)
	}
	visitor.call("GET", fmt.Sprintf("%s/stories/%d", base, st.ID), nil, http.StatusOK, nil)
	visitor.call("GET", fmt.Sprintf("%s/stories/%d", base, private.ID), nil, http.StatusNotFound, nil)

	if _, err := testServers[ts].Store.DB.Exec(`UPDATE tree_members SET role = 'viewer'`); err != nil {
		t.Fatal(err)
	}
	c.call("GET", fmt.Sprintf("/api/stories/%d", private.ID), nil, http.StatusNotFound, nil)
	c.call("GET", fmt.Sprintf("/api/stories/%d", st.ID), nil, http.StatusOK, nil)
	c.call("PUT", fmt.Sprintf("/api/stories/%d", st.ID), body, http.StatusForbidden, nil)
}

func TestStoryExternalIDEndpoints(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	story := func(title string) map[string]any {
		return map[string]any{"title": title, "kind": "diary", "privacy": "family", "links": []any{}}
	}

	var created, again, replaced store.Story
	c.call("PUT", "/api/stories/by-external/entry-1", story("Moving day"), http.StatusCreated, &created)
	if created.ExternalID == nil || *created.ExternalID != "entry-1" {
		t.Fatalf("created: %+v", created)
	}
	c.call("PUT", "/api/stories/by-external/entry-1", story("Moving day"), http.StatusOK, &again)
	c.call("PUT", "/api/stories/by-external/entry-1", story("Moving day, corrected"), http.StatusOK, &replaced)
	if again.ID != created.ID || replaced.ID != created.ID || replaced.Title != "Moving day, corrected" {
		t.Errorf("repeat %+v, replace %+v", again, replaced)
	}
	var list []store.StoryRef
	c.call("GET", "/api/stories", nil, http.StatusOK, &list)
	if len(list) != 1 {
		t.Errorf("%d stories after three puts, want 1", len(list))
	}

	dup := story("Duplicate")
	dup["externalId"] = "entry-1"
	var conflict struct {
		Error string `json:"error"`
		ID    int64  `json:"id"`
	}
	c.call("POST", "/api/stories", dup, http.StatusConflict, &conflict)
	if conflict.ID != created.ID {
		t.Errorf("409 body %+v, want id %d", conflict, created.ID)
	}

	// The web app sends no externalId; an edit there must not remove it.
	var edited store.Story
	c.call("PUT", fmt.Sprintf("/api/stories/%d", created.ID), story("Edited"), http.StatusOK, &edited)
	if edited.ExternalID == nil || *edited.ExternalID != "entry-1" {
		t.Errorf("after a browser edit: %+v", edited.ExternalID)
	}

	var got store.Story
	c.call("GET", "/api/stories/by-external/entry-1", nil, http.StatusOK, &got)
	if got.ID != created.ID {
		t.Errorf("lookup: %+v", got)
	}
	c.call("GET", "/api/stories?externalId=entry-1", nil, http.StatusOK, &list)
	if len(list) != 1 || list[0].ExternalID == nil || *list[0].ExternalID != "entry-1" {
		t.Errorf("list filter: %+v", list)
	}
	c.call("GET", "/api/stories/by-external/nope", nil, http.StatusNotFound, nil)
	c.call("DELETE", "/api/stories/by-external/entry-1", nil, http.StatusNoContent, nil)
	c.call("GET", fmt.Sprintf("/api/stories/%d", created.ID), nil, http.StatusNotFound, nil)
	c.call("DELETE", "/api/stories/by-external/entry-1", nil, http.StatusNotFound, nil)

	mismatch := story("x")
	mismatch["externalId"] = "other"
	c.call("PUT", "/api/stories/by-external/entry-2", mismatch, http.StatusUnprocessableEntity, nil)
	c.call("PUT", "/api/stories/by-external/%20lead", story("x"), http.StatusUnprocessableEntity, nil)
}

func TestStoryExternalIDEscaping(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	for escaped, want := range map[string]string{
		"a%20b":            "a b",
		"diary%2F2026%2F1": "diary/2026/1",
		"100%25":           "100%",
		"a%2Fb%20c%25":     "a/b c%",
		"%C3%BCber":        "über",
		"x+y":              "x+y",
	} {
		var st store.Story
		c.call("PUT", "/api/stories/by-external/"+escaped, map[string]any{"title": want}, http.StatusCreated, &st)
		if st.ExternalID == nil || *st.ExternalID != want {
			t.Errorf("%s: externalId %v, want %q", escaped, st.ExternalID, want)
		}
		c.call("GET", "/api/stories/by-external/"+escaped, nil, http.StatusOK, &st)
		var list []store.StoryRef
		c.call("GET", "/api/stories?externalId="+url.QueryEscape(want), nil, http.StatusOK, &list)
		if len(list) != 1 || list[0].ID != st.ID {
			t.Errorf("%s: list %+v", escaped, list)
		}
	}
	// An unescaped slash is a different path.
	c.call("GET", "/api/stories/by-external/diary/2026/1", nil, http.StatusNotFound, nil)
}

func TestStoryExternalIDWithTokens(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	read := bearer(t, ts, createToken(c, "Reader", "read").Token)
	edit := bearer(t, ts, createToken(c, "Diary app", "edit").Token)
	body := map[string]any{"title": "From the app", "privacy": "family"}

	if status, out := edit("PUT", "/api/stories/by-external/app-1", body); status != http.StatusCreated {
		t.Fatalf("edit token put: %d %s", status, out)
	}
	if status, out := edit("PUT", "/api/stories/by-external/app-1", body); status != http.StatusOK {
		t.Fatalf("edit token put again: %d %s", status, out)
	}
	if status, _ := read("GET", "/api/stories/by-external/app-1", nil); status != http.StatusOK {
		t.Errorf("read token get: %d", status)
	}
	for _, method := range []string{"PUT", "DELETE"} {
		if status, _ := read(method, "/api/stories/by-external/app-1", body); status != http.StatusForbidden {
			t.Errorf("read token %s: %d, want 403", method, status)
		}
	}
	private := map[string]any{"title": "Private", "privacy": "private"}
	if status, _ := edit("PUT", "/api/stories/by-external/app-2", private); status != http.StatusCreated {
		t.Fatalf("private put: %d", status)
	}
	if status, _ := read("GET", "/api/stories/by-external/app-2", nil); status != http.StatusNotFound {
		t.Errorf("read token sees a private story: %d", status)
	}

	var name string
	if err := testServers[ts].Store.DB.QueryRow(
		`SELECT token_name FROM change_log WHERE entity_type = 'story' ORDER BY id LIMIT 1`).Scan(&name); err != nil || name != "Diary app" {
		t.Errorf("change log token %q %v", name, err)
	}
	if status, _ := edit("DELETE", "/api/stories/by-external/app-1", nil); status != http.StatusNoContent {
		t.Errorf("edit token delete: %d", status)
	}
}

func TestSharedStoryHidesExternalID(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	var st store.Story
	c.call("PUT", "/api/stories/by-external/app-1", map[string]any{"title": "Shared"}, http.StatusCreated, &st)
	var link store.ShareLink
	c.call("POST", "/api/share-links", map[string]any{"label": "x", "scope": "tree", "privacy": "deceased", "expiresOn": ""}, http.StatusCreated, &link)
	status, raw := newClient(t, ts).do("GET", fmt.Sprintf("/api/share/%s/stories/%d", link.Token, st.ID), nil)
	if status != http.StatusOK || strings.Contains(string(raw), "app-1") {
		t.Errorf("shared story %d: %s", status, raw)
	}
}
