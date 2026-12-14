package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/praetorianer777/gotree/internal/db"
	"github.com/praetorianer777/gotree/internal/media"
	"github.com/praetorianer777/gotree/internal/store"
)

func newServer(t *testing.T, frontend fstest.MapFS) *httptest.Server {
	t.Helper()
	conn, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	s := &Server{
		Store:     store.New(conn),
		Files:     media.Files{Root: filepath.Join(t.TempDir(), "media")},
		MaxUpload: 1 << 20,
		Version:   "1.2.3",
		Frontend:  frontend,
		Log:       slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	ts := httptest.NewServer(s.Handler())
	testServers[ts] = s
	t.Cleanup(func() {
		ts.Close()
		delete(testServers, ts)
	})
	return ts
}

// testServers gives tests access to the Server behind a test server, e.g.
// to change data directly in the database.
var testServers = map[*httptest.Server]*Server{}

func get(t *testing.T, url string) (*http.Response, string) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, string(body)
}

var builtFrontend = fstest.MapFS{
	"index.html":           {Data: []byte("<!doctype html><title>GoTree</title>")},
	"assets/index-abc1.js": {Data: []byte("console.log(1)")},
	"manifest.webmanifest": {Data: []byte("{}")},
	"icons/icon-192.png":   {Data: []byte("png")},
}

func TestHealth(t *testing.T) {
	ts := newServer(t, builtFrontend)
	resp, body := get(t, ts.URL+"/api/health")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d: %s", resp.StatusCode, body)
	}
	var got healthResponse
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	want := healthResponse{Status: "ok", Version: "1.2.3", Database: "ok"}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if cc := resp.Header.Get("Cache-Control"); !strings.Contains(cc, "no-cache") {
		t.Errorf("API responses must not be cached, got Cache-Control %q", cc)
	}
}

func TestUnknownAPIRouteIsJSON404(t *testing.T) {
	ts := newServer(t, builtFrontend)
	resp, body := get(t, ts.URL+"/api/nope")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status %d, want 404", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type %q, want application/json", ct)
	}
	if !strings.Contains(body, `"error"`) {
		t.Errorf("body %q has no error field", body)
	}
}

func TestSPA(t *testing.T) {
	ts := newServer(t, builtFrontend)
	tests := []struct {
		path        string
		wantStatus  int
		wantBody    string
		wantCaching string
	}{
		{"/", http.StatusOK, "<title>GoTree</title>", "no-cache"},
		{"/people/42", http.StatusOK, "<title>GoTree</title>", "no-cache"},
		{"/assets/index-abc1.js", http.StatusOK, "console.log", "immutable"},
		{"/manifest.webmanifest", http.StatusOK, "{}", "no-cache"},
		{"/icons/icon-192.png", http.StatusOK, "png", "no-cache"},
		{"/assets/missing.js", http.StatusNotFound, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			resp, body := get(t, ts.URL+tt.path)
			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status %d, want %d", resp.StatusCode, tt.wantStatus)
			}
			if !strings.Contains(body, tt.wantBody) {
				t.Errorf("body %q does not contain %q", body, tt.wantBody)
			}
			if cc := resp.Header.Get("Cache-Control"); !strings.Contains(cc, tt.wantCaching) {
				t.Errorf("Cache-Control %q does not contain %q", cc, tt.wantCaching)
			}
			if resp.Header.Get("X-Content-Type-Options") != "nosniff" {
				t.Error("security headers missing")
			}
		})
	}
}

func TestContentSecurityPolicy(t *testing.T) {
	ts := newServer(t, builtFrontend)
	for _, path := range []string{"/", "/map", "/share/abc"} {
		resp, _ := get(t, ts.URL+path)
		csp := resp.Header.Get("Content-Security-Policy")
		for _, want := range []string{"script-src 'self';", "https://tile.openstreetmap.org", "media-src 'self' blob:", "frame-ancestors 'none'", "object-src 'none'"} {
			if !strings.Contains(csp, want) {
				t.Errorf("%s: Content-Security-Policy %q lacks %q", path, csp, want)
			}
		}
		if strings.Contains(csp, "unsafe-eval") || strings.Contains(csp, "script-src 'self' 'unsafe-inline'") {
			t.Errorf("%s: scripts must not be allowed inline: %q", path, csp)
		}
	}
}

func TestStrictTransportSecurity(t *testing.T) {
	ts := newServer(t, builtFrontend)
	resp, _ := get(t, ts.URL+"/")
	if hsts := resp.Header.Get("Strict-Transport-Security"); hsts != "" {
		t.Errorf("plain HTTP must not pin HTTPS, got %q", hsts)
	}
	req, err := http.NewRequest("GET", ts.URL+"/api/health", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Forwarded-Proto", "https")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if hsts := resp.Header.Get("Strict-Transport-Security"); !strings.Contains(hsts, "max-age=") {
		t.Errorf("behind a TLS proxy, got Strict-Transport-Security %q", hsts)
	}
}

func TestLogoutClearsCache(t *testing.T) {
	ts := newServer(t, builtFrontend)
	resp := newClient(t, ts).raw("POST", "/api/auth/logout")
	if got := resp.Header.Get("Clear-Site-Data"); got != `"cache"` {
		t.Errorf("Clear-Site-Data %q, want \"cache\"", got)
	}
}

func TestManifestContentType(t *testing.T) {
	ts := newServer(t, builtFrontend)
	resp, _ := get(t, ts.URL+"/manifest.webmanifest")
	if ct := resp.Header.Get("Content-Type"); ct != "application/manifest+json" {
		t.Errorf("Content-Type %q, want application/manifest+json", ct)
	}
}

func TestSPANotBuilt(t *testing.T) {
	ts := newServer(t, fstest.MapFS{".gitkeep": {}})
	resp, body := get(t, ts.URL+"/")
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status %d, want 503", resp.StatusCode)
	}
	if !strings.Contains(body, "make build") {
		t.Errorf("body %q should explain how to build the frontend", body)
	}
}
