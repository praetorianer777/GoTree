package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/praetorianer777/gotree/internal/store"
)

func jpegBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, w, h)), nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// upload sends one file and returns the status and body.
func (c *client) upload(path, name string, data []byte) (int, []byte) {
	c.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("file", name)
	if err != nil {
		c.t.Fatal(err)
	}
	if _, err := fw.Write(data); err != nil {
		c.t.Fatal(err)
	}
	mw.Close()
	req, _ := http.NewRequest("POST", c.base+path, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, out
}

func TestMediaUpload(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	srv := testServers[ts]

	var anna store.Person
	c.call("POST", "/api/persons", map[string]any{"givenNames": "Anna"}, http.StatusCreated, &anna)

	photo := jpegBytes(t, 300, 200)
	status, body := c.upload(fmt.Sprintf("/api/media?entityType=person&entityId=%d", anna.ID), "Hochzeit 1950.jpg", photo)
	if status != http.StatusCreated {
		t.Fatalf("upload: %d %s", status, body)
	}
	var m store.Media
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatal(err)
	}
	if m.Kind != "image" || m.Mime != "image/jpeg" || *m.Width != 300 || *m.Height != 200 || m.Title != "Hochzeit 1950" || len(m.Links) != 1 {
		t.Errorf("media: %+v", m)
	}

	// The same bytes again: same record, 200 instead of 201.
	status, body = c.upload("/api/media", "copy.jpg", photo)
	var again store.Media
	_ = json.Unmarshal(body, &again)
	if status != http.StatusOK || again.ID != m.ID {
		t.Errorf("duplicate upload: %d %+v", status, again)
	}

	if status, _ := c.upload("/api/media", "evil.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)); status != http.StatusUnsupportedMediaType {
		t.Errorf("svg: status %d, want 415", status)
	}
	if status, _ := c.upload("/api/media", "big.jpg", append(jpegBytes(t, 8, 8), make([]byte, 2<<20)...)); status != http.StatusRequestEntityTooLarge {
		t.Errorf("too large: status %d, want 413", status)
	}

	// The original, with headers that keep it inert, and a range request.
	resp, err := c.http.Get(fmt.Sprintf("%s/api/media/%d/file", c.base, m.ID))
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !bytes.Equal(got, photo) || resp.Header.Get("Content-Type") != "image/jpeg" ||
		!strings.Contains(resp.Header.Get("Content-Security-Policy"), "sandbox") || resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("file response: %d bytes, headers %v", len(got), resp.Header)
	}
	// Access can change while the URL stays the same, so the browser has to
	// ask every time; an unchanged file costs a 304.
	if cc := resp.Header.Get("Cache-Control"); cc != "private, no-cache" {
		t.Errorf("file Cache-Control %q, want private, no-cache", cc)
	}
	etag := resp.Header.Get("ETag")
	if etag == "" {
		t.Fatal("file has no ETag")
	}
	req, _ := http.NewRequest("GET", fmt.Sprintf("%s/api/media/%d/file", c.base, m.ID), nil)
	req.Header.Set("If-None-Match", etag)
	resp, err = c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotModified {
		t.Errorf("revalidation: %d, want 304", resp.StatusCode)
	}
	req, _ = http.NewRequest("GET", fmt.Sprintf("%s/api/media/%d/file", c.base, m.ID), nil)
	req.Header.Set("Range", "bytes=0-9")
	resp, err = c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	part, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent || len(part) != 10 {
		t.Errorf("range: %d, %d bytes", resp.StatusCode, len(part))
	}

	resp, err = c.http.Get(fmt.Sprintf("%s/api/media/%d/thumb?size=128", c.base, m.ID))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := jpeg.DecodeConfig(resp.Body)
	resp.Body.Close()
	if err != nil || cfg.Width != 128 || cfg.Height != 85 {
		t.Errorf("thumb: %+v %v", cfg, err)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "private, no-cache" {
		t.Errorf("thumb Cache-Control %q, want private, no-cache", cc)
	}
	req, _ = http.NewRequest("GET", fmt.Sprintf("%s/api/media/%d/thumb?size=128", c.base, m.ID), nil)
	req.Header.Set("If-Modified-Since", resp.Header.Get("Last-Modified"))
	resp, err = c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotModified {
		t.Errorf("thumb revalidation: %d, want 304", resp.StatusCode)
	}

	// Face tag and portrait.
	c.call("POST", fmt.Sprintf("/api/media/%d/regions", m.ID), map[string]any{"personId": anna.ID, "x": 0.1, "y": 0.1, "w": 0.3, "h": 0.4}, http.StatusCreated, &m)
	rid := m.Regions[0].ID
	var p store.Person
	c.call("PUT", fmt.Sprintf("/api/persons/%d/portrait", anna.ID), map[string]any{"mediaId": m.ID, "regionId": rid}, http.StatusOK, &p)
	if p.Portrait == nil || *p.Portrait.RegionID != rid {
		t.Errorf("portrait: %+v", p.Portrait)
	}
	resp, err = c.http.Get(fmt.Sprintf("%s/api/media/%d/thumb?size=128&region=%d", c.base, m.ID, rid))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("cropped thumb: %d", resp.StatusCode)
	}

	var gallery []store.MediaRef
	c.call("GET", fmt.Sprintf("/api/media?entityType=person&entityId=%d", anna.ID), nil, http.StatusOK, &gallery)
	if len(gallery) != 1 {
		t.Errorf("gallery: %+v", gallery)
	}

	// Deleting the only use removes the file from disk.
	var sha string
	if err := srv.Store.DB.QueryRow(`SELECT sha256 FROM media WHERE id = ?`, m.ID).Scan(&sha); err != nil {
		t.Fatal(err)
	}
	path, _ := srv.Files.Path(sha)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("file should exist before delete: %v", err)
	}
	c.call("DELETE", fmt.Sprintf("/api/media/%d", m.ID), nil, http.StatusNoContent, nil)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("file still on disk after delete: %v", err)
	}
	c.call("GET", fmt.Sprintf("/api/media/%d/file", m.ID), nil, http.StatusNotFound, nil)
}

func TestHEICUploadIsRefusedClearly(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	heic := []byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00mif1heic\x00\x00\x00\x00")
	status, body := c.upload("/api/media", "IMG_0001.HEIC", heic)
	if status != http.StatusUnsupportedMediaType || !strings.Contains(string(body), "HEIC") {
		t.Errorf("heic: %d %s", status, body)
	}
	var list []store.MediaRef
	c.call("GET", "/api/media", nil, http.StatusOK, &list)
	if len(list) != 0 {
		t.Errorf("a HEIC photo was kept as %+v", list)
	}
}

// Deleting a medium must not delete its file while an upload of the same
// bytes holds it, or that upload records a medium without a file.
func TestDeleteMediaSparesAFileBeingUploaded(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	srv := testServers[ts]
	photo := jpegBytes(t, 40, 30)
	var m store.Media
	status, body := c.upload("/api/media", "photo.jpg", photo)
	if status != http.StatusCreated {
		t.Fatalf("upload: %d %s", status, body)
	}
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatal(err)
	}
	held, release, err := srv.Files.SaveHeld(bytes.NewReader(photo), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	path, _ := srv.Files.Path(held.SHA256)
	c.call("DELETE", fmt.Sprintf("/api/media/%d", m.ID), nil, http.StatusNoContent, nil)
	if _, err := os.Stat(path); err != nil {
		t.Errorf("the held file was deleted: %v", err)
	}
	release()

	// A medium recorded after the delete listed the file as unused keeps it.
	status, body = c.upload("/api/media", "again.jpg", photo)
	if status != http.StatusCreated {
		t.Fatalf("upload again: %d %s", status, body)
	}
	srv.removeFiles(held.SHA256)
	if _, err := os.Stat(path); err != nil {
		t.Errorf("a file in use was deleted: %v", err)
	}
}
