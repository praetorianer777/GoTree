package api

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/praetorianer777/gotree/internal/immich/immichtest"
	"github.com/praetorianer777/gotree/internal/store"
)

const (
	immichAnna  = "11111111-1111-4111-8111-111111111111"
	immichKarl  = "22222222-2222-4222-8222-222222222222"
	immichBeach = "aaaaaaaa-0000-4000-8000-000000000001"
	immichKarls = "aaaaaaaa-0000-4000-8000-000000000003"
)

func setUpImmich(t *testing.T) (*client, *immichtest.Server, store.Person, store.Person) {
	t.Helper()
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	fake := immichtest.New(t)
	c.call("PUT", "/api/immich/settings", map[string]string{"url": fake.URL + "/api/", "apiKey": immichtest.Key + "\n"}, http.StatusOK, nil)
	var anna, karl store.Person
	c.call("POST", "/api/persons", map[string]any{"givenNames": "Anna", "surname": "Müller"}, http.StatusCreated, &anna)
	c.call("POST", "/api/persons", map[string]any{"givenNames": "Karl", "surname": "Müller"}, http.StatusCreated, &karl)
	return c, fake, anna, karl
}

func immichCode(t *testing.T, raw []byte) immichErrorBody {
	t.Helper()
	var body immichErrorBody
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	return body
}

func TestImmichSettingsNeverReturnTheKey(t *testing.T) {
	c, fake, _, _ := setUpImmich(t)
	srv := testServers[httptestServerOf(c)]

	var v immichSettingsView
	c.call("GET", "/api/immich/settings", nil, http.StatusOK, &v)
	if !v.Configured || !v.CanManage || v.URL != fake.URL || v.KeyHint != "1234" || len(v.Permissions) != 5 {
		t.Errorf("settings: %+v", v)
	}
	for _, path := range []string{"/api/immich/settings", "/api/backup"} {
		_, raw := c.do("GET", path, nil)
		if path == "/api/immich/settings" && strings.Contains(string(raw), immichtest.Key) {
			t.Errorf("%s returns the key: %s", path, raw)
		}
	}
	var logged string
	_ = srv.Store.DB.QueryRow(`SELECT group_concat(after_json) FROM change_log WHERE entity_type = 'immich_settings'`).Scan(&logged)
	if strings.Contains(logged, immichtest.Key) {
		t.Errorf("the change log holds the key: %s", logged)
	}

	var bad errorBody
	c.call("PUT", "/api/immich/settings", map[string]string{"url": "ftp://x", "apiKey": "k"}, http.StatusUnprocessableEntity, &bad)
	if bad.Fields["url"] == "" {
		t.Errorf("bad url: %+v", bad)
	}
	c.call("PUT", "/api/immich/settings", map[string]string{"url": "http://elsewhere.example", "apiKey": ""}, http.StatusUnprocessableEntity, &bad)
	if bad.Fields["apiKey"] == "" {
		t.Errorf("new address without key: %+v", bad)
	}

	// A token, even of the owner, cannot change the settings.
	tok := createToken(c, "script", "edit")
	do := bearer(t, httptestServerOf(c), tok.Token)
	if status, _ := do("PUT", "/api/immich/settings", map[string]string{"url": fake.URL, "apiKey": "x"}); status != http.StatusForbidden {
		t.Errorf("token PUT: %d", status)
	}
	if status, raw := do("GET", "/api/immich/settings", nil); status != http.StatusOK || strings.Contains(string(raw), fake.URL) {
		t.Errorf("token GET: %d %s", status, raw)
	}

	// An editor who is no admin may not change them, and sees no address.
	for _, q := range []string{`UPDATE tree_members SET role = 'editor'`, `UPDATE users SET role = 'user'`} {
		if _, err := srv.Store.DB.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	v = immichSettingsView{}
	c.call("GET", "/api/immich/settings", nil, http.StatusOK, &v)
	if !v.Configured || v.CanManage || v.URL != "" || v.KeyHint != "" {
		t.Errorf("editor view: %+v", v)
	}
	c.call("PUT", "/api/immich/settings", map[string]string{"url": fake.URL, "apiKey": "x"}, http.StatusForbidden, nil)
	c.call("DELETE", "/api/immich/settings", nil, http.StatusForbidden, nil)
	c.call("POST", "/api/immich/test", nil, http.StatusForbidden, nil)
}

func TestImmichConnectionTest(t *testing.T) {
	c, fake, _, _ := setUpImmich(t)
	var res immichTestResult
	c.call("POST", "/api/immich/test", nil, http.StatusOK, &res)
	if !res.OK || res.Version != "v2.5.0" || len(res.Missing) != 0 {
		t.Errorf("full key: %+v", res)
	}
	fake.Lock()
	fake.Permissions = map[string]bool{"person.read": true, "asset.read": true, "asset.view": true}
	fake.Unlock()
	c.call("POST", "/api/immich/test", nil, http.StatusOK, &res)
	if res.OK || strings.Join(res.Missing, ",") != "face.read,asset.download" || res.Version != "" {
		t.Errorf("partial key: %+v", res)
	}
	c.call("PUT", "/api/immich/settings", map[string]string{"url": fake.URL, "apiKey": "wrong"}, http.StatusOK, nil)
	status, raw := c.do("POST", "/api/immich/test", nil)
	if status != http.StatusBadGateway || immichCode(t, raw).Code != "immich_unauthorized" {
		t.Errorf("wrong key: %d %s", status, raw)
	}
}

func TestImmichLinkImportAndPortrait(t *testing.T) {
	c, fake, anna, karl := setUpImmich(t)
	base := fmt.Sprintf("/api/persons/%d/immich", anna.ID)

	var view personImmichView
	c.call("GET", base, nil, http.StatusOK, &view)
	if !view.Configured || view.Link != nil {
		t.Errorf("before: %+v", view)
	}
	var cands immichCandidates
	c.call("GET", base+"/candidates", nil, http.StatusOK, &cands)
	if cands.Total != 2 || cands.Candidates[0].ID != immichAnna || cands.Candidates[0].Score < store.ImmichSuggestMin {
		t.Errorf("candidates: %+v", cands)
	}
	c.call("GET", base+"/candidates?q=karl", nil, http.StatusOK, &cands)
	if cands.Total != 1 || cands.Candidates[0].ID != immichKarl {
		t.Errorf("search: %+v", cands)
	}
	resp, _ := get(t, c.base+"/api/immich/people/"+immichAnna+"/thumbnail")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("thumbnail without a session: %d", resp.StatusCode)
	}
	if status, _ := c.do("GET", "/api/immich/people/"+immichAnna+"/thumbnail", nil); status != http.StatusOK {
		t.Errorf("thumbnail: %d", status)
	}

	c.call("PUT", base, map[string]string{"immichPersonId": "not-an-id"}, http.StatusUnprocessableEntity, nil)
	c.call("PUT", base, map[string]string{"immichPersonId": immichAnna}, http.StatusOK, nil)
	c.call("PUT", fmt.Sprintf("/api/persons/%d/immich", karl.ID), map[string]string{"immichPersonId": immichAnna}, http.StatusConflict, nil)
	c.call("PUT", fmt.Sprintf("/api/persons/%d/immich", karl.ID), map[string]string{"immichPersonId": immichKarl}, http.StatusOK, nil)
	c.call("GET", base, nil, http.StatusOK, &view)
	if view.Link == nil || view.Link.ImmichName != "Anna Müller" {
		t.Errorf("after link: %+v", view)
	}

	var page immichPhotoPage
	c.call("GET", base+"/assets?size=1", nil, http.StatusOK, &page)
	if len(page.Photos) != 1 || !page.HasNext || page.Total != 2 || page.Photos[0].MediaID != nil {
		t.Errorf("page: %+v", page)
	}
	if status, _ := c.do("GET", "/api/immich/assets/"+immichBeach+"/preview", nil); status != http.StatusOK {
		t.Errorf("preview: %d", status)
	}
	// Karl's own photo is visible because Karl is linked too; an unknown
	// asset is not.
	if status, _ := c.do("GET", "/api/immich/assets/"+immichKarls+"/preview", nil); status != http.StatusOK {
		t.Errorf("preview of a linked person's photo: %d", status)
	}
	if status, _ := c.do("GET", "/api/immich/assets/aaaaaaaa-0000-4000-8000-00000000ffff/preview", nil); status != http.StatusNotFound {
		t.Errorf("preview of an unknown asset: %d", status)
	}

	var imp struct {
		Results []immichImportResult `json:"results"`
	}
	c.call("POST", base+"/import", map[string]any{"assetIds": []string{immichBeach, immichKarls}}, http.StatusOK, &imp)
	if len(imp.Results) != 2 || imp.Results[0].MediaID == 0 || !imp.Results[0].Created || imp.Results[1].Code != "immich_not_found" {
		t.Fatalf("import: %+v", imp)
	}
	var m store.Media
	c.call("GET", fmt.Sprintf("/api/media/%d", imp.Results[0].MediaID), nil, http.StatusOK, &m)
	if len(m.Regions) != 2 || m.Regions[0].Person == nil || m.Regions[0].Person.ID != anna.ID || m.Regions[1].Person == nil || m.Regions[1].Person.ID != karl.ID {
		t.Fatalf("face tags: %+v", m.Regions)
	}
	if r := m.Regions[0]; r.Source != "immich" || math.Abs(r.X-0.1) > 1e-9 || math.Abs(r.Y-0.1) > 1e-9 || math.Abs(r.W-0.2) > 1e-9 || math.Abs(r.H-1.0/3) > 1e-9 {
		t.Errorf("anna's box: %+v", r)
	}
	if len(m.Links) != 2 || m.TakenAt == "" {
		t.Errorf("links %+v, taken %q", m.Links, m.TakenAt)
	}

	c.call("GET", base+"/assets", nil, http.StatusOK, &page)
	if page.Photos[0].ID != immichBeach || page.Photos[0].MediaID == nil || *page.Photos[0].MediaID != m.ID {
		t.Errorf("already imported: %+v", page.Photos)
	}
	// Importing again from Karl's page finds the same medium.
	c.call("POST", fmt.Sprintf("/api/persons/%d/immich/import", karl.ID), map[string]any{"assetIds": []string{immichBeach}}, http.StatusOK, &imp)
	if imp.Results[0].MediaID != m.ID || imp.Results[0].Created {
		t.Errorf("again: %+v", imp)
	}

	var p store.Person
	c.call("POST", base+"/portrait", map[string]string{"assetId": immichBeach}, http.StatusOK, &p)
	if p.Portrait == nil || p.Portrait.MediaID != m.ID || p.Portrait.RegionID == nil || *p.Portrait.RegionID != m.Regions[0].ID {
		t.Errorf("portrait: %+v", p.Portrait)
	}
	if status, _ := c.do("GET", fmt.Sprintf("/api/media/%d/thumb?region=%d", m.ID, *p.Portrait.RegionID), nil); status != http.StatusOK {
		t.Errorf("portrait crop: %d", status)
	}

	c.call("DELETE", base, nil, http.StatusNoContent, nil)
	c.call("GET", base+"/assets", nil, http.StatusNotFound, nil)
	c.call("GET", fmt.Sprintf("/api/media/%d", m.ID), nil, http.StatusOK, nil)
	_ = fake
}

func TestImmichViewersCannotImport(t *testing.T) {
	c, _, anna, _ := setUpImmich(t)
	base := fmt.Sprintf("/api/persons/%d/immich", anna.ID)
	c.call("PUT", base, map[string]string{"immichPersonId": immichAnna}, http.StatusOK, nil)
	srv := testServers[httptestServerOf(c)]
	for _, q := range []string{`UPDATE tree_members SET role = 'viewer'`, `UPDATE users SET role = 'user'`} {
		if _, err := srv.Store.DB.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	c.call("GET", base+"/assets", nil, http.StatusOK, nil)
	c.call("POST", base+"/import", map[string]any{"assetIds": []string{immichBeach}}, http.StatusForbidden, nil)
	c.call("POST", base+"/portrait", map[string]any{"assetId": immichBeach}, http.StatusForbidden, nil)
	c.call("PUT", base, map[string]string{"immichPersonId": immichKarl}, http.StatusForbidden, nil)
	c.call("DELETE", base, nil, http.StatusForbidden, nil)
	c.call("GET", base+"/candidates", nil, http.StatusForbidden, nil)
	// Viewers see the face of linked people only.
	if status, _ := c.do("GET", "/api/immich/people/"+immichAnna+"/thumbnail", nil); status != http.StatusOK {
		t.Errorf("linked thumbnail: %d", status)
	}
	if status, _ := c.do("GET", "/api/immich/people/"+immichKarl+"/thumbnail", nil); status != http.StatusNotFound {
		t.Errorf("unlinked thumbnail: %d", status)
	}
}

func TestShareLinksNeverReachImmich(t *testing.T) {
	c, fake, anna, _ := setUpImmich(t)
	base := fmt.Sprintf("/api/persons/%d/immich", anna.ID)
	c.call("PUT", base, map[string]string{"immichPersonId": immichAnna}, http.StatusOK, nil)
	var link store.ShareLink
	c.call("POST", "/api/share-links", map[string]any{"label": "All", "scope": "tree", "privacy": "living_names", "expiresOn": ""}, http.StatusCreated, &link)

	before := fake.Calls("/api/search/metadata") + fake.Calls("/api/assets/"+immichBeach+"/thumbnail")
	visitor := newClient(t, httptestServerOf(c))
	share := "/api/share/" + link.Token
	for _, path := range []string{
		share + fmt.Sprintf("/persons/%d/immich", anna.ID),
		share + fmt.Sprintf("/persons/%d/immich/assets", anna.ID),
		share + "/immich/assets/" + immichBeach + "/preview",
		share + "/immich/people/" + immichAnna + "/thumbnail",
		share + "/immich/settings",
	} {
		if status, _ := visitor.do("GET", path, nil); status != http.StatusNotFound {
			t.Errorf("%s: %d, want 404", path, status)
		}
	}
	for _, path := range []string{
		base, base + "/assets",
		"/api/immich/assets/" + immichBeach + "/preview",
		"/api/immich/people/" + immichAnna + "/thumbnail",
		"/api/immich/settings",
	} {
		if status, _ := visitor.do("GET", path, nil); status != http.StatusUnauthorized {
			t.Errorf("%s without a session: %d, want 401", path, status)
		}
	}
	_, raw := visitor.do("GET", share+fmt.Sprintf("/persons/%d", anna.ID), nil)
	if strings.Contains(strings.ToLower(string(raw)), "immich") {
		t.Errorf("the shared person mentions Immich: %s", raw)
	}
	if after := fake.Calls("/api/search/metadata") + fake.Calls("/api/assets/"+immichBeach+"/thumbnail"); after != before {
		t.Errorf("a visitor made GoTree call Immich %d times", after-before)
	}
}

func TestImmichErrorsAreFriendly(t *testing.T) {
	c, fake, anna, _ := setUpImmich(t)
	base := fmt.Sprintf("/api/persons/%d/immich", anna.ID)
	c.call("PUT", base, map[string]string{"immichPersonId": immichAnna}, http.StatusOK, nil)

	fake.Lock()
	fake.Permissions = map[string]bool{"person.read": true, "asset.read": true, "face.read": true}
	fake.Unlock()
	status, raw := c.do("GET", "/api/immich/assets/"+immichBeach+"/preview", nil)
	if body := immichCode(t, raw); status != http.StatusBadGateway || body.Code != "immich_permission" || body.Permission != "asset.view" {
		t.Errorf("missing permission: %d %s", status, raw)
	}

	fake.Close()
	status, raw = c.do("GET", base+"/assets", nil)
	if status != http.StatusBadGateway || immichCode(t, raw).Code != "immich_unreachable" {
		t.Errorf("unreachable: %d %s", status, raw)
	}
	// The person page itself does not depend on Immich.
	c.call("GET", fmt.Sprintf("/api/persons/%d", anna.ID), nil, http.StatusOK, nil)
	c.call("GET", base, nil, http.StatusOK, nil)

	c.call("DELETE", "/api/immich/settings", nil, http.StatusNoContent, nil)
	status, raw = c.do("GET", base+"/assets", nil)
	if status != http.StatusConflict || immichCode(t, raw).Code != "immich_not_configured" {
		t.Errorf("not configured: %d %s", status, raw)
	}
}

func httptestServerOf(c *client) *httptest.Server {
	for ts := range testServers {
		if ts.URL == c.base {
			return ts
		}
	}
	c.t.Fatal("no test server for the client")
	return nil
}

func TestImmichImportsThePreviewOfAHEICFile(t *testing.T) {
	c, fake, anna, _ := setUpImmich(t)
	fake.Lock()
	fake.HEIC = map[string]bool{immichBeach: true}
	fake.Unlock()
	base := fmt.Sprintf("/api/persons/%d/immich", anna.ID)
	c.call("PUT", base, map[string]string{"immichPersonId": immichAnna}, http.StatusOK, nil)
	var imp struct {
		Results []immichImportResult `json:"results"`
	}
	c.call("POST", base+"/import", map[string]any{"assetIds": []string{immichBeach}}, http.StatusOK, &imp)
	if len(imp.Results) != 1 || !imp.Results[0].Preview || imp.Results[0].MediaID == 0 {
		t.Fatalf("import: %+v", imp)
	}
	var m store.Media
	c.call("GET", fmt.Sprintf("/api/media/%d", imp.Results[0].MediaID), nil, http.StatusOK, &m)
	if m.Mime != "image/jpeg" || m.OriginalName != "beach.jpg" || len(m.Regions) != 1 || m.Kind != "image" {
		t.Errorf("medium: %+v", m)
	}
}
