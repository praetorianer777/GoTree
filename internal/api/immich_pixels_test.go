package api

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/praetorianer777/gotree/internal/store"
)

// An original over the pixel limit is not kept; Immich's preview is
// copied in its place, and the original leaves no file behind.
func TestImmichCopyOfAPixelBombKeepsThePreview(t *testing.T) {
	c, fake, anna, _ := setUpImmich(t)
	srv := testServers[httptestServerOf(c)]
	fake.Lock()
	fake.Originals = map[string][]byte{immichBeach: pngClaiming(t, 30000, 30000)}
	fake.Unlock()

	base := fmt.Sprintf("/api/persons/%d/immich", anna.ID)
	c.call("PUT", base, map[string]string{"immichPersonId": immichAnna}, http.StatusOK, nil)
	var res addResults
	c.call("POST", base+"/add", map[string]any{"assetIds": []string{immichBeach}, "copy": true}, http.StatusOK, &res)
	if len(res.Results) != 1 || res.Results[0].Code != "" || !res.Results[0].Preview || res.Results[0].Linked {
		t.Fatalf("add: %+v", res)
	}
	var m store.Media
	c.call("GET", fmt.Sprintf("/api/media/%d", res.Results[0].MediaID), nil, http.StatusOK, &m)
	if m.Mime != "image/jpeg" || m.Width == nil || *m.Width != 200 {
		t.Errorf("medium: %+v", m)
	}
	if files := originals(t, srv); len(files) != 1 {
		t.Errorf("stored files: %v", files)
	}
}

// When even the preview is over the pixel limit, adding the photo fails
// with a code the browser translates, and nothing is kept.
func TestImmichAddRefusesAPixelBomb(t *testing.T) {
	c, fake, anna, _ := setUpImmich(t)
	srv := testServers[httptestServerOf(c)]
	fake.Lock()
	fake.Originals = map[string][]byte{immichBeach: pngClaiming(t, 30000, 30000)}
	fake.Previews = map[string][]byte{immichBeach: pngClaiming(t, 30000, 30000)}
	fake.Unlock()

	base := fmt.Sprintf("/api/persons/%d/immich", anna.ID)
	c.call("PUT", base, map[string]string{"immichPersonId": immichAnna}, http.StatusOK, nil)
	var res addResults
	c.call("POST", base+"/add", map[string]any{"assetIds": []string{immichBeach}, "copy": true}, http.StatusOK, &res)
	if len(res.Results) != 1 || res.Results[0].Code != "image_too_many_pixels" || res.Results[0].MediaID != 0 {
		t.Fatalf("add: %+v", res)
	}
	var list []store.MediaRef
	c.call("GET", "/api/media", nil, http.StatusOK, &list)
	if len(list) != 0 {
		t.Errorf("library: %+v", list)
	}
	if files := originals(t, srv); len(files) != 0 {
		t.Errorf("refused photo left files: %v", files)
	}
}

// Keeping a copy of a linked photo over the pixel limit is refused with
// 422 like an upload, and the photo stays linked.
func TestImmichCopyLinkedRefusesAPixelBomb(t *testing.T) {
	c, fake, anna, _ := setUpImmich(t)
	srv := testServers[httptestServerOf(c)]
	m := linkBeach(t, c, anna)
	fake.Lock()
	fake.Originals = map[string][]byte{immichBeach: pngClaiming(t, 30000, 30000)}
	fake.Previews = map[string][]byte{immichBeach: pngClaiming(t, 30000, 30000)}
	fake.Unlock()

	status, body := c.do("POST", fmt.Sprintf("/api/immich/media/%d/copy", m.ID), nil)
	if status != http.StatusUnprocessableEntity || immichCode(t, body).Code != "image_too_many_pixels" {
		t.Fatalf("copy: %d %s", status, body)
	}
	var after store.Media
	c.call("GET", fmt.Sprintf("/api/media/%d", m.ID), nil, http.StatusOK, &after)
	if !after.Linked() {
		t.Errorf("medium after the refused copy: %+v", after)
	}
	if files := originals(t, srv); len(files) != 0 {
		t.Errorf("refused copy left files: %v", files)
	}
}
