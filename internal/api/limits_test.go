package api

import (
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/png"
	"io/fs"
	"log/slog"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/praetorianer777/gotree/internal/gramps"
)

// originals lists the stored files below the media root, without
// thumbnails and uploads in progress.
func originals(t *testing.T, s *Server) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(s.Files.Root, func(p string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if d.IsDir() && p != s.Files.Root && (d.Name() == "tmp" || d.Name() == "thumbs") {
			return filepath.SkipDir
		}
		if !d.IsDir() {
			out = append(out, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func pngClaiming(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	binary.BigEndian.PutUint32(data[16:], uint32(w))
	binary.BigEndian.PutUint32(data[20:], uint32(h))
	binary.BigEndian.PutUint32(data[29:], crc32.ChecksumIEEE(data[12:29]))
	return data
}

func TestUploadRefusesPixelBombsAndKeepsNoOrphans(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	srv := testServers[ts]

	if status, body := c.upload("/api/media", "bomb.png", pngClaiming(t, 30000, 30000)); status != http.StatusUnprocessableEntity {
		t.Errorf("pixel bomb: %d %s", status, body)
	}
	if status, body := c.upload("/api/media?entityType=person&entityId=999", "x.jpg", jpegBytes(t, 10, 10)); status < 400 {
		t.Errorf("link to a missing person: %d %s", status, body)
	}
	if files := originals(t, srv); len(files) != 0 {
		t.Errorf("rejected uploads left files: %v", files)
	}
	if status, body := c.upload("/api/media", "ok.jpg", jpegBytes(t, 10, 10)); status != http.StatusCreated {
		t.Fatalf("upload: %d %s", status, body)
	}
	if files := originals(t, srv); len(files) != 1 {
		t.Errorf("stored files: %v", files)
	}
}

func TestGEDCOMZipLargerThanTheLimit(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	var zipped bytes.Buffer
	zw := zip.NewWriter(&zipped)
	f, _ := zw.Create("gedcom.ged")
	_, _ = f.Write([]byte("0 HEAD\n"))
	_, _ = f.Write(bytes.Repeat([]byte("1 NOTE x\n"), (1<<20)/9+1))
	zw.Close()
	if status, body := c.upload("/api/import/gedcom", "tree.zip", zipped.Bytes()); status != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized GEDCOM in a zip: %d %s", status, body)
	}
}

func TestGrampsImportLimits(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	srv := testServers[ts]
	xml, err := os.ReadFile("../gramps/testdata/family.gramps")
	if err != nil {
		t.Fatal(err)
	}

	// The test server allows 1 MB per file, so a package may unpack to 40 MB.
	pkg := gpkgOf(t, xml, map[string][]byte{"photos/karl.jpg": make([]byte, 48<<20)})
	if len(pkg) > 1<<20 {
		t.Fatalf("test package is %d bytes", len(pkg))
	}
	if status, _, body := c.uploadParts("/api/import/gramps", map[string][2]string{"file": {"family.gpkg", pkg}}); status != http.StatusRequestEntityTooLarge {
		t.Errorf("package bomb: %d %s", status, body)
	}

	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	_, _ = zw.Write([]byte(`<database><people>`))
	_, _ = zw.Write([]byte(strings.Repeat(`<person handle="a"></person>`, 120_000)))
	_, _ = zw.Write([]byte(`</people></database>`))
	zw.Close()
	if status, _, body := c.uploadParts("/api/import/gramps", map[string][2]string{"file": {"bomb.gramps", gz.String()}}); status != http.StatusRequestEntityTooLarge {
		t.Errorf("XML bomb: %d %s", status, body)
	}

	if status, _, body := c.uploadParts("/api/import/gramps", map[string][2]string{"file": {"family.gramps", string(xml)}}); status != http.StatusOK {
		t.Fatalf("import: %d %s", status, body)
	}
	// A failed import keeps none of the files it saved.
	media := zipOf(t, map[string][]byte{"karl.jpg": jpegBytes(t, 20, 20), "gone.jpg": pngClaiming(t, 30000, 30000)})
	if status, _, body := c.uploadParts("/api/import/gramps", map[string][2]string{
		"file": {"family.gramps", string(xml)}, "media": {"media.zip", media},
	}); status != http.StatusConflict {
		t.Errorf("second import: %d %s", status, body)
	}
	if files := originals(t, srv); len(files) != 0 {
		t.Errorf("failed import left files: %v", files)
	}
	status, rep, body := c.uploadParts("/api/import/gramps?mode=replace", map[string][2]string{
		"file": {"family.gramps", string(xml)}, "media": {"media.zip", media},
	})
	if status != http.StatusOK || len(rep.MissingMedia) != 1 || !strings.HasPrefix(rep.MissingMedia[0], "O0002") {
		t.Errorf("a pixel bomb must be reported as missing: %d %v %s", status, rep.MissingMedia, body)
	}
	if files := originals(t, srv); len(files) != 1 {
		t.Errorf("stored files: %v", files)
	}
}

func TestGrampsSpoolKeepsOnlyReferencedFiles(t *testing.T) {
	db := &gramps.Database{Objects: []gramps.Object{{}}}
	db.Objects[0].File.Src = "photos/karl.jpg"
	dir := t.TempDir()
	sp := newGrampsSpool(context.Background(), dir, db, 1<<20, 3<<19)
	add := func(name string, data []byte) error {
		return sp.add(name, int64(len(data)), bytes.NewReader(data))
	}
	if err := add("other/karl.jpg", []byte("a")); err != nil {
		t.Fatal(err)
	}
	if err := add("unrelated.jpg", []byte("b")); err != nil {
		t.Fatal(err)
	}
	if err := add("karl.jpg", make([]byte, 2<<20)); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 || sp.find("photos/karl.jpg", "") == "" {
		t.Errorf("spooled %d files", len(entries))
	}
	if err := add("karl.jpg", make([]byte, 1<<20)); err != nil {
		t.Fatal(err)
	}
	if err := add("karl.jpg", make([]byte, 1<<20)); !errors.Is(err, gramps.ErrTooLarge) {
		t.Errorf("past the total budget: %v", err)
	}
}

func TestTooLargeJSONIs413(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	big := map[string]string{"notes": strings.Repeat("x", maxBody)}
	if status, body := c.do("POST", "/api/persons", big); status != http.StatusRequestEntityTooLarge {
		t.Errorf("status %d, want 413: %s", status, body)
	}
}

// errorLog counts the records logged at error level.
type errorLog struct{ n atomic.Int32 }

func (l *errorLog) Enabled(context.Context, slog.Level) bool { return true }
func (l *errorLog) WithAttrs([]slog.Attr) slog.Handler       { return l }
func (l *errorLog) WithGroup(string) slog.Handler            { return l }
func (l *errorLog) Handle(_ context.Context, r slog.Record) error {
	if r.Level >= slog.LevelError {
		l.n.Add(1)
	}
	return nil
}

// abortUpload sends half of a multipart upload and then stops sending, as
// a browser does when its tab is closed, and returns the answer.
func (c *client) abortUpload(path string) int {
	c.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("file", "photo.jpg")
	if err != nil {
		c.t.Fatal(err)
	}
	fw.Write(jpegBytes(c.t, 8, 8))
	fw.Write(make([]byte, 64<<10))
	mw.Close()
	u, _ := url.Parse(c.base)
	conn, err := net.Dial("tcp", u.Host)
	if err != nil {
		c.t.Fatal(err)
	}
	defer conn.Close()
	var head strings.Builder
	fmt.Fprintf(&head, "POST %s HTTP/1.1\r\nHost: %s\r\nContent-Type: %s\r\nContent-Length: %d\r\n", path, u.Host, mw.FormDataContentType(), body.Len())
	for _, ck := range c.http.Jar.Cookies(u) {
		fmt.Fprintf(&head, "Cookie: %s=%s\r\n", ck.Name, ck.Value)
	}
	head.WriteString("\r\n")
	conn.Write([]byte(head.String()))
	conn.Write(body.Bytes()[:body.Len()/2])
	conn.(*net.TCPConn).CloseWrite()
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		c.t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestAbortedUploadIsNoServerError(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	logged := &errorLog{}
	testServers[ts].Log = slog.New(logged)
	for _, path := range []string{"/api/media", "/api/import/gedcom", "/api/import/gramps"} {
		if status := c.abortUpload(path); status != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", path, status)
		}
	}
	if n := logged.n.Load(); n != 0 {
		t.Errorf("%d errors logged for uploads the client gave up", n)
	}
}
