package immich_test

import (
	"context"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/praetorianer777/gotree/internal/immich"
	"github.com/praetorianer777/gotree/internal/immich/immichtest"
)

func client(t *testing.T, base, key string) *immich.HTTPClient {
	t.Helper()
	c, err := immich.New(base, key)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestNormalizeURL(t *testing.T) {
	for in, want := range map[string]string{
		"http://immich.local:2283":       "http://immich.local:2283",
		"https://photos.example.org/":    "https://photos.example.org",
		"http://192.168.1.5:2283/api":    "http://192.168.1.5:2283",
		" https://x.example/immich/api/": "https://x.example/immich",
	} {
		got, err := immich.NormalizeURL(in)
		if err != nil || got != want {
			t.Errorf("%q: got %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "immich.local", "ftp://x.example", "file:///etc/passwd", "javascript:alert(1)", "http://user:pw@x.example", "http://x.example/?a=1", "http://"} {
		if _, err := immich.NormalizeURL(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestPeopleArePagedAndHiddenLeftOut(t *testing.T) {
	fake := immichtest.New(t)
	for i := range 1200 {
		fake.People = append(fake.People, immichtest.Person{ID: "x", Name: "P" + strings.Repeat("x", i%3)})
	}
	c := client(t, fake.URL, immichtest.Key)
	people, err := c.People(context.Background(), 10000)
	if err != nil {
		t.Fatal(err)
	}
	if len(people) != 1202 {
		t.Errorf("got %d people, want 1202 (the hidden one left out)", len(people))
	}
	if people[0].Name != "Anna Müller" || people[0].BirthDate != "1950-03-12" {
		t.Errorf("first: %+v", people[0])
	}
	if n := fake.Calls("/api/people"); n != 3 {
		t.Errorf("%d page requests, want 3 pages of 500", n)
	}
	capped, err := c.People(context.Background(), 600)
	if err != nil || len(capped) != 600 {
		t.Errorf("capped: %d %v", len(capped), err)
	}
}

func TestAPIKeyHeaderAndBadKey(t *testing.T) {
	var got string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("x-api-key")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"message":"Invalid API key","statusCode":401}`)
	}))
	defer ts.Close()
	_, err := client(t, ts.URL, "secret-key").People(context.Background(), 10)
	if got != "secret-key" {
		t.Errorf("x-api-key %q", got)
	}
	if !errors.Is(err, immich.ErrUnauthorized) {
		t.Errorf("err %v, want ErrUnauthorized", err)
	}
}

func TestMissingPermissionIsMapped(t *testing.T) {
	fake := immichtest.New(t)
	fake.Permissions = map[string]bool{"person.read": true, "asset.read": true}
	c := client(t, fake.URL, immichtest.Key)
	_, err := c.AssetPreview(context.Background(), fake.Assets[0].ID)
	var pe *immich.PermissionError
	if !errors.As(err, &pe) || pe.Permission != "asset.view" {
		t.Fatalf("err %v, want missing asset.view", err)
	}
	missing, err := c.CheckPermissions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(missing, ",") != "face.read,asset.view,asset.download" {
		t.Errorf("missing %v", missing)
	}
	fake.Permissions = nil
	if missing, err := c.CheckPermissions(context.Background()); err != nil || len(missing) != 0 {
		t.Errorf("full key: missing %v, %v", missing, err)
	}
}

func TestCheckPermissionsFailsOnOtherErrors(t *testing.T) {
	for name, h := range map[string]http.HandlerFunc{
		"server error": func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, `{"message":"boom","statusCode":500}`)
		},
		"forbidden without permission": func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"message":"Forbidden","statusCode":403}`)
		},
		"list not found": func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"message":"Not found","statusCode":404}`)
		},
	} {
		t.Run(name, func(t *testing.T) {
			fake := immichtest.New(t)
			fake.Handler = h
			missing, err := client(t, fake.URL, immichtest.Key).CheckPermissions(context.Background())
			if err == nil {
				t.Fatalf("missing %v and no error, want an error", missing)
			}
		})
	}
}

func TestAssetsAndFaces(t *testing.T) {
	ctx := context.Background()
	for _, inline := range []bool{false, true} {
		fake := immichtest.New(t)
		fake.FacesInline = inline
		c := client(t, fake.URL, immichtest.Key)
		page, err := c.PersonAssets(ctx, fake.People[0].ID, 1, 1)
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Assets) != 1 || !page.HasNext || page.Total != 2 {
			t.Errorf("page 1: %+v", page)
		}
		page, _ = c.PersonAssets(ctx, fake.People[0].ID, 2, 1)
		if len(page.Assets) != 1 || page.HasNext {
			t.Errorf("page 2: %+v", page)
		}
		a, err := c.Asset(ctx, fake.Assets[0].ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(a.Faces) != 2 || a.Faces[0].X2 != 120 || a.Faces[0].ImageWidth != 400 || a.Width != 400 {
			t.Errorf("inline=%v asset: %+v", inline, a)
		}
		if got := fake.Calls("/api/faces"); (got == 0) == !inline {
			t.Errorf("inline=%v: %d calls to /faces", inline, got)
		}
	}
}

func TestImagesAndOriginals(t *testing.T) {
	ctx := context.Background()
	fake := immichtest.New(t)
	c := client(t, fake.URL, immichtest.Key)
	img, err := c.PersonThumbnail(ctx, fake.People[0].ID)
	if err != nil || img.ContentType != "image/jpeg" || len(img.Data) == 0 {
		t.Errorf("thumbnail: %v %v", img.ContentType, err)
	}
	if _, err := c.AssetPreview(ctx, "../../server/about"); !errors.Is(err, immich.ErrNotFound) {
		t.Errorf("path in id: %v", err)
	}
	if _, err := c.AssetPreview(ctx, "aaaaaaaa-0000-4000-8000-00000000ffff"); !errors.Is(err, immich.ErrNotFound) {
		t.Errorf("unknown asset: %v", err)
	}
	o, err := c.Original(ctx, fake.Assets[0].ID, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(o.Body)
	o.Body.Close()
	if len(data) == 0 || o.ContentType != "image/jpeg" {
		t.Errorf("original: %d bytes, %q", len(data), o.ContentType)
	}
	if _, err := c.Original(ctx, fake.Assets[0].ID, 10); !errors.Is(err, immich.ErrTooLarge) {
		t.Errorf("small limit: %v", err)
	}
}

func TestSizeCaps(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/thumbnail") {
			w.Header().Set("Content-Type", "image/jpeg")
			chunk := make([]byte, 1<<20)
			for range 17 {
				_, _ = w.Write(chunk)
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"people":[`+strings.Repeat(`{"id":"x","name":"`+strings.Repeat("a", 1000)+`"},`, 34000)+`{}]}`)
	}))
	defer ts.Close()
	c := client(t, ts.URL, "k")
	if _, err := c.People(context.Background(), 10); !errors.Is(err, immich.ErrTooLarge) {
		t.Errorf("large JSON: %v", err)
	}
	if _, err := c.PersonThumbnail(context.Background(), "11111111-1111-4111-8111-111111111111"); !errors.Is(err, immich.ErrTooLarge) {
		t.Errorf("large image: %v", err)
	}
}

func TestRedirects(t *testing.T) {
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "" {
			t.Error("the key reached another host")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"res":"pong"}`)
	}))
	defer elsewhere.Close()
	var self *httptest.Server
	self = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/server/ping":
			http.Redirect(w, r, elsewhere.URL+"/api/server/ping", http.StatusFound)
		case "/api/server/about":
			http.Redirect(w, r, self.URL+"/api/other", http.StatusFound)
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"version":"v9"}`)
		}
	}))
	defer self.Close()
	c := client(t, self.URL, "k")
	if err := c.Ping(context.Background()); !errors.Is(err, immich.ErrRedirect) {
		t.Errorf("cross-host redirect: %v", err)
	}
	if v, err := c.Version(context.Background()); err != nil || v != "v9" {
		t.Errorf("same-host redirect: %q %v", v, err)
	}
}

func TestUnreachableAndTimeout(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
	}))
	defer ts.Close()
	c := client(t, ts.URL, "k")
	c.JSONTimeout = 50 * time.Millisecond
	if err := c.Ping(context.Background()); !errors.Is(err, immich.ErrUnreachable) {
		t.Errorf("slow server: %v", err)
	}
	closed := httptest.NewServer(http.NotFoundHandler())
	addr := closed.URL
	closed.Close()
	if err := client(t, addr, "k").Ping(context.Background()); !errors.Is(err, immich.ErrUnreachable) {
		t.Errorf("closed port: %v", err)
	}
}

func TestNotImmich(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<html>router login</html>")
	}))
	defer ts.Close()
	if err := client(t, ts.URL, "k").Ping(context.Background()); !errors.Is(err, immich.ErrNotImmich) {
		t.Errorf("html page: %v", err)
	}
}

func TestFaceRelative(t *testing.T) {
	x, y, w, h, ok := immich.Face{X1: 40, Y1: 30, X2: 120, Y2: 130, ImageWidth: 400, ImageHeight: 300}.Relative()
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-9 }
	if !ok || !near(x, 0.1) || !near(y, 0.1) || !near(w, 0.2) || !near(h, 1.0/3) {
		t.Errorf("got %v %v %v %v %v", x, y, w, h, ok)
	}
	x, _, w, _, ok = immich.Face{X1: -10, Y1: 0, X2: 500, Y2: 10, ImageWidth: 400, ImageHeight: 300}.Relative()
	if !ok || x != 0 || w != 1 {
		t.Errorf("clamped: %v %v %v", x, w, ok)
	}
	if _, _, _, _, ok := (immich.Face{X1: 5, X2: 5, Y2: 5, ImageWidth: 10, ImageHeight: 10}).Relative(); ok {
		t.Error("a box without width was accepted")
	}
	if _, _, _, _, ok := (immich.Face{X2: 5, Y2: 5}).Relative(); ok {
		t.Error("a face without image size was accepted")
	}
}

func TestOnlyRasterImagesArePassedOn(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		_, _ = io.WriteString(w, `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
	}))
	defer ts.Close()
	if _, err := client(t, ts.URL, "k").PersonThumbnail(context.Background(), "11111111-1111-4111-8111-111111111111"); !errors.Is(err, immich.ErrNotImmich) {
		t.Errorf("svg: %v", err)
	}
}
