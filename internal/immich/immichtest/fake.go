// Package immichtest is a small fake Immich server for tests: people,
// photos with faces, search by person, thumbnails and originals, behind an
// API key with a chosen set of permissions.
package immichtest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// Key is the API key the fake accepts.
const Key = "fake-immich-key-1234"

// Person is a person in the fake.
type Person struct {
	ID, Name, BirthDate string
	Hidden              bool
}

// Face is a face box in pixels of the asset's preview.
type Face struct {
	PersonID       string
	X1, Y1, X2, Y2 int
}

// Asset is a photo in the fake, Width × Height pixels.
type Asset struct {
	ID, FileName  string
	Width, Height int
	Faces         []Face
}

// Server is the fake. Change its fields before the first request or under
// Lock. Remove an asset from Assets to have it deleted in Immich, set
// Handler to answer with an outage.
type Server struct {
	*httptest.Server
	sync.Mutex
	People []Person
	Assets []Asset
	// Permissions the key has; nil means all.
	Permissions map[string]bool
	// FacesInline lists faces with the people of an asset, as Immich
	// before /faces did; otherwise only /faces has them.
	FacesInline bool
	// HEIC lists assets whose original is a HEIC file, which GoTree cannot
	// show.
	HEIC map[string]bool
	// Originals and Previews replace the drawn original or thumbnail of an
	// asset with these bytes.
	Originals, Previews map[string][]byte
	// Requests counts calls per path.
	Requests map[string]int
	// Handler, when set, answers instead of the fake.
	Handler http.HandlerFunc
}

// New starts a fake with two people and three photos.
func New(t testing.TB) *Server {
	t.Helper()
	s := &Server{
		People: []Person{
			{ID: "11111111-1111-4111-8111-111111111111", Name: "Anna Müller", BirthDate: "1950-03-12"},
			{ID: "22222222-2222-4222-8222-222222222222", Name: "Karl Müller"},
			{ID: "33333333-3333-4333-8333-333333333333", Name: "", Hidden: true},
		},
		Assets: []Asset{
			{ID: "aaaaaaaa-0000-4000-8000-000000000001", FileName: "beach.heic", Width: 400, Height: 300, Faces: []Face{
				{PersonID: "11111111-1111-4111-8111-111111111111", X1: 40, Y1: 30, X2: 120, Y2: 130},
				{PersonID: "22222222-2222-4222-8222-222222222222", X1: 200, Y1: 60, X2: 280, Y2: 160},
			}},
			{ID: "aaaaaaaa-0000-4000-8000-000000000002", FileName: "garden.jpg", Width: 300, Height: 400, Faces: []Face{
				{PersonID: "11111111-1111-4111-8111-111111111111", X1: 100, Y1: 100, X2: 200, Y2: 220},
			}},
			{ID: "aaaaaaaa-0000-4000-8000-000000000003", FileName: "karl.jpg", Width: 200, Height: 200, Faces: []Face{
				{PersonID: "22222222-2222-4222-8222-222222222222", X1: 50, Y1: 50, X2: 150, Y2: 150},
			}},
		},
		Requests: map[string]int{},
	}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	return s
}

// Calls returns how often path was requested.
func (s *Server) Calls(path string) int {
	s.Lock()
	defer s.Unlock()
	return s.Requests[path]
}

// JPEG draws a plain picture of the given size; the colour makes files of
// different assets differ.
func JPEG(w, h int, seed byte) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	c := color.RGBA{R: seed * 40, G: 120, B: 255 - seed*30, A: 255}
	for y := range h {
		for x := range w {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, img, nil)
	return buf.Bytes()
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) allowed(w http.ResponseWriter, perm string) bool {
	if s.Permissions == nil || s.Permissions[perm] {
		return true
	}
	writeJSON(w, http.StatusForbidden, map[string]any{
		"message": "Missing required permission: " + perm, "error": "Forbidden", "statusCode": 403,
	})
	return false
}

func notFound(w http.ResponseWriter, perm string) {
	writeJSON(w, http.StatusBadRequest, map[string]any{"message": "Not found or no " + perm + " access", "statusCode": 400})
}

func (s *Server) person(id string) (Person, bool) {
	for _, p := range s.People {
		if p.ID == id {
			return p, true
		}
	}
	return Person{}, false
}

func (s *Server) asset(id string) (Asset, bool) {
	for _, a := range s.Assets {
		if a.ID == id {
			return a, true
		}
	}
	return Asset{}, false
}

func personJSON(p Person) map[string]any {
	var name, birth any = p.Name, nil
	if p.BirthDate != "" {
		birth = p.BirthDate
	}
	return map[string]any{"id": p.ID, "name": name, "birthDate": birth, "isHidden": p.Hidden, "thumbnailPath": "/x"}
}

func faceJSON(a Asset, f Face) map[string]any {
	return map[string]any{
		"id": "f-" + f.PersonID[:8], "boundingBoxX1": f.X1, "boundingBoxY1": f.Y1, "boundingBoxX2": f.X2, "boundingBoxY2": f.Y2,
		"imageWidth": a.Width, "imageHeight": a.Height, "sourceType": "machine-learning",
	}
}

func (s *Server) assetJSON(a Asset) map[string]any {
	var people []map[string]any
	for _, f := range a.Faces {
		p, _ := s.person(f.PersonID)
		pj := personJSON(p)
		if s.FacesInline {
			pj["faces"] = []any{faceJSON(a, f)}
		}
		people = append(people, pj)
	}
	mime := "image/jpeg"
	if s.HEIC[a.ID] {
		mime = "image/heic"
	}
	return map[string]any{
		"id": a.ID, "type": "IMAGE", "originalFileName": a.FileName, "originalMimeType": mime,
		"localDateTime": "2001-07-14T12:00:00.000Z", "fileCreatedAt": "2001-07-14T10:00:00.000Z",
		"width": a.Width, "height": a.Height, "people": people, "isTrashed": false,
		"exifInfo": map[string]any{"fileSizeInByte": a.Width * a.Height},
	}
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.Lock()
	s.Requests[r.URL.Path]++
	h := s.Handler
	s.Unlock()
	if h != nil {
		h(w, r)
		return
	}
	if r.Header.Get("x-api-key") != Key {
		if r.URL.Path != "/api/server/ping" {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"message": "Invalid API key", "statusCode": 401})
			return
		}
	}
	s.Lock()
	defer s.Unlock()
	path := r.URL.Path
	switch {
	case path == "/api/server/ping":
		writeJSON(w, 200, map[string]any{"res": "pong"})
	case path == "/api/server/about":
		if s.allowed(w, "server.about") {
			writeJSON(w, 200, map[string]any{"version": "v2.5.0", "versionUrl": "", "licensed": false})
		}
	case path == "/api/people":
		if !s.allowed(w, "person.read") {
			return
		}
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		size, _ := strconv.Atoi(r.URL.Query().Get("size"))
		page, size = max(page, 1), max(size, 1)
		var visible []Person
		for _, p := range s.People {
			if !p.Hidden || r.URL.Query().Get("withHidden") == "true" {
				visible = append(visible, p)
			}
		}
		start := min((page-1)*size, len(visible))
		end := min(start+size, len(visible))
		out := []map[string]any{}
		for _, p := range visible[start:end] {
			out = append(out, personJSON(p))
		}
		writeJSON(w, 200, map[string]any{"people": out, "total": len(visible), "hidden": 0, "hasNextPage": end < len(visible)})
	case strings.HasPrefix(path, "/api/people/"):
		if !s.allowed(w, "person.read") {
			return
		}
		rest := strings.TrimPrefix(path, "/api/people/")
		id, thumb := strings.CutSuffix(rest, "/thumbnail")
		p, ok := s.person(id)
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"message": "Person not found"})
			return
		}
		if thumb {
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(JPEG(64, 64, byte(len(p.Name))))
			return
		}
		writeJSON(w, 200, personJSON(p))
	case path == "/api/search/metadata" && r.Method == http.MethodPost:
		if !s.allowed(w, "asset.read") {
			return
		}
		var in struct {
			PersonIDs []string `json:"personIds"`
			Page      int      `json:"page"`
			Size      int      `json:"size"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		in.Page, in.Size = max(in.Page, 1), max(in.Size, 1)
		var found []Asset
		for _, a := range s.Assets {
			for _, f := range a.Faces {
				if len(in.PersonIDs) == 0 || f.PersonID == in.PersonIDs[0] {
					found = append(found, a)
					break
				}
			}
		}
		start := min((in.Page-1)*in.Size, len(found))
		end := min(start+in.Size, len(found))
		items := []map[string]any{}
		for _, a := range found[start:end] {
			items = append(items, s.assetJSON(a))
		}
		var next any
		if end < len(found) {
			next = strconv.Itoa(in.Page + 1)
		}
		writeJSON(w, 200, map[string]any{"assets": map[string]any{"items": items, "total": len(items), "count": len(items), "nextPage": next, "nextCursor": nil}})
	case path == "/api/faces":
		if !s.allowed(w, "face.read") {
			return
		}
		a, ok := s.asset(r.URL.Query().Get("id"))
		if !ok {
			notFound(w, "asset.read")
			return
		}
		out := []map[string]any{}
		for _, f := range a.Faces {
			p, _ := s.person(f.PersonID)
			fj := faceJSON(a, f)
			fj["person"] = personJSON(p)
			out = append(out, fj)
		}
		writeJSON(w, 200, out)
	case strings.HasPrefix(path, "/api/assets/"):
		rest := strings.TrimPrefix(path, "/api/assets/")
		id, kind, _ := strings.Cut(rest, "/")
		perm := map[string]string{"": "asset.read", "thumbnail": "asset.view", "original": "asset.download"}[kind]
		if perm == "" {
			writeJSON(w, 404, map[string]any{"message": "Not found"})
			return
		}
		if !s.allowed(w, perm) {
			return
		}
		a, ok := s.asset(id)
		if !ok {
			notFound(w, perm)
			return
		}
		switch kind {
		case "":
			writeJSON(w, 200, s.assetJSON(a))
		case "thumbnail":
			w.Header().Set("Content-Type", "image/jpeg")
			data, ok := s.Previews[a.ID]
			if !ok {
				data = JPEG(a.Width/2, a.Height/2, a.ID[len(a.ID)-1])
			}
			_, _ = w.Write(data)
		case "original":
			data, ok := s.Originals[a.ID]
			if !ok {
				data = JPEG(a.Width, a.Height, a.ID[len(a.ID)-1])
			}
			w.Header().Set("Content-Type", "image/jpeg")
			if s.HEIC[a.ID] {
				data = []byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00mif1heic")
				w.Header().Set("Content-Type", "image/heic")
			}
			w.Header().Set("Content-Length", fmt.Sprint(len(data)))
			_, _ = w.Write(data)
		}
	default:
		writeJSON(w, 404, map[string]any{"message": "Cannot " + r.Method + " " + path})
	}
}
