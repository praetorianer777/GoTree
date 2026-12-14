package gramps

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
)

func readFixture(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/family.gramps")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func gzipped(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestParse(t *testing.T) {
	plain := readFixture(t)
	for name, data := range map[string][]byte{"plain": plain, "gzip": gzipped(t, plain)} {
		db, err := Parse(bytes.NewReader(data), 1<<30)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if db.Header.Created.Version != "6.0.8" || len(db.People) != 4 || len(db.Events) != 10 || len(db.Places) != 4 ||
			len(db.Families) != 1 || len(db.Citations) != 2 || len(db.Notes) != 5 || len(db.Objects) != 2 {
			t.Fatalf("%s: counts %+v", name, db)
		}
		karl := db.People[0]
		if karl.ID != "I0001" || len(karl.Names) != 2 || karl.Names[0].Surnames[0].Prefix != "von" || karl.Names[0].Call != "Karl" ||
			karl.EventRefs[0].Role != "Primary" || karl.Objects[0].Region == nil || karl.Objects[0].Region.X2 != 40 ||
			len(karl.Notes) != 1 || len(karl.Tags) != 1 || len(karl.Addresses) != 1 || karl.Associations[0].Relation != "Godfather" {
			t.Errorf("%s: Karl %+v", name, karl)
		}
		if db.People[3].Private != true || db.People[3].Gender != "X" {
			t.Errorf("%s: Lena %+v", name, db.People[3])
		}
		bapt := db.Events[1]
		if bapt.Val == nil || bapt.Val.Format != "Julian" || bapt.Description != "in St. Thomas" {
			t.Errorf("%s: baptism %+v", name, bapt)
		}
		if db.Events[3].Range == nil || db.Events[6].Span == nil || db.Events[7].Str == nil {
			t.Errorf("%s: date forms %+v %+v %+v", name, db.Events[3], db.Events[6], db.Events[7])
		}
		if c := db.Families[0].Children[1]; c.MotherRelation != "Adopted" || c.FatherRelation != "Stepchild" {
			t.Errorf("%s: child relations %+v", name, c)
		}
		if p := db.Places[2]; p.Type != "City" || len(p.Names) != 2 || p.Coord == nil || p.Parents[0].Handle != "_pSaxony" {
			t.Errorf("%s: place %+v", name, p)
		}
		if c := db.Citations[0]; c.Confidence == nil || *c.Confidence != 4 || c.Source.Handle != "_sChurch" {
			t.Errorf("%s: citation %+v", name, c)
		}
		if n := db.Notes[0]; n.Text != "Karl ran the weaving shop.\nHe had two looms." {
			t.Errorf("%s: note %q", name, n.Text)
		}
	}
}

func TestParseRejectsOtherXML(t *testing.T) {
	if _, err := Parse(bytes.NewReader([]byte(`<html><body/></html>`)), 1<<20); err == nil {
		t.Error("HTML accepted")
	}
	if _, err := Parse(bytes.NewReader([]byte(`<database xmlns="http://example.org/"/>`)), 1<<20); err == nil {
		t.Error("another namespace accepted")
	}
}

type tarEntry struct {
	name string
	data io.Reader
	size int64
}

func writePackage(t *testing.T, entries ...tarEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		if err := tw.WriteHeader(&tar.Header{Name: e.name, Mode: 0o644, Size: e.size, Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := io.CopyN(tw, e.data, e.size); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func bytesEntry(name string, data []byte) tarEntry {
	return tarEntry{name, bytes.NewReader(data), int64(len(data))}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

var noLimits = Limits{XML: 1 << 30, Total: 1 << 30}

func TestReadPackage(t *testing.T) {
	pkg := writePackage(t, bytesEntry("photos/karl.jpg", []byte("jpeg")), bytesEntry("data.gramps", gzipped(t, readFixture(t))))
	if !IsPackage(pkg) || IsPackage(gzipped(t, readFixture(t))) {
		t.Error("IsPackage")
	}
	db, err := ReadPackage(bytes.NewReader(pkg), noLimits)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	err = PackageFiles(bytes.NewReader(pkg), noLimits.Total, func(name string, size int64, r io.Reader) error {
		data, err := io.ReadAll(r)
		files[name] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(db.People) != 4 || len(files) != 1 || files["photos/karl.jpg"] != "jpeg" {
		t.Errorf("package: %d people, files %v", len(db.People), files)
	}
}

func TestPackageBombStopsAtTotal(t *testing.T) {
	const total = 1 << 20
	pkg := writePackage(t, tarEntry{"../../etc/x.jpg", zeros{}, 64 << 20}, bytesEntry("data.gramps", gzipped(t, readFixture(t))))
	if len(pkg) > 1<<20 {
		t.Fatalf("test package is %d bytes", len(pkg))
	}
	var read int64
	err := PackageFiles(bytes.NewReader(pkg), total, func(name string, size int64, r io.Reader) error {
		n, err := io.Copy(io.Discard, r)
		read += n
		return err
	})
	if !errors.Is(err, ErrTooLarge) || read > total {
		t.Errorf("files: err %v after %d bytes", err, read)
	}
	if _, err := ReadPackage(bytes.NewReader(pkg), Limits{XML: total, Total: total}); !errors.Is(err, ErrTooLarge) {
		t.Errorf("skipping the files: err %v", err)
	}
}

func TestXMLBombStopsAtLimit(t *testing.T) {
	var xml bytes.Buffer
	gz := gzip.NewWriter(&xml)
	gz.Write([]byte(`<database><people>`))
	person := []byte(strings.Repeat(`<person handle="a"><name><first>x</first></name></person>`, 1000))
	for range 100 {
		gz.Write(person)
	}
	gz.Write([]byte(`</people></database>`))
	gz.Close()
	if _, err := Parse(bytes.NewReader(xml.Bytes()), 64<<10); !errors.Is(err, ErrTooLarge) {
		t.Errorf("gzipped: err %v", err)
	}
	db, err := Parse(bytes.NewReader(xml.Bytes()), 8<<20)
	if err != nil || len(db.People) != 100_000 {
		t.Errorf("within the limit: err %v", err)
	}
	pkg := writePackage(t, bytesEntry("data.gramps", xml.Bytes()))
	if _, err := ReadPackage(bytes.NewReader(pkg), Limits{XML: 64 << 10, Total: 1 << 30}); !errors.Is(err, ErrTooLarge) {
		t.Errorf("in a package: err %v", err)
	}
}

func TestCleanPath(t *testing.T) {
	for in, want := range map[string]string{"./a/b.jpg": "a/b.jpg", "/x/../../y.jpg": "y.jpg", `C:\\photos\\k.jpg`: "C:/photos/k.jpg"} {
		if got := CleanPath(in); got != want {
			t.Errorf("CleanPath(%q) = %q, want %q", in, got, want)
		}
	}
}
