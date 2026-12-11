package api

import (
	"fmt"
	"net/http"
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
