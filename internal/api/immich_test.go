package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

func TestImmichLinkAddAndPortrait(t *testing.T) {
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
	c.call("GET", base+"/candidates?offset=9223372036854775807", nil, http.StatusOK, &cands)
	if cands.Total != 2 || len(cands.Candidates) != 0 {
		t.Errorf("offset past the end: %+v", cands)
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
	if len(page.Photos) != 1 || !page.HasNext || page.Total != 1 || page.Photos[0].MediaID != nil {
		t.Errorf("page: %+v", page)
	}
	c.call("GET", base+"/assets?size=1&page=2", nil, http.StatusOK, &page)
	if len(page.Photos) != 1 || page.HasNext || page.Total != 2 {
		t.Errorf("last page: %+v", page)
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

	var imp addResults
	c.call("POST", base+"/add", map[string]any{"assetIds": []string{immichBeach, immichKarls}}, http.StatusOK, &imp)
	if len(imp.Results) != 2 || imp.Results[0].MediaID == 0 || !imp.Results[0].Created || !imp.Results[0].Linked || imp.Results[1].Code != "immich_not_found" {
		t.Fatalf("add: %+v", imp)
	}
	var m store.Media
	c.call("GET", fmt.Sprintf("/api/media/%d", imp.Results[0].MediaID), nil, http.StatusOK, &m)
	if len(m.Regions) != 2 || m.Regions[0].Person == nil || m.Regions[0].Person.ID != anna.ID || m.Regions[1].Person == nil || m.Regions[1].Person.ID != karl.ID {
		t.Fatalf("face tags: %+v", m.Regions)
	}
	if r := m.Regions[0]; r.Source != "immich" || math.Abs(r.X-0.1) > 1e-9 || math.Abs(r.Y-0.1) > 1e-9 || math.Abs(r.W-0.2) > 1e-9 || math.Abs(r.H-1.0/3) > 1e-9 {
		t.Errorf("anna's box: %+v", r)
	}
	if len(m.Links) != 2 || m.TakenAt == "" || m.Storage != store.StorageImmich || m.OriginalName != "beach.heic" || m.Width == nil || *m.Width != 400 {
		t.Errorf("linked medium: %+v", m)
	}

	c.call("GET", base+"/assets", nil, http.StatusOK, &page)
	if page.Photos[0].ID != immichBeach || page.Photos[0].MediaID == nil || *page.Photos[0].MediaID != m.ID || !page.Photos[0].Linked {
		t.Errorf("already in the tree: %+v", page.Photos)
	}
	// Adding again from Karl's page finds the same medium.
	c.call("POST", fmt.Sprintf("/api/persons/%d/immich/add", karl.ID), map[string]any{"assetIds": []string{immichBeach}}, http.StatusOK, &imp)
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
	srv := testServers[httptestServerOf(c)]
	if reg, err := srv.Store.Region(t.Context(), store.Actor{TreeID: 1}, m.ID, *p.Portrait.RegionID); err != nil || reg.CropSHA256 == "" {
		t.Errorf("no face crop kept for the portrait: %+v %v", reg, err)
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
	c.call("POST", base+"/add", map[string]any{"assetIds": []string{immichBeach}}, http.StatusForbidden, nil)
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

func TestImmichCopiesThePreviewOfAHEICFile(t *testing.T) {
	c, fake, anna, _ := setUpImmich(t)
	fake.Lock()
	fake.HEIC = map[string]bool{immichBeach: true}
	fake.Unlock()
	base := fmt.Sprintf("/api/persons/%d/immich", anna.ID)
	c.call("PUT", base, map[string]string{"immichPersonId": immichAnna}, http.StatusOK, nil)
	var imp addResults
	c.call("POST", base+"/add", map[string]any{"assetIds": []string{immichBeach}, "copy": true}, http.StatusOK, &imp)
	if len(imp.Results) != 1 || !imp.Results[0].Preview || imp.Results[0].MediaID == 0 || imp.Results[0].Linked {
		t.Fatalf("copy: %+v", imp)
	}
	var m store.Media
	c.call("GET", fmt.Sprintf("/api/media/%d", imp.Results[0].MediaID), nil, http.StatusOK, &m)
	if m.Mime != "image/jpeg" || m.OriginalName != "beach.jpg" || len(m.Regions) != 1 || m.Kind != "image" || m.Storage != store.StorageFile {
		t.Errorf("medium: %+v", m)
	}
}

// A linked HEIC photo is shown and downloaded as Immich's JPEG preview.
func TestImmichLinkedHEICIsServedAsPreview(t *testing.T) {
	c, fake, anna, _ := setUpImmich(t)
	fake.Lock()
	fake.HEIC = map[string]bool{immichBeach: true}
	fake.Unlock()
	m := linkBeach(t, c, anna)
	if m.Mime != "image/jpeg" || m.OriginalName != "beach.heic" {
		t.Errorf("medium: %+v", m)
	}
	resp := c.raw("GET", fmt.Sprintf("/api/media/%d/file?download=1", m.ID))
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/jpeg" || !strings.Contains(resp.Header.Get("Content-Disposition"), `"beach.jpg"`) {
		t.Errorf("file: %d %v", resp.StatusCode, resp.Header)
	}
}

type addResults struct {
	Results []immichAddResult `json:"results"`
}

// linkBeach links Anna to Immich and adds the beach photo, linked.
func linkBeach(t *testing.T, c *client, anna store.Person) store.Media {
	t.Helper()
	base := fmt.Sprintf("/api/persons/%d/immich", anna.ID)
	c.call("PUT", base, map[string]string{"immichPersonId": immichAnna}, http.StatusOK, nil)
	var res addResults
	c.call("POST", base+"/add", map[string]any{"assetIds": []string{immichBeach}}, http.StatusOK, &res)
	if len(res.Results) != 1 || !res.Results[0].Linked {
		t.Fatalf("link: %+v", res)
	}
	var m store.Media
	c.call("GET", fmt.Sprintf("/api/media/%d", res.Results[0].MediaID), nil, http.StatusOK, &m)
	return m
}

func (c *client) raw(method, path string) *http.Response {
	c.t.Helper()
	req, err := http.NewRequest(method, c.base+path, nil)
	if err != nil {
		c.t.Fatal(err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	return resp
}

func immichDown(fake *immichtest.Server) {
	fake.Lock()
	fake.Handler = func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }
	fake.Unlock()
}

// A linked photo keeps no file in GoTree: thumbnails and the original come
// from Immich, small thumbnails are cached, and when Immich is gone the
// photo says so without breaking anything else.
func TestImmichLinkedPhotosComeFromImmich(t *testing.T) {
	c, fake, anna, _ := setUpImmich(t)
	srv := testServers[httptestServerOf(c)]
	m := linkBeach(t, c, anna)
	if files := storedFiles(t, srv); len(files) != 0 {
		t.Errorf("linking stored files: %v", files)
	}
	var list []store.MediaRef
	c.call("GET", "/api/media", nil, http.StatusOK, &list)
	if len(list) != 1 || list[0].Storage != store.StorageImmich {
		t.Errorf("library: %+v", list)
	}

	thumb := fmt.Sprintf("/api/media/%d/thumb?size=256", m.ID)
	if resp := c.raw("GET", thumb); resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/jpeg" {
		t.Fatalf("thumb: %d", resp.StatusCode)
	}
	calls := fake.Calls("/api/assets/" + immichBeach + "/thumbnail")
	c.raw("GET", thumb)
	if fake.Calls("/api/assets/"+immichBeach+"/thumbnail") != calls {
		t.Error("a small thumbnail was fetched from Immich again")
	}
	if status, _ := c.do("GET", fmt.Sprintf("/api/media/%d/thumb?size=1024", m.ID), nil); status != http.StatusOK {
		t.Errorf("large view: %d", status)
	}
	if resp := c.raw("GET", fmt.Sprintf("/api/media/%d/file", m.ID)); resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/jpeg" {
		t.Errorf("original: %d %v", resp.StatusCode, resp.Header)
	}

	immichDown(fake)
	if status, _ := c.do("GET", thumb, nil); status != http.StatusOK {
		t.Errorf("cached thumbnail while Immich is down: %d", status)
	}
	for _, path := range []string{fmt.Sprintf("/api/media/%d/thumb?size=1024", m.ID), fmt.Sprintf("/api/media/%d/file", m.ID)} {
		status, raw := c.do("GET", path, nil)
		if status != http.StatusBadGateway || immichCode(t, raw).Code != "immich_error" {
			t.Errorf("%s while Immich is down: %d %s", path, status, raw)
		}
	}
	c.call("GET", fmt.Sprintf("/api/media/%d", m.ID), nil, http.StatusOK, nil)
	c.call("GET", fmt.Sprintf("/api/persons/%d", anna.ID), nil, http.StatusOK, nil)

	// Deleted in Immich: not found, and the photo can still be unlinked.
	fake.Lock()
	fake.Handler = nil
	fake.Assets = fake.Assets[1:]
	fake.Unlock()
	status, raw := c.do("GET", fmt.Sprintf("/api/media/%d/thumb?size=1024", m.ID), nil)
	if status != http.StatusNotFound || immichCode(t, raw).Code != "immich_not_found" {
		t.Errorf("deleted in Immich: %d %s", status, raw)
	}
	before := fake.Calls("/api/assets/" + immichBeach)
	c.call("DELETE", fmt.Sprintf("/api/media/%d", m.ID), nil, http.StatusNoContent, nil)
	if files := storedFiles(t, srv); len(files) != 0 {
		t.Errorf("cached thumbnails left after unlinking: %v", files)
	}
	if fake.Calls("/api/assets/"+immichBeach) != before {
		t.Error("unlinking talked to Immich")
	}
}

// storedFiles lists everything below the media root but the store's own
// tmp/ directory. It matches paths relative to the root because the root
// itself usually lives below /tmp.
func storedFiles(t *testing.T, srv *Server) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(srv.Files.Root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(srv.Files.Root, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			if rel == "tmp" {
				return filepath.SkipDir
			}
			return nil
		}
		out = append(out, rel)
		return nil
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return out
}

func TestImmichConvertLinkedPhotoToCopy(t *testing.T) {
	c, fake, anna, _ := setUpImmich(t)
	srv := testServers[httptestServerOf(c)]
	m := linkBeach(t, c, anna)
	c.call("GET", fmt.Sprintf("/api/media/%d/thumb?size=256", m.ID), nil, http.StatusOK, nil)
	linkKey := linkKeyOf(t, srv, m.ID)
	var res copyLinkedResult
	c.call("POST", fmt.Sprintf("/api/immich/media/%d/copy", m.ID), nil, http.StatusOK, &res)
	if res.Media.ID != m.ID || res.Media.Linked() || res.Preview || len(res.Media.Regions) != len(m.Regions) || res.Media.Mime != "image/jpeg" {
		t.Fatalf("copy: %+v", res)
	}
	for _, f := range storedFiles(t, srv) {
		if strings.Contains(f, linkKey) {
			t.Errorf("thumbnail cached while linked is left: %s", f)
		}
	}
	c.call("POST", fmt.Sprintf("/api/immich/media/%d/copy", m.ID), nil, http.StatusUnprocessableEntity, nil)

	// The copy no longer needs Immich.
	immichDown(fake)
	for _, path := range []string{fmt.Sprintf("/api/media/%d/thumb?size=1024", m.ID), fmt.Sprintf("/api/media/%d/file", m.ID)} {
		if status, _ := c.do("GET", path, nil); status != http.StatusOK {
			t.Errorf("%s of a copy while Immich is down: %d", path, status)
		}
	}
	var page immichPhotoPage
	fake.Lock()
	fake.Handler = nil
	fake.Unlock()
	c.call("GET", fmt.Sprintf("/api/persons/%d/immich/assets", anna.ID), nil, http.StatusOK, &page)
	for _, p := range page.Photos {
		if p.ID == immichBeach && (p.MediaID == nil || p.Linked) {
			t.Errorf("grid after the copy: %+v", p)
		}
	}
}

func linkKeyOf(t *testing.T, srv *Server, id int64) string {
	t.Helper()
	var key string
	if err := srv.Store.DB.QueryRow(`SELECT sha256 FROM media WHERE id = ?`, id).Scan(&key); err != nil {
		t.Fatal(err)
	}
	return key
}

// Adding a linked photo again with "keep a copy" turns the link into the
// copy rather than adding the photo twice.
func TestImmichAddCopyOfLinkedPhoto(t *testing.T) {
	c, _, anna, _ := setUpImmich(t)
	srv := testServers[httptestServerOf(c)]
	m := linkBeach(t, c, anna)
	c.call("GET", fmt.Sprintf("/api/media/%d/thumb?size=256", m.ID), nil, http.StatusOK, nil)
	linkKey := linkKeyOf(t, srv, m.ID)
	var res addResults
	c.call("POST", fmt.Sprintf("/api/persons/%d/immich/add", anna.ID), map[string]any{"assetIds": []string{immichBeach}, "copy": true}, http.StatusOK, &res)
	if len(res.Results) != 1 || res.Results[0].MediaID != m.ID || res.Results[0].Linked || res.Results[0].Created {
		t.Fatalf("copy of a linked photo: %+v", res)
	}
	var list []store.MediaRef
	c.call("GET", "/api/media", nil, http.StatusOK, &list)
	if len(list) != 1 || list[0].Storage != store.StorageFile {
		t.Errorf("library: %+v", list)
	}
	for _, f := range storedFiles(t, srv) {
		if strings.Contains(f, linkKey) {
			t.Errorf("thumbnail cached while linked is left: %s", f)
		}
	}
}

// The portrait from an Immich face is kept as a small file, so tree cards
// show it while Immich is offline.
func TestImmichPortraitShowsWhileImmichIsDown(t *testing.T) {
	c, fake, anna, _ := setUpImmich(t)
	base := fmt.Sprintf("/api/persons/%d/immich", anna.ID)
	c.call("PUT", base, map[string]string{"immichPersonId": immichAnna}, http.StatusOK, nil)
	var p store.Person
	c.call("POST", base+"/portrait", map[string]string{"assetId": immichBeach}, http.StatusOK, &p)
	if p.Portrait == nil || p.Portrait.RegionID == nil {
		t.Fatalf("portrait: %+v", p.Portrait)
	}
	var m store.Media
	c.call("GET", fmt.Sprintf("/api/media/%d", p.Portrait.MediaID), nil, http.StatusOK, &m)
	if !m.Linked() {
		t.Errorf("the portrait photo is not linked: %+v", m)
	}
	immichDown(fake)
	for _, size := range []int{128, 256} {
		path := fmt.Sprintf("/api/media/%d/thumb?size=%d&region=%d", m.ID, size, *p.Portrait.RegionID)
		if status, raw := c.do("GET", path, nil); status != http.StatusOK {
			t.Errorf("portrait %d while Immich is down: %d %s", size, status, raw)
		}
	}
}

// A share link shows the portrait of someone it shows in full through
// GoTree, also when the photo is linked from Immich, and nothing of Immich
// reaches the visitor.
func TestShareLinksShowLinkedPortraits(t *testing.T) {
	c, fake, anna, karl := setUpImmich(t)
	for _, q := range []struct {
		person store.Person
		immich string
	}{{anna, immichAnna}, {karl, immichKarl}} {
		base := fmt.Sprintf("/api/persons/%d/immich", q.person.ID)
		c.call("PUT", base, map[string]string{"immichPersonId": q.immich}, http.StatusOK, nil)
	}
	c.call("POST", fmt.Sprintf("/api/persons/%d/immich/portrait", anna.ID), map[string]string{"assetId": immichBeach}, http.StatusOK, nil)
	var res addResults
	c.call("POST", fmt.Sprintf("/api/persons/%d/immich/add", karl.ID), map[string]any{"assetIds": []string{immichKarls}}, http.StatusOK, &res)
	c.call("PUT", fmt.Sprintf("/api/persons/%d/portrait", karl.ID), map[string]any{"mediaId": res.Results[0].MediaID}, http.StatusOK, nil)
	// Karl is living; a names-only link shows his name only.
	srv := testServers[httptestServerOf(c)]
	if _, err := srv.Store.DB.Exec(`UPDATE persons SET is_living = CASE id WHEN ? THEN 1 ELSE 0 END`, karl.ID); err != nil {
		t.Fatal(err)
	}
	var link store.ShareLink
	c.call("POST", "/api/share-links", map[string]any{"label": "All", "scope": "tree", "privacy": "living_names", "expiresOn": ""}, http.StatusCreated, &link)
	visitor := newClient(t, httptestServerOf(c))
	share := "/api/share/" + link.Token

	var shown store.PersonDetail
	visitor.call("GET", share+fmt.Sprintf("/persons/%d", anna.ID), nil, http.StatusOK, &shown)
	if shown.Portrait == nil {
		t.Errorf("a person shown in full has no portrait: %+v", shown)
	}
	resp := visitor.raw("GET", share+fmt.Sprintf("/persons/%d/portrait?size=128", anna.ID))
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/jpeg" {
		t.Errorf("portrait: %d %v", resp.StatusCode, resp.Header)
	}
	visitor.call("GET", share+fmt.Sprintf("/persons/%d", karl.ID), nil, http.StatusOK, &shown)
	if shown.Portrait != nil {
		t.Errorf("a names-only person shows a portrait: %+v", shown.Portrait)
	}
	if status, _ := visitor.do("GET", share+fmt.Sprintf("/persons/%d/portrait", karl.ID), nil); status != http.StatusNotFound {
		t.Errorf("portrait of a names-only person: %d", status)
	}
	// Linked media are not reachable by id, and an outage reads as missing.
	for _, path := range []string{share + fmt.Sprintf("/media/%d/thumb", res.Results[0].MediaID), fmt.Sprintf("/api/media/%d/thumb", res.Results[0].MediaID)} {
		if status, _ := visitor.do("GET", path, nil); status != http.StatusNotFound && status != http.StatusUnauthorized {
			t.Errorf("%s: %d", path, status)
		}
	}
	if _, err := srv.Store.DB.Exec(`UPDATE persons SET is_living = 0`); err != nil {
		t.Fatal(err)
	}
	immichDown(fake)
	status, raw := visitor.do("GET", share+fmt.Sprintf("/persons/%d/portrait", karl.ID), nil)
	if status != http.StatusNotFound || strings.Contains(strings.ToLower(string(raw)), "immich") || strings.Contains(string(raw), fake.URL) {
		t.Errorf("outage seen by a visitor: %d %s", status, raw)
	}
	if status, _ := visitor.do("GET", share+fmt.Sprintf("/persons/%d/portrait", anna.ID), nil); status != http.StatusOK {
		t.Errorf("kept face crop while Immich is down: %d", status)
	}
}

// Once a person is unlinked or deleted, the photos listed for them are no
// longer previewable through GoTree.
func TestImmichPreviewsEndWithTheLink(t *testing.T) {
	const garden = "aaaaaaaa-0000-4000-8000-000000000002"
	c, _, anna, _ := setUpImmich(t)
	base := fmt.Sprintf("/api/persons/%d/immich", anna.ID)
	for _, gone := range []string{"unlink", "delete"} {
		c.call("PUT", base, map[string]string{"immichPersonId": immichAnna}, http.StatusOK, nil)
		c.call("GET", base+"/assets", nil, http.StatusOK, nil)
		if status, _ := c.do("GET", "/api/immich/assets/"+garden+"/preview", nil); status != http.StatusOK {
			t.Fatalf("preview while linked: %d", status)
		}
		if gone == "unlink" {
			c.call("DELETE", base, nil, http.StatusNoContent, nil)
		} else {
			c.call("DELETE", fmt.Sprintf("/api/persons/%d", anna.ID), nil, http.StatusNoContent, nil)
		}
		if status, _ := c.do("GET", "/api/immich/assets/"+garden+"/preview", nil); status != http.StatusNotFound {
			t.Errorf("preview after %s: %d", gone, status)
		}
	}
}

// An owner who is no administrator could otherwise point the server at
// internal hosts and read from the test result which ones answer.
func TestOnlyAdminsChooseTheImmichAddress(t *testing.T) {
	c, fake, _, _ := setUpImmich(t)
	temp := generatedPassword(t)
	c.call("POST", "/api/users", map[string]any{"username": "olga", "password": temp, "treeRole": "owner"}, http.StatusCreated, nil)
	olga := signInAndChange(t, httptestServerOf(c), "olga", temp)

	var v immichSettingsView
	olga.call("GET", "/api/immich/settings", nil, http.StatusOK, &v)
	if !v.CanManage || v.CanChangeURL || v.URL != fake.URL {
		t.Errorf("owner view: %+v", v)
	}
	var errBody errorBody
	olga.call("PUT", "/api/immich/settings", map[string]string{"url": "http://127.0.0.1:6379", "apiKey": "x"}, http.StatusForbidden, &errBody)
	if errBody.Fields["url"] == "" {
		t.Errorf("owner changes the address: %+v", errBody)
	}
	olga.call("PUT", "/api/immich/settings", map[string]string{"url": fake.URL, "apiKey": immichtest.Key}, http.StatusOK, nil)
	olga.call("POST", "/api/immich/test", nil, http.StatusOK, nil)
	olga.call("DELETE", "/api/immich/settings", nil, http.StatusNoContent, nil)
	olga.call("PUT", "/api/immich/settings", map[string]string{"url": fake.URL, "apiKey": immichtest.Key}, http.StatusForbidden, nil)

	c.call("GET", "/api/immich/settings", nil, http.StatusOK, &v)
	if !v.CanChangeURL {
		t.Errorf("admin view: %+v", v)
	}
	c.call("PUT", "/api/immich/settings", map[string]string{"url": fake.URL, "apiKey": immichtest.Key}, http.StatusOK, nil)
}

// Requests for the same thumbnail share one render; the first request
// going away must not fail the others waiting for it.
func TestCancelledThumbnailRequestSparesTheOthers(t *testing.T) {
	c, fake, anna, _ := setUpImmich(t)
	m := linkBeach(t, c, anna)
	started, release := make(chan struct{}, 4), make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	fake.Lock()
	fake.Handler = func(w http.ResponseWriter, _ *http.Request) {
		started <- struct{}{}
		<-release
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(immichtest.JPEG(200, 150, 1))
	}
	fake.Unlock()
	thumb := c.base + fmt.Sprintf("/api/media/%d/thumb?size=256", m.ID)
	get := func(ctx context.Context) (int, error) {
		req, err := http.NewRequestWithContext(ctx, "GET", thumb, nil)
		if err != nil {
			return 0, err
		}
		resp, err := c.http.Do(req)
		if err != nil {
			return 0, err
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		return resp.StatusCode, nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	first := make(chan error, 1)
	go func() { _, err := get(ctx); first <- err }()
	<-started
	second := make(chan int, 1)
	go func() { status, _ := get(context.Background()); second <- status }()
	time.Sleep(100 * time.Millisecond)
	cancel()
	<-first
	time.Sleep(100 * time.Millisecond)
	close(release)
	if status := <-second; status != http.StatusOK {
		t.Errorf("the waiting request: %d", status)
	}
}

// An original Immich sends without its length is not cut off at the
// upload limit, and one Immich stops sending is not served as complete.
func TestLinkedOriginalsAreNeverServedTruncated(t *testing.T) {
	c, fake, anna, _ := setUpImmich(t)
	m := linkBeach(t, c, anna)
	preview := immichtest.JPEG(200, 150, 9)
	var original []byte
	announce, cut := false, false
	fake.Lock()
	fake.Handler = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/jpeg")
		if !strings.HasSuffix(r.URL.Path, "/original") {
			_, _ = w.Write(preview)
			return
		}
		fake.Lock()
		data, announce, cut := original, announce, cut
		fake.Unlock()
		if announce {
			w.Header().Set("Content-Length", fmt.Sprint(len(data)))
		}
		w.(http.Flusher).Flush()
		if cut {
			_, _ = w.Write(data[:len(data)/2])
			w.(http.Flusher).Flush()
			panic(http.ErrAbortHandler)
		}
		_, _ = w.Write(data)
	}
	fake.Unlock()
	setOriginal := func(data []byte, sized, broken bool) {
		fake.Lock()
		original, announce, cut = data, sized, broken
		fake.Unlock()
	}
	file := c.base + fmt.Sprintf("/api/media/%d/file", m.ID)
	get := func() (*http.Response, []byte, error) {
		resp, err := c.http.Get(file)
		if err != nil {
			return nil, nil, err
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		return resp, body, err
	}

	setOriginal(append(immichtest.JPEG(400, 300, 1), make([]byte, 3<<20)...), false, false)
	resp, body, err := get()
	if err != nil || resp.StatusCode != http.StatusOK || !bytes.Equal(body, preview) {
		t.Errorf("unsized original over the limit: %v, %d bytes, want the %d byte preview", err, len(body), len(preview))
	}

	data := immichtest.JPEG(400, 300, 1)
	setOriginal(data, false, false)
	resp, body, err = get()
	if err != nil || resp.StatusCode != http.StatusOK || !bytes.Equal(body, data) || resp.ContentLength != int64(len(data)) {
		t.Errorf("unsized original: %v, %d bytes of %d, length %d", err, len(body), len(data), resp.ContentLength)
	}

	for _, sized := range []bool{false, true} {
		setOriginal(data, sized, true)
		if resp, body, err = get(); err == nil && resp.StatusCode == http.StatusOK {
			t.Errorf("an original cut short by Immich (sized %v) was served complete: %d bytes", sized, len(body))
		}
	}
}

// A photo copied from Immich stays held until it is recorded, so a
// cleanup meanwhile cannot delete it, and is deleted when not recorded.
func TestImmichCopyIsHeldUntilRecorded(t *testing.T) {
	c, _, _, _ := setUpImmich(t)
	srv := testServers[httptestServerOf(c)]
	a := store.Actor{TreeID: 1, UserID: 1}
	cl, err := srv.immichClient(t.Context(), a)
	if err != nil {
		t.Fatal(err)
	}
	as, err := cl.Asset(t.Context(), immichKarls)
	if err != nil {
		t.Fatal(err)
	}
	nm, release, _, err := srv.fetchImmichFile(t.Context(), cl, as)
	if err != nil {
		t.Fatal(err)
	}
	path, _ := srv.Files.Path(nm.SHA256)
	srv.removeFiles(nm.SHA256)
	if _, err := os.Stat(path); err != nil {
		t.Errorf("the held copy was deleted: %v", err)
	}
	srv.releaseFile(nm.SHA256, release)
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the copy nobody recorded is left: %v", err)
	}
}
