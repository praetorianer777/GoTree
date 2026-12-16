package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/praetorianer777/gotree/internal/store"
)

func refusedPrivate(t *testing.T, name string, status int, body []byte) {
	t.Helper()
	var e errorBody
	_ = json.Unmarshal(body, &e)
	if status != http.StatusForbidden || !slices.Equal(e.MissingScopes, []string{privateScope}) {
		t.Errorf("%s: %d %s, want 403 missing private", name, status, body)
	}
}

func refusedNotOwn(t *testing.T, name string, status int, body []byte) {
	t.Helper()
	var e errorBody
	_ = json.Unmarshal(body, &e)
	if status != http.StatusForbidden || e.Error != store.ErrNotOwnContent.Error() {
		t.Errorf("%s: %d %s, want 403 not own content", name, status, body)
	}
}

// Issue #141: a replace import deletes the whole tree, so a token that only
// creates, or that may not see living people, cannot run one.
func TestLimitedTokenCannotReplaceTheTree(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	f := seedLivingTree(t, c)
	ged := []byte("0 HEAD\n1 GEDC\n2 VERS 5.5.1\n1 CHAR UTF-8\n0 @I1@ INDI\n1 NAME X /Y/\n0 TRLR\n")

	own := createScopedToken(c, map[string]any{"name": "own", "scopes": []string{"import:write"}, "private": true, "ownContentOnly": true})
	status, body := uploadBearer(t, ts.URL, own.Token, "/api/import/gedcom?mode=replace", "x.ged", ged)
	refusedNotOwn(t, "gedcom replace, own_only", status, body)
	status, body = uploadBearer(t, ts.URL, own.Token, "/api/import/gramps?mode=replace", "x.gramps", []byte("<database/>"))
	refusedNotOwn(t, "gramps replace, own_only", status, body)

	noPrivate := createScopedToken(c, map[string]any{"name": "np", "scopes": []string{"import:write"}})
	status, body = uploadBearer(t, ts.URL, noPrivate.Token, "/api/import/gedcom?mode=replace", "x.ged", ged)
	refusedPrivate(t, "gedcom replace, no private flag", status, body)
	status, body = uploadBearer(t, ts.URL, noPrivate.Token, "/api/import/gramps?mode=replace", "x.gramps", []byte("<database/>"))
	refusedPrivate(t, "gramps replace, no private flag", status, body)

	c.call("GET", fmt.Sprintf("/api/persons/%d", f.anna), nil, http.StatusOK, nil)
	c.call("GET", fmt.Sprintf("/api/stories/%d", f.story), nil, http.StatusOK, nil)

	full := createScopedToken(c, map[string]any{"name": "full", "scopes": []string{"import:write"}, "private": true})
	if status, body := uploadBearer(t, ts.URL, full.Token, "/api/import/gedcom?mode=replace", "x.ged", ged); status != http.StatusOK {
		t.Errorf("replace with the private flag: %d %s", status, body)
	}
	var list struct{ Total int }
	c.call("GET", "/api/persons", nil, http.StatusOK, &list)
	if list.Total != 1 {
		t.Errorf("persons after the replace: %d", list.Total)
	}
}

// Issue #141: ApplyDates neither changes a living person's dates nor tells
// whether a guessed date was right.
func TestApplyDatesKeepsLivingDatesFromTokenWithoutPrivateFlag(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	f := seedLivingTree(t, c)
	tw := bearer(t, ts, createScopedToken(c, map[string]any{"name": "tw", "scopes": []string{"tree:write"}}).Token)

	probe := func(guesses ...string) (int, []byte) {
		var changes []map[string]any
		for _, d := range guesses {
			changes = append(changes, map[string]any{"eventId": f.birth, "raw": d, "date": d})
		}
		return tw("POST", "/api/dates/normalize", map[string]any{"changes": changes})
	}
	hitStatus, hit := probe("30 APR 1990", "1 MAY 1990", "2 MAY 1990")
	refusedPrivate(t, "right guess among them", hitStatus, hit)
	missStatus, miss := probe("30 APR 1990", "2 MAY 1990")
	if missStatus != hitStatus || string(miss) != string(hit) {
		t.Errorf("a right guess answers %d %s, wrong ones %d %s", hitStatus, hit, missStatus, miss)
	}
	status, body := tw("POST", "/api/dates/normalize", map[string]any{"changes": []map[string]any{
		{"eventId": f.birth, "raw": "1 MAY 1990", "date": "2 MAY 1990"}}})
	refusedPrivate(t, "overwrite", status, body)
	var ev struct{ Date struct{ Raw string } }
	c.call("GET", fmt.Sprintf("/api/events/%d", f.birth), nil, http.StatusOK, &ev)
	if ev.Date.Raw != "1 MAY 1990" {
		t.Errorf("birth after the attempts: %q", ev.Date)
	}

	dead := mustID(t, c, "/api/persons", map[string]any{"givenNames": "Otto", "isLiving": false})
	death := mustID(t, c, "/api/events", map[string]any{"personId": dead, "type": "DEAT", "date": "1950"})
	status, body = tw("POST", "/api/dates/normalize", map[string]any{"changes": []map[string]any{
		{"eventId": death, "raw": "1950", "date": "ABT 1950"}}})
	if status != http.StatusOK || !strings.Contains(string(body), `"updated":1`) {
		t.Errorf("a deceased person's date: %d %s", status, body)
	}
}

// Issue #141: a token that may not read a citation may not change it.
func TestCitationWritesNeedPrivateFlag(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	f := seedLivingTree(t, c)
	var src struct {
		Citations []struct{ ID int64 } `json:"citations"`
	}
	c.call("GET", fmt.Sprintf("/api/sources/%d", f.src), nil, http.StatusOK, &src)
	cid := src.Citations[0].ID
	sw := bearer(t, ts, createScopedToken(c, map[string]any{"name": "sw", "scopes": []string{"sources:write"}}).Token)

	status, body := sw("PUT", fmt.Sprintf("/api/citations/%d", cid), map[string]any{"sourceId": f.src, "page": "OVERWRITTEN"})
	refusedPrivate(t, "PUT citation", status, body)
	status, body = sw("DELETE", fmt.Sprintf("/api/citations/%d/links/event/%d", cid, f.birth), nil)
	refusedPrivate(t, "unlink citation", status, body)
	status, body = sw("DELETE", fmt.Sprintf("/api/citations/%d", cid), nil)
	refusedPrivate(t, "DELETE citation", status, body)

	var after struct{ Page string }
	c.call("GET", fmt.Sprintf("/api/citations/%d", cid), nil, http.StatusOK, &after)
	if after.Page != "p1" {
		t.Errorf("citation after the attempts: %+v", after)
	}
}

// Issue #141: gallery links, face tags and the Immich link of a living
// person need the private flag.
func TestMediaWritesOnLivingPeopleNeedPrivateFlag(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	f := seedLivingTree(t, c)
	tok := createScopedToken(c, map[string]any{"name": "mw", "scopes": []string{"media:write", "persons:write"}})
	mw := bearer(t, ts, tok.Token)
	var m store.Media
	c.call("GET", fmt.Sprintf("/api/media/%d", f.media), nil, http.StatusOK, &m)
	if len(m.Regions) != 1 {
		t.Fatalf("regions: %+v", m.Regions)
	}
	region := fmt.Sprintf("/api/media/regions/%d", m.Regions[0].ID)
	status, body := c.upload("/api/media", "other.jpg", jpegBytes(t, 12, 12))
	var other store.Media
	_ = json.Unmarshal(body, &other)
	if status != http.StatusCreated {
		t.Fatalf("upload: %d %s", status, body)
	}

	status, body = mw("POST", fmt.Sprintf("/api/media/%d/links", other.ID), map[string]any{"entityType": "person", "entityId": f.anna})
	refusedPrivate(t, "link to a living person", status, body)
	status, body = mw("POST", fmt.Sprintf("/api/media/%d/links", other.ID), map[string]any{"entityType": "event", "entityId": f.birth})
	refusedPrivate(t, "link to a living person's event", status, body)
	status, body = mw("POST", fmt.Sprintf("/api/media/%d/links", other.ID), map[string]any{"entityType": "family", "entityId": f.fam})
	refusedPrivate(t, "link to a living couple", status, body)
	status, body = uploadBearer(t, ts.URL, tok.Token, fmt.Sprintf("/api/media?entityType=person&entityId=%d", f.anna), "new.jpg", jpegBytes(t, 13, 13))
	refusedPrivate(t, "upload into a living person's gallery", status, body)
	status, body = mw("DELETE", fmt.Sprintf("/api/media/%d/links/person/%d", f.media, f.anna), nil)
	refusedPrivate(t, "unlink a living person", status, body)
	status, body = mw("POST", fmt.Sprintf("/api/media/%d/regions", f.media), map[string]any{"personId": f.bob, "x": 0.5, "y": 0.5, "w": 0.2, "h": 0.2})
	refusedPrivate(t, "tag a living person", status, body)
	status, body = mw("PUT", region, map[string]any{"x": 0.1, "y": 0.1, "w": 0.2, "h": 0.2})
	refusedPrivate(t, "untag a living person", status, body)
	status, body = mw("DELETE", region, nil)
	refusedPrivate(t, "delete a living person's face tag", status, body)
	status, body = mw("PUT", fmt.Sprintf("/api/persons/%d/immich", f.anna), map[string]any{"immichPersonId": "x"})
	refusedPrivate(t, "link a living person to Immich", status, body)
	status, body = mw("DELETE", fmt.Sprintf("/api/persons/%d/immich", f.anna), nil)
	refusedPrivate(t, "unlink a living person from Immich", status, body)

	c.call("GET", fmt.Sprintf("/api/media/%d", f.media), nil, http.StatusOK, &m)
	if len(m.Regions) != 1 || m.Regions[0].Person == nil || m.Regions[0].Person.ID != f.anna {
		t.Errorf("face tag after the attempts: %+v", m.Regions)
	}

	dead := mustID(t, c, "/api/persons", map[string]any{"givenNames": "Otto", "isLiving": false})
	if status, body := mw("POST", fmt.Sprintf("/api/media/%d/links", other.ID), map[string]any{"entityType": "person", "entityId": dead}); status != http.StatusOK {
		t.Errorf("link to a deceased person: %d %s", status, body)
	}
	if status, body := mw("POST", fmt.Sprintf("/api/media/%d/regions", other.ID), map[string]any{"personId": dead, "x": 0.1, "y": 0.1, "w": 0.2, "h": 0.2}); status != http.StatusCreated {
		t.Errorf("tag a deceased person: %d %s", status, body)
	}
	if status, body := mw("DELETE", fmt.Sprintf("/api/media/%d/links/person/%d", other.ID, dead), nil); status != http.StatusNoContent {
		t.Errorf("unlink a deceased person: %d %s", status, body)
	}
}

// Issue #141: a token limited to its own content may change face tags only
// on its own photos.
func TestOwnContentTokenTagsFacesOnlyOnItsOwnPhotos(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	tok := createScopedToken(c, map[string]any{"name": "own", "scopes": []string{"media:write"}, "ownContentOnly": true})
	app := bearer(t, ts, tok.Token)
	box := map[string]any{"name": "Someone", "x": 0.1, "y": 0.1, "w": 0.2, "h": 0.2}

	status, body := c.upload("/api/media", "theirs.jpg", jpegBytes(t, 14, 14))
	var theirs store.Media
	_ = json.Unmarshal(body, &theirs)
	if status != http.StatusCreated {
		t.Fatalf("upload: %d %s", status, body)
	}
	var tagged store.Media
	c.call("POST", fmt.Sprintf("/api/media/%d/regions", theirs.ID), box, http.StatusCreated, &tagged)
	theirRegion := fmt.Sprintf("/api/media/regions/%d", tagged.Regions[0].ID)
	status, body = app("PUT", theirRegion, box)
	refusedNotOwn(t, "move a tag on another's photo", status, body)
	status, body = app("DELETE", theirRegion, nil)
	refusedNotOwn(t, "delete a tag on another's photo", status, body)
	status, body = app("PUT", "/api/media/regions/999999", box)
	if status != http.StatusNotFound {
		t.Errorf("a tag that does not exist: %d %s", status, body)
	}

	status, body = uploadBearer(t, ts.URL, tok.Token, "/api/media", "mine.jpg", jpegBytes(t, 15, 15))
	var mine store.Media
	_ = json.Unmarshal(body, &mine)
	if status != http.StatusCreated {
		t.Fatalf("own upload: %d %s", status, body)
	}
	status, body = app("POST", fmt.Sprintf("/api/media/%d/regions", mine.ID), box)
	_ = json.Unmarshal(body, &mine)
	if status != http.StatusCreated || len(mine.Regions) != 1 {
		t.Fatalf("tag own photo: %d %s", status, body)
	}
	myRegion := fmt.Sprintf("/api/media/regions/%d", mine.Regions[0].ID)
	if status, body := app("PUT", myRegion, map[string]any{"name": "Moved", "x": 0.3, "y": 0.3, "w": 0.2, "h": 0.2}); status != http.StatusOK {
		t.Errorf("move a tag on own photo: %d %s", status, body)
	}
	if status, body := app("DELETE", myRegion, nil); status != http.StatusOK {
		t.Errorf("delete a tag on own photo: %d %s", status, body)
	}
}

// ownOnlyCanReach are the write routes a token limited to its own content
// gets past the access check with on records it did not create: those that
// only add data. Every other write route must refuse it; a route that
// declares no own rule falls through to the refusal in checkOwn.
var ownOnlyCanReach = []string{
	"POST /api/events",
	"POST /api/families",
	"POST /api/heirlooms",
	"POST /api/import/gedcom",
	"POST /api/import/gramps",
	"POST /api/media",
	"POST /api/persons",
	"POST /api/persons/{id}/immich/add",
	"POST /api/places",
	"POST /api/repositories",
	"POST /api/research/log",
	"POST /api/research/tasks",
	"POST /api/sources",
	"POST /api/stories",
	"POST /api/templates",
	"POST /api/transcriptions",
}

// Issue #141: a token limited to its own content, with every write scope
// and the private flag, changes nothing the browser user created.
func TestOwnContentTokenIsRefusedByDefault(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	seedLivingTree(t, c)
	srv := testServers[ts]
	tok := createScopedToken(c, map[string]any{"name": "own", "scopes": store.EditAllScopes, "private": true, "ownContentOnly": true})
	call := bearer(t, ts, tok.Token)
	params := strings.NewReplacer("{token}", "x", "{externalId}", "secret-1", "{type}", "person", "{file}", "x")
	anyParam := regexp.MustCompile(`\{[^}]+\}`)

	var reached []string
	err := chi.Walk(srv.Handler().(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		route = strings.TrimSuffix(strings.ReplaceAll(route, "/*/", "/"), "/")
		if !strings.HasPrefix(route, "/api/") || publicRoute.MatchString(route) || readMethod(method) {
			return nil
		}
		key := method + " " + route
		status, body := call(method, anyParam.ReplaceAllString(params.Replace(route), "1"), nil)
		var e errorBody
		_ = json.Unmarshal(body, &e)
		switch {
		case status == http.StatusForbidden && (e.Error == browserOnly || e.Error == store.ErrNotOwnContent.Error()):
		case status == http.StatusForbidden && len(e.MissingScopes) > 0:
			t.Errorf("%s: missing %v; give the test token that scope", key, e.MissingScopes)
		default:
			reached = append(reached, key)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(reached)
	if !slices.Equal(reached, ownOnlyCanReach) {
		t.Errorf("write routes an own_only token gets past the access check with:\n%s\nwant:\n%s",
			strings.Join(reached, "\n"), strings.Join(ownOnlyCanReach, "\n"))
	}
}
