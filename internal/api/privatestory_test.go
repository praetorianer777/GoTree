package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"strings"
	"testing"
)

func distinctPNG(t *testing.T, v uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 5, 5))
	img.Set(0, 0, color.RGBA{v, v, v, 255})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// Issue #140: unlinking a private story's photo would make it readable to
// everyone.
func TestTokenWithoutPrivateFlagCannotUnlinkPrivateStoryMedia(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	priv := mustID(t, c, "/api/stories", map[string]any{"title": "Private diary", "text": "PRIVATE", "privacy": "private"})
	status, body := c.upload(fmt.Sprintf("/api/media?entityType=story&entityId=%d", priv), "secret.png", distinctPNG(t, 7))
	if status != http.StatusCreated {
		t.Fatalf("upload %d %s", status, body)
	}
	var m idOnly
	_ = json.Unmarshal(body, &m)

	tok := bearer(t, ts, createScopedToken(c, map[string]any{"name": "mw", "scopes": []string{"media:write"}}).Token)
	if st, b := tok("DELETE", fmt.Sprintf("/api/media/%d/links/story/%d", m.ID, priv), nil); st != http.StatusNotFound {
		t.Errorf("unlink from a private story: %d %s", st, b)
	}
	if st, _ := tok("GET", fmt.Sprintf("/api/media/%d/file", m.ID), nil); st != http.StatusNotFound {
		t.Errorf("the private story's photo is readable: %d", st)
	}
	var got struct {
		Links []struct{ EntityType string } `json:"links"`
	}
	c.call("GET", fmt.Sprintf("/api/media/%d", m.ID), nil, http.StatusOK, &got)
	if len(got.Links) != 1 {
		t.Errorf("the private story lost its photo: %+v", got.Links)
	}
}

// Issue #140: link labels name only what the token may see.
func TestMediaLinksHideStoriesAndHeirloomsFromTokens(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	f := seedLivingTree(t, c)
	priv := mustID(t, c, "/api/stories", map[string]any{"title": "PRIVATE-TITLE-XYZ", "text": "x", "privacy": "private"})
	heirloom := mustID(t, c, "/api/heirlooms", map[string]any{"name": "HEIRLOOM-NAME", "kind": "jewellery"})

	token := createScopedToken(c, map[string]any{"name": "mw", "scopes": []string{"media:write"}}).Token
	tok := bearer(t, ts, token)
	st, body := uploadBearer(t, ts.URL, token, "/api/media", "mine.png", distinctPNG(t, 9))
	if st != http.StatusCreated {
		t.Fatalf("upload %d %s", st, body)
	}
	var m idOnly
	_ = json.Unmarshal(body, &m)
	for _, link := range []map[string]any{
		{"entityType": "story", "entityId": priv},
		{"entityType": "story", "entityId": f.story},
		{"entityType": "heirloom", "entityId": heirloom},
	} {
		st, b := tok("POST", fmt.Sprintf("/api/media/%d/links", m.ID), link)
		if st != http.StatusUnprocessableEntity || !strings.Contains(string(b), "does not exist") {
			t.Errorf("link %v: %d %s", link, st, b)
		}
		if hit := leaked(b, "PRIVATE-TITLE-XYZ", "About Anna", "HEIRLOOM-NAME"); hit != nil {
			t.Errorf("link %v leaks %v", link, hit)
		}
	}

	for _, link := range []map[string]any{
		{"entityType": "story", "entityId": f.story},
		{"entityType": "heirloom", "entityId": heirloom},
	} {
		c.call("POST", fmt.Sprintf("/api/media/%d/links", f.media), link, http.StatusOK, nil)
	}
	st, b := tok("GET", fmt.Sprintf("/api/media/%d", f.media), nil)
	if st != http.StatusOK {
		t.Fatalf("GET medium: %d %s", st, b)
	}
	if hit := leaked(b, "About Anna", "HEIRLOOM-NAME", `"story"`, `"heirloom"`); hit != nil {
		t.Errorf("medium shows hidden links: %v in %s", hit, b)
	}
	if st, _ := tok("DELETE", fmt.Sprintf("/api/media/%d/links/story/%d", f.media, f.story), nil); st != http.StatusNotFound {
		t.Errorf("unlink from a hidden story: %d", st)
	}
}

// Issue #140: the events of living people do not exist for a token without
// the private flag, so labels leave out their type.
func TestLinkLabelsHideLivingPeoplesEventTypes(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	f := seedLivingTree(t, c)
	div := mustID(t, c, "/api/events", map[string]any{"familyId": f.fam, "type": "DIV", "date": "2020"})
	c.call("POST", fmt.Sprintf("/api/media/%d/links", f.media), map[string]any{"entityType": "event", "entityId": div}, http.StatusOK, nil)

	mr := bearer(t, ts, createScopedToken(c, map[string]any{"name": "mr", "scopes": []string{"media:read", "events:read"}}).Token)
	st, b := mr("GET", fmt.Sprintf("/api/media/%d", f.media), nil)
	if st != http.StatusOK || strings.Contains(string(b), `"DIV|`) || !strings.Contains(string(b), `"|Anna Living"`) {
		t.Errorf("media link label: %d %s", st, b)
	}

	sw := bearer(t, ts, createScopedToken(c, map[string]any{"name": "sw", "scopes": []string{"sources:write"}}).Token)
	st, b = sw("POST", "/api/citations", map[string]any{"sourceId": f.src, "page": "probe",
		"links": []map[string]any{{"entityType": "event", "entityId": f.birth}, {"entityType": "event", "entityId": div}}})
	if hit := leaked(b, "BIRT|", "DIV|"); hit != nil {
		t.Errorf("citation link labels show %v: %d %s", hit, st, b)
	}

	st, b = c.do("GET", fmt.Sprintf("/api/media/%d", f.media), nil)
	if st != http.StatusOK || !strings.Contains(string(b), `"DIV|Anna Living"`) {
		t.Errorf("the browser loses the label: %d %s", st, b)
	}
}

// Issue #140: a citation of a private story belongs to the story.
func TestPrivateStoryCitationsHiddenFromThoseWhoCannotSeeTheStory(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	src := mustID(t, c, "/api/sources", map[string]any{"title": "Diary source"})
	other := mustID(t, c, "/api/persons", map[string]any{"givenNames": "Otto", "isLiving": false})
	priv := mustID(t, c, "/api/stories", map[string]any{"title": "Private", "text": "x", "privacy": "private",
		"addCitations": []map[string]any{{"sourceId": src, "page": "PRIV-CITE-PAGE", "text": "PRIV-CITE-TEXT"}}})
	shared := mustID(t, c, "/api/citations", map[string]any{"sourceId": src, "page": "SHARED",
		"links": []map[string]any{{"entityType": "person", "entityId": other}, {"entityType": "story", "entityId": priv}}})

	read := bearer(t, ts, createScopedToken(c, map[string]any{"name": "r", "scopes": []string{"sources:read"}, "private": true}).Token)
	st, b := read("GET", fmt.Sprintf("/api/sources/%d", src), nil)
	if st != http.StatusOK {
		t.Fatalf("GET source: %d %s", st, b)
	}
	if hit := leaked(b, "PRIV-CITE-TEXT", "PRIV-CITE-PAGE", `"story"`); hit != nil {
		t.Errorf("source shows %v: %s", hit, b)
	}
	if !strings.Contains(string(b), "SHARED") || !strings.Contains(string(b), `"citationCount":1`) {
		t.Errorf("source should show the shared citation and count 1: %s", b)
	}
	st, b = read("GET", "/api/sources", nil)
	if st != http.StatusOK || !strings.Contains(string(b), `"citationCount":1`) {
		t.Errorf("source list counts the private story's citation: %d %s", st, b)
	}

	sw := bearer(t, ts, createScopedToken(c, map[string]any{"name": "sw", "scopes": []string{"sources:write"}}).Token)
	// Changing a citation needs the private flag (#141), so the hidden link can't be dropped this way.
	if st, b := sw("PUT", fmt.Sprintf("/api/citations/%d", shared), map[string]any{"sourceId": src, "page": "SHARED2",
		"links": []map[string]any{{"entityType": "person", "entityId": other}}}); st != http.StatusForbidden {
		t.Errorf("PUT citation without the private flag: %d %s", st, b)
	}
	if st, b := sw("POST", "/api/citations", map[string]any{"sourceId": src, "page": "x",
		"links": []map[string]any{{"entityType": "story", "entityId": priv}}}); st != http.StatusUnprocessableEntity {
		t.Errorf("citing a private story: %d %s", st, b)
	}
	var got struct {
		Links []struct {
			EntityType string `json:"entityType"`
		} `json:"links"`
	}
	c.call("GET", fmt.Sprintf("/api/citations/%d", shared), nil, http.StatusOK, &got)
	if len(got.Links) != 2 {
		t.Errorf("the private story lost its citation link: %+v", got.Links)
	}
	if st, b := c.do("GET", fmt.Sprintf("/api/sources/%d", src), nil); !strings.Contains(string(b), "PRIV-CITE-TEXT") {
		t.Errorf("the editor should see the private story's citation: %d %s", st, b)
	}
}
