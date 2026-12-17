package api

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/praetorianer777/gotree/internal/store"
)

func TestShareEndpoints(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)

	var anna store.Person
	c.call("POST", "/api/persons", map[string]any{"givenNames": "Anna"}, http.StatusCreated, &anna)
	c.call("POST", "/api/events", map[string]any{"personId": anna.ID, "type": "DEAT", "date": "1 MAR 1950"}, http.StatusCreated, nil)
	var link store.ShareLink
	c.call("POST", "/api/share-links", map[string]any{"label": "Cousins", "scope": "tree", "privacy": "deceased", "expiresOn": ""}, http.StatusCreated, &link)
	if link.Token == "" {
		t.Fatal("no token")
	}

	// A visitor has no session; the token is enough.
	visitor := newClient(t, ts)
	base := "/api/share/" + link.Token
	var info store.ShareInfo
	visitor.call("GET", base, nil, http.StatusOK, &info)
	if info.Label != "Cousins" || info.StartID == nil || *info.StartID != anna.ID {
		t.Errorf("info: %+v", info)
	}
	var list store.PersonList
	visitor.call("GET", base+"/persons?q=ann", nil, http.StatusOK, &list)
	if list.Total != 1 {
		t.Errorf("persons: %+v", list)
	}
	visitor.call("GET", fmt.Sprintf("%s/persons/%d", base, anna.ID), nil, http.StatusOK, nil)
	visitor.call("GET", fmt.Sprintf("%s/tree/%d?up=2", base, anna.ID), nil, http.StatusOK, nil)
	var day store.DayReport
	visitor.call("GET", base+"/onthisday?month=3&day=1", nil, http.StatusOK, &day)
	if len(day.Events) != 1 {
		t.Errorf("on this day: %+v", day)
	}
	visitor.call("POST", base+"/persons", map[string]any{"givenNames": "X"}, http.StatusMethodNotAllowed, nil)
	visitor.call("GET", "/api/share/wrong-token", nil, http.StatusNotFound, nil)
	visitor.call("GET", "/api/persons", nil, http.StatusUnauthorized, nil)
	resp, _ := get(t, ts.URL+base)
	if resp.Header.Get("X-Robots-Tag") == "" {
		t.Error("share responses are not to be indexed")
	}

	var links []store.ShareLink
	c.call("GET", "/api/share-links", nil, http.StatusOK, &links)
	if len(links) != 1 || links[0].Token != "" {
		t.Errorf("links: %+v", links)
	}
	c.call("GET", "/api/onthisday?month=3&day=1", nil, http.StatusOK, &day)
	c.call("DELETE", fmt.Sprintf("/api/share-links/%d", link.ID), nil, http.StatusNoContent, nil)
	visitor.call("GET", base, nil, http.StatusNotFound, nil)

	srv := testServers[ts]
	if _, err := srv.Store.DB.Exec(`UPDATE tree_members SET role = 'editor'`); err != nil {
		t.Fatal(err)
	}
	c.call("GET", "/api/share-links", nil, http.StatusForbidden, nil)
	c.call("POST", "/api/share-links", map[string]any{"label": "x", "scope": "tree", "privacy": "deceased", "expiresOn": ""}, http.StatusForbidden, nil)
}

// A link limited to one branch shows only stories about someone in it; a
// story about nobody could be about any branch.
func TestBranchShareLinkHidesStoriesAboutNobody(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	root := mustID(t, c, "/api/persons", map[string]any{"givenNames": "Root", "isLiving": false})
	unlinked := mustID(t, c, "/api/stories", map[string]any{"title": "About nobody", "text": "the other branch", "date": "3 MAR 1950", "privacy": "family"})
	linked := mustID(t, c, "/api/stories", map[string]any{"title": "About root", "text": "x", "date": "3 MAR 1951", "privacy": "family",
		"links": []map[string]any{{"entityType": "person", "entityId": root}}})

	var branch, whole struct{ Token string }
	c.call("POST", "/api/share-links", map[string]any{"label": "Branch", "scope": "descendants", "rootPersonId": root, "privacy": "deceased"}, http.StatusCreated, &branch)
	c.call("POST", "/api/share-links", map[string]any{"label": "Whole", "scope": "tree", "privacy": "deceased"}, http.StatusCreated, &whole)
	visitor := newClient(t, ts)
	for _, tc := range []struct {
		token   string
		story   int64
		status  int
		stories int
	}{
		{branch.Token, unlinked, http.StatusNotFound, 1},
		{branch.Token, linked, http.StatusOK, 1},
		{whole.Token, unlinked, http.StatusOK, 2},
	} {
		visitor.call("GET", fmt.Sprintf("/api/share/%s/stories/%d", tc.token, tc.story), nil, tc.status, nil)
		var day store.DayReport
		visitor.call("GET", fmt.Sprintf("/api/share/%s/onthisday?month=3&day=3", tc.token), nil, http.StatusOK, &day)
		if len(day.Stories) != tc.stories {
			t.Errorf("on this day: %+v, want %d stories", day.Stories, tc.stories)
		}
	}
}
