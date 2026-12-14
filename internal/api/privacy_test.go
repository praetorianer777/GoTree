package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"slices"
	"strings"
	"testing"
)

type idOnly struct {
	ID int64 `json:"id"`
}

func mustID(t *testing.T, c *client, path string, body any) int64 {
	t.Helper()
	var o idOnly
	c.call("POST", path, body, http.StatusCreated, &o)
	return o.ID
}

func pngBytes(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// livingTree is a living couple with a child, and records about them that a
// token without the private flag must not read.
type livingTree struct {
	anna, bob, carl, fam, birth, src, story, media int64
}

func seedLivingTree(t *testing.T, c *client) livingTree {
	t.Helper()
	var f livingTree
	f.anna = mustID(t, c, "/api/persons", map[string]any{"givenNames": "Anna", "surname": "Living", "sex": "F", "notes": "SECRET-NOTE",
		"alternateNames": []map[string]any{{"type": "birth", "givenNames": "Anna", "surname": "Maidensecret"}}})
	f.bob = mustID(t, c, "/api/persons", map[string]any{"givenNames": "Bob", "surname": "Living", "sex": "M"})
	f.carl = mustID(t, c, "/api/persons", map[string]any{"givenNames": "Carl", "surname": "Living", "sex": "M"})
	f.birth = mustID(t, c, "/api/events", map[string]any{"personId": f.anna, "type": "BIRT", "date": "1 MAY 1990", "notes": "BIRTH-NOTE"})
	f.fam = mustID(t, c, "/api/families", map[string]any{"partner1Id": f.anna, "partner2Id": f.bob, "notes": "FAMILY-SECRET"})
	mustID(t, c, "/api/events", map[string]any{"familyId": f.fam, "type": "MARR", "date": "3 JUN 2015", "description": "MARR-SECRET"})
	f.src = mustID(t, c, "/api/sources", map[string]any{"title": "Civil register"})
	mustID(t, c, "/api/citations", map[string]any{"sourceId": f.src, "page": "p1", "text": "CITE-SECRET birth of Anna",
		"links": []map[string]any{{"entityType": "event", "entityId": f.birth}}})
	mustID(t, c, "/api/heirlooms", map[string]any{"name": "Ring", "kind": "jewellery", "currentLocation": "SAFE-LOCATION", "notes": "HEIR-NOTE",
		"custody": []map[string]any{{"personId": f.anna, "fromDate": "2015", "how": "gift", "notes": "CUSTODY-SECRET"}}})
	f.story = mustID(t, c, "/api/stories", map[string]any{"title": "About Anna", "text": "LIVING-STORY", "kind": "anecdote",
		"links": []map[string]any{{"entityType": "person", "entityId": f.anna}}})
	mustID(t, c, "/api/stories", map[string]any{"title": "Private diary", "text": "PRIVATE-STORY", "privacy": "private", "externalId": "secret-1"})
	status, body := c.upload("/api/media", "a.png", pngBytes(t))
	var m idOnly
	_ = json.Unmarshal(body, &m)
	if status != http.StatusCreated {
		t.Fatalf("upload: %d %s", status, body)
	}
	f.media = m.ID
	c.call("POST", fmt.Sprintf("/api/media/%d/regions", f.media), map[string]any{"personId": f.anna, "x": 0.1, "y": 0.1, "w": 0.2, "h": 0.2}, http.StatusCreated, nil)
	return f
}

func leaked(body []byte, needles ...string) []string {
	var hit []string
	for _, n := range needles {
		if bytes.Contains(body, []byte(n)) {
			hit = append(hit, n)
		}
	}
	return hit
}

// Issue #101: what a token without the private flag reads, also in the
// answers to its changes, keeps living people to their name and sex.
func TestTokenWithoutPrivateFlagReadsNoLivingDetails(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	f := seedLivingTree(t, c)
	tok := func(scopes ...string) func(method, path string, body any, headers ...string) (int, []byte) {
		return bearer(t, ts, createScopedToken(c, map[string]any{"name": strings.Join(scopes, ","), "scopes": scopes}).Token)
	}
	expect := func(name string, status int, body []byte, want int, needles ...string) {
		t.Helper()
		if status != want {
			t.Errorf("%s: status %d, want %d: %s", name, status, want, body)
		}
		if hit := leaked(body, needles...); len(hit) > 0 {
			t.Errorf("%s leaks %v: %s", name, hit, body)
		}
	}

	src := tok("sources:read")
	status, body := src("GET", fmt.Sprintf("/api/sources/%d", f.src), nil)
	expect("source", status, body, http.StatusOK, "CITE-SECRET", "BIRT|Anna")

	fw := tok("families:write")
	status, body = fw("PUT", fmt.Sprintf("/api/families/%d/children/%d", f.fam, f.carl), map[string]any{})
	expect("set child", status, body, http.StatusOK, "FAMILY-SECRET", "2015", "1990", "MARR-SECRET")
	status, body = fw("DELETE", fmt.Sprintf("/api/families/%d/children/%d", f.fam, f.carl), nil)
	expect("remove child", status, body, http.StatusOK, "FAMILY-SECRET", "2015", "1990", "MARR-SECRET")
	status, body = fw("POST", "/api/families", map[string]any{"partner1Id": f.anna, "notes": "NEW-FAMILY-NOTE"})
	expect("create family", status, body, http.StatusCreated, "1990", "NEW-FAMILY-NOTE")

	tw := tok("tree:write")
	status, body = tw("POST", fmt.Sprintf("/api/persons/%d/relatives", f.carl), map[string]any{"relation": "parent", "personId": f.anna})
	expect("add relative", status, body, http.StatusCreated, "SECRET-NOTE", "1990", "Maidensecret")

	pw := tok("persons:write")
	status, body = pw("POST", "/api/persons", map[string]any{"givenNames": "Dora", "notes": "DORA-NOTE"})
	expect("create living person", status, body, http.StatusCreated, "DORA-NOTE")

	mr := tok("media:read")
	status, body = mr("GET", fmt.Sprintf("/api/media/%d", f.media), nil)
	expect("face tag", status, body, http.StatusOK, "1990")
	if !bytes.Contains(body, []byte("Anna")) {
		t.Errorf("the face tag keeps the name: %s", body)
	}

	pr := tok("persons:read")
	status, body = pr("GET", "/api/persons?q=Maidensecret", nil)
	expect("search by another name", status, body, http.StatusOK, "Anna")
	status, body = pr("GET", "/api/persons?q=anna%20liv", nil)
	if status != http.StatusOK || !bytes.Contains(body, []byte(`"total":1`)) || leaked(body, "1990") != nil {
		t.Errorf("search by the name shown: %d %s", status, body)
	}

	var link struct{ Token string }
	c.call("POST", "/api/share-links", map[string]any{"label": "x", "scope": "tree", "privacy": "living_names"}, http.StatusCreated, &link)
	status, body = c.do("GET", "/api/share/"+link.Token+"/persons?q=Maidensecret", nil)
	expect("share link search by another name", status, body, http.StatusOK, "Anna")

	ex := tok("export:read")
	status, body = ex("GET", "/api/export/gedcom", nil)
	expect("export", status, body, http.StatusOK, "SAFE-LOCATION", "CUSTODY-SECRET", "HEIR-NOTE", "_HEIRLOOM",
		"CITE-SECRET", "1990", "SECRET-NOTE", "PRIVATE-STORY", "LIVING-STORY")
}

// A token that hides living people cannot change them either, and so
// cannot declare one dead to read the rest.
func TestTokenWithoutPrivateFlagCannotChangeLivingPeople(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	f := seedLivingTree(t, c)
	call := bearer(t, ts, createScopedToken(c, map[string]any{"name": "Writer",
		"scopes": []string{"persons:write", "events:write", "families:write", "media:read"}}).Token)

	refused := func(name string, status int, body []byte) {
		t.Helper()
		var e errorBody
		_ = json.Unmarshal(body, &e)
		if status != http.StatusForbidden || !slices.Equal(e.MissingScopes, []string{"private"}) {
			t.Errorf("%s: %d %s", name, status, body)
		}
	}
	anna := fmt.Sprintf("/api/persons/%d", f.anna)
	status, body := call("PUT", anna, map[string]any{"givenNames": "Anna", "surname": "Living", "sex": "F", "isLiving": false})
	refused("declare dead", status, body)
	status, body = call("POST", "/api/events", map[string]any{"personId": f.anna, "type": "DEAT"})
	refused("add a death", status, body)
	status, body = call("PUT", fmt.Sprintf("/api/events/%d", f.birth), map[string]any{"personId": f.anna, "type": "BIRT", "date": "1800"})
	refused("move the birth back", status, body)
	status, body = call("DELETE", fmt.Sprintf("/api/events/%d", f.birth), nil)
	refused("delete the birth", status, body)
	status, body = call("PUT", fmt.Sprintf("/api/families/%d", f.fam), map[string]any{"partner1Id": f.anna, "partner2Id": f.bob})
	refused("overwrite the family", status, body)
	status, body = call("DELETE", anna, nil)
	refused("delete", status, body)
	status, body = call("PUT", anna+"/portrait", map[string]any{"mediaId": f.media})
	refused("set the portrait", status, body)

	dead := mustID(t, c, "/api/persons", map[string]any{"givenNames": "Otto", "isLiving": false})
	status, body = call("POST", "/api/events", map[string]any{"personId": dead, "type": "DEAT", "date": "1950"})
	if status != http.StatusCreated {
		t.Errorf("an event of a deceased person: %d %s", status, body)
	}
	var moved idOnly
	_ = json.Unmarshal(body, &moved)
	status, body = call("PUT", fmt.Sprintf("/api/events/%d", moved.ID), map[string]any{"personId": f.anna, "type": "DEAT"})
	refused("move a death to a living person", status, body)

	_, body = call("GET", anna, nil)
	if hit := leaked(body, "SECRET-NOTE", "1990", "Maidensecret"); hit != nil {
		t.Errorf("Anna after the attempts: %v %s", hit, body)
	}
	var full struct{ Notes string }
	c.call("GET", anna, nil, http.StatusOK, &full)
	if full.Notes != "SECRET-NOTE" {
		t.Errorf("Anna was changed: %+v", full)
	}
}

func TestTokenWithoutPrivateFlagSeesNoStoriesAboutLivingPeople(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	f := seedLivingTree(t, c)
	tok := createScopedToken(c, map[string]any{"name": "Stories", "scopes": []string{"stories:write"}})
	call := bearer(t, ts, tok.Token)

	if status, body := call("GET", fmt.Sprintf("/api/stories/%d", f.story), nil); status != http.StatusNotFound {
		t.Errorf("story about a living person: %d %s", status, body)
	}
	if _, body := call("GET", "/api/stories", nil); bytes.Contains(body, []byte("About Anna")) {
		t.Errorf("story list: %s", body)
	}
	if status, _ := call("PUT", fmt.Sprintf("/api/stories/%d", f.story), map[string]any{"title": "Changed"}); status != http.StatusNotFound {
		t.Errorf("change a story about a living person: %d", status)
	}

	var own idOnly
	status, body := call("POST", "/api/stories", map[string]any{"title": "Mine", "links": []map[string]any{{"entityType": "person", "entityId": f.anna}}})
	_ = json.Unmarshal(body, &own)
	if status != http.StatusCreated {
		t.Fatalf("own story: %d %s", status, body)
	}
	if status, _ := call("GET", fmt.Sprintf("/api/stories/%d", own.ID), nil); status != http.StatusOK {
		t.Errorf("own story about a living person: %d", status)
	}
	if _, body := call("GET", "/api/stories", nil); !bytes.Contains(body, []byte("Mine")) {
		t.Errorf("own story missing from the list: %s", body)
	}

	for _, req := range []struct {
		method, path string
		body         any
	}{
		{"POST", "/api/stories", map[string]any{"title": "Clash", "externalId": "secret-1"}},
		{"PUT", "/api/stories/by-external/secret-1", map[string]any{"title": "Clash"}},
	} {
		status, body := call(req.method, req.path, req.body)
		var conflict map[string]any
		_ = json.Unmarshal(body, &conflict)
		if _, hasID := conflict["id"]; status != http.StatusConflict || hasID {
			t.Errorf("%s %s over a hidden private story: %d %s", req.method, req.path, status, body)
		}
	}
	status, body = c.do("POST", "/api/stories", map[string]any{"title": "Clash", "externalId": "secret-1"})
	if !bytes.Contains(body, []byte(`"id":`)) || status != http.StatusConflict {
		t.Errorf("the browser still learns the id: %d %s", status, body)
	}
}

// Uploading the same bytes again finds the existing medium; a token limited
// to its own content must not link someone else's medium that way.
func TestOwnContentTokenCannotLinkAnothersMediumByUploadingItAgain(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	f := seedLivingTree(t, c)
	tok := createScopedToken(c, map[string]any{"name": "app", "scopes": []string{"media:write", "stories:write", "persons:read"}, "ownContentOnly": true})
	call := bearer(t, ts, tok.Token)

	var story idOnly
	status, body := call("POST", "/api/stories", map[string]any{"title": "mine", "privacy": "private"})
	_ = json.Unmarshal(body, &story)
	if status != http.StatusCreated {
		t.Fatalf("story: %d %s", status, body)
	}
	status, body = uploadBearer(t, ts.URL, tok.Token, fmt.Sprintf("/api/media?entityType=story&entityId=%d", story.ID), "dup.png", pngBytes(t))
	if status != http.StatusForbidden {
		t.Errorf("link another's medium by uploading it again: %d %s", status, body)
	}
	status, body = uploadBearer(t, ts.URL, tok.Token, fmt.Sprintf("/api/media?voiceOf=%d", f.bob), "dup.png", pngBytes(t))
	if status != http.StatusForbidden {
		t.Errorf("record a voice on another's medium: %d %s", status, body)
	}
	if status, body := uploadBearer(t, ts.URL, tok.Token, "/api/media", "dup.png", pngBytes(t)); status != http.StatusOK {
		t.Errorf("upload again without a link: %d %s", status, body)
	}
	_, body = c.do("GET", fmt.Sprintf("/api/media/%d", f.media), nil)
	if bytes.Contains(body, []byte(`"story"`)) {
		t.Errorf("the medium was linked: %s", body)
	}
}
