package api

import (
	"archive/zip"
	"bytes"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Gramps object paths whose folders differ from the media archive's made
// the media lookup scan every spooled file for every object: 8,000 of
// each took 3 s, 16,000 four times that. Indexed, they take well under
// a second.
func TestGrampsMediaMatchingIsNotQuadratic(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	const n = 16000
	xml, zipData := mismatchedGrampsMedia(n)
	start := time.Now()
	status, rep, body := c.uploadParts("/api/import/gramps", map[string][2]string{
		"file": {"x.gramps", xml}, "media": {"m.zip", zipData},
	})
	took := time.Since(start)
	if status != http.StatusOK {
		t.Fatalf("import: %d %.200s", status, body)
	}
	if len(rep.MissingMedia) != n {
		t.Errorf("missing media: %d", len(rep.MissingMedia))
	}
	if took > 8*time.Second {
		t.Errorf("importing %d objects took %v", n, took)
	}
}

func mismatchedGrampsMedia(n int) (string, string) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><database xmlns="http://gramps-project.org/xml/1.7.1/"><people><person handle="_p1" id="I1"><gender>M</gender><name type="Birth Name"><first>A</first></name></person></people><objects>`)
	for i := range n {
		fmt.Fprintf(&b, `<object handle="_o%d" id="O%d"><file src="a/f%d.jpg" mime="image/jpeg"/></object>`, i, i, i)
	}
	b.WriteString(`</objects></database>`)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i := range n {
		if _, err := zw.Create(fmt.Sprintf("b/f%d.jpg", i)); err != nil {
			panic(err)
		}
	}
	if err := zw.Close(); err != nil {
		panic(err)
	}
	return b.String(), buf.String()
}

func TestGrampsSpoolFindsPathsEndingInEachOther(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	xml := `<?xml version="1.0" encoding="UTF-8"?><database xmlns="http://gramps-project.org/xml/1.7.1/"><objects>` +
		`<object handle="_o1" id="O1"><file src="/home/me/photos/x/karl.jpg" mime="image/jpeg"/></object>` +
		`<object handle="_o2" id="O2"><file src="anna.jpg" mime="image/jpeg"/></object>` +
		`</objects></database>`
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i, name := range []string{"x/karl.jpg", "y/karl.jpg", "media/z/anna.jpg", "other/anna.jpg"} {
		w, _ := zw.Create(name)
		_, _ = w.Write(jpegBytes(t, 4+i, 4))
	}
	zw.Close()
	status, rep, body := c.uploadParts("/api/import/gramps", map[string][2]string{
		"file": {"x.gramps", xml}, "media": {"m.zip", buf.String()},
	})
	if status != http.StatusOK || len(rep.MissingMedia) != 0 || rep.Counts["media"] != 2 {
		t.Errorf("import: %d %+v %.200s", status, rep, body)
	}
}

// Both importers refuse a tree that has data before they read the upload,
// so a request bound to fail costs nothing: not even a body that is not
// an upload at all gets looked at.
func TestImportIntoNonEmptyTreeIsRefusedFirst(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	c.call("POST", "/api/persons", map[string]string{"givenNames": "Anna"}, http.StatusCreated, nil)
	for _, path := range []string{"/api/import/gedcom", "/api/import/gramps"} {
		if status, body := c.do("POST", path, "not an upload"); status != http.StatusConflict {
			t.Errorf("%s: %d %s", path, status, body)
		}
		if status, body := c.do("POST", path+"?mode=bogus", "not an upload"); status != http.StatusUnprocessableEntity {
			t.Errorf("%s with a bad mode: %d %s", path, status, body)
		}
	}
}

func TestHeavyWorkRunsOneAtATime(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	srv := testServers[ts]
	srv.heavy <- struct{}{}
	for _, req := range [][2]string{{"POST", "/api/import/gedcom"}, {"POST", "/api/import/gramps"}, {"GET", "/api/export/verify"}} {
		resp := c.raw(req[0], req[1])
		if resp.StatusCode != http.StatusServiceUnavailable || resp.Header.Get("Retry-After") == "" {
			t.Errorf("%s while busy: %d", req[1], resp.StatusCode)
		}
	}
	<-srv.heavy
	c.call("GET", "/api/export/verify", nil, http.StatusOK, nil)
	c.call("GET", "/api/export/verify", nil, http.StatusOK, nil)
}

func TestExportCheckNeedsAnEditor(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	srv := testServers[ts]
	for _, q := range []string{`UPDATE tree_members SET role = 'viewer'`, `UPDATE users SET role = 'user'`} {
		if _, err := srv.Store.DB.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	c.call("GET", "/api/export/gedcom", nil, http.StatusOK, nil)
	c.call("GET", "/api/export/verify", nil, http.StatusForbidden, nil)
}
