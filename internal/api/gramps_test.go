package api

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/praetorianer777/gotree/internal/store"
)

func (c *client) uploadParts(path string, parts map[string][2]string) (int, store.ImportReport, string) {
	c.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for field, p := range parts {
		fw, err := mw.CreateFormFile(field, p[0])
		if err != nil {
			c.t.Fatal(err)
		}
		if _, err := fw.Write([]byte(p[1])); err != nil {
			c.t.Fatal(err)
		}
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
	var rep store.ImportReport
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(out, &rep); err != nil {
			c.t.Fatal(err)
		}
	}
	return resp.StatusCode, rep, string(out)
}

func zipOf(t *testing.T, files map[string][]byte) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(data)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func gpkgOf(t *testing.T, xml []byte, files map[string][]byte) string {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	files["data.gramps"] = xml
	for name, data := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(data)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write(data)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestGrampsImportEndpoint(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	xml, err := os.ReadFile("../gramps/testdata/family.gramps")
	if err != nil {
		t.Fatal(err)
	}
	photo := jpegBytes(t, 100, 80)

	status, rep, body := c.uploadParts("/api/import/gramps", map[string][2]string{"file": {"family.gramps", string(xml)}})
	if status != http.StatusOK {
		t.Fatalf("import: %d %s", status, body)
	}
	if rep.Counts["persons"] != 4 || rep.Counts["media"] != 0 || len(rep.MissingMedia) != 2 {
		t.Errorf("without media: %v %v", rep.Counts, rep.MissingMedia)
	}
	if status, _, _ := c.uploadParts("/api/import/gramps", map[string][2]string{"file": {"family.gramps", string(xml)}}); status != http.StatusConflict {
		t.Errorf("second import: %d", status)
	}

	// A media archive from Gramps Web keeps the file names but not the folders.
	media := zipOf(t, map[string][]byte{"export/karl.jpg": photo, "notes.txt": []byte("x")})
	status, rep, body = c.uploadParts("/api/import/gramps?mode=replace", map[string][2]string{
		"file": {"family.gramps", string(xml)}, "media": {"media.zip", media},
	})
	if status != http.StatusOK {
		t.Fatalf("with media zip: %d %s", status, body)
	}
	if rep.Counts["media"] != 1 || len(rep.MissingMedia) != 1 || !strings.HasPrefix(rep.MissingMedia[0], "O0002") {
		t.Errorf("with media zip: %v %v", rep.Counts, rep.MissingMedia)
	}

	sum := md5.Sum(photo)
	renamed := bytes.Replace(xml, []byte(`src="photos/karl.jpg" mime="image/jpeg" checksum="0123456789abcdef0123456789abcdef"`),
		[]byte(`src="C:\Bilder\IMG_0001.jpg" mime="image/jpeg" checksum="`+hex.EncodeToString(sum[:])+`"`), 1)
	status, rep, body = c.uploadParts("/api/import/gramps?mode=replace", map[string][2]string{
		"file": {"family.gramps", string(renamed)}, "media": {"media.zip", zipOf(t, map[string][]byte{"c865a9.jpg": photo})},
	})
	if status != http.StatusOK || len(rep.MissingMedia) != 1 {
		t.Errorf("by checksum: %d %v %s", status, rep.MissingMedia, body)
	}

	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	_, _ = zw.Write(xml)
	zw.Close()
	pkg := gpkgOf(t, gz.Bytes(), map[string][]byte{"photos/karl.jpg": photo, "gone.jpg": []byte("not an image")})
	status, rep, body = c.uploadParts("/api/import/gramps?mode=replace", map[string][2]string{"file": {"family.gpkg", pkg}})
	if status != http.StatusOK {
		t.Fatalf("package: %d %s", status, body)
	}
	if len(rep.MissingMedia) != 1 || !strings.HasPrefix(rep.MissingMedia[0], "O0002") {
		t.Errorf("package: an unsupported file must be reported as missing: %v", rep.MissingMedia)
	}
	if status, _, _ := c.uploadParts("/api/import/gramps?mode=replace", map[string][2]string{"file": {"x.gramps", "<html/>"}}); status != http.StatusUnprocessableEntity {
		t.Errorf("not Gramps XML: %d", status)
	}
	if status, _, _ := c.uploadParts("/api/import/gramps?mode=replace", map[string][2]string{
		"file": {"family.gramps", string(xml)}, "media": {"media.zip", "no zip"},
	}); status != http.StatusUnprocessableEntity {
		t.Errorf("broken media zip: %d", status)
	}
	if status, _, _ := c.uploadParts("/api/import/gramps?mode=replace", map[string][2]string{"other": {"x", "y"}}); status != http.StatusBadRequest {
		t.Errorf("no file: %d", status)
	}
}
