// Package gramps reads Gramps XML (the .gramps format, version 1.x) and
// Gramps packages (.gpkg: the XML and the media files in one archive).
//
// Element names are matched without their namespace, so every 1.x version
// of the format reads the same way. Elements GoTree has no place for are
// left out of the structs.
package gramps

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
)

// Database is the content of a Gramps XML file.
type Database struct {
	XMLName      xml.Name     `xml:"database"`
	Header       Header       `xml:"header"`
	Events       []Event      `xml:"events>event"`
	People       []Person     `xml:"people>person"`
	Families     []Family     `xml:"families>family"`
	Citations    []Citation   `xml:"citations>citation"`
	Sources      []Source     `xml:"sources>source"`
	Places       []Place      `xml:"places>placeobj"`
	Objects      []Object     `xml:"objects>object"`
	Repositories []Repository `xml:"repositories>repository"`
	Notes        []Note       `xml:"notes>note"`
	Tags         []Tag        `xml:"tags>tag"`
}

// Header says which Gramps wrote the file.
type Header struct {
	Created struct {
		Date    string `xml:"date,attr"`
		Version string `xml:"version,attr"`
	} `xml:"created"`
}

// Base holds what every primary object has.
type Base struct {
	Handle  string   `xml:"handle,attr"`
	ID      string   `xml:"id,attr"`
	Private bool     `xml:"priv,attr"`
	Notes   []Ref    `xml:"noteref"`
	Cites   []Ref    `xml:"citationref"`
	Tags    []Ref    `xml:"tagref"`
	Objects []ObjRef `xml:"objref"`
}

// Ref points at another object by handle.
type Ref struct {
	Handle string `xml:"hlink,attr"`
}

// Date is one of dateval, daterange, datespan or datestr.
type Date struct {
	Val   *DateVal   `xml:"dateval"`
	Range *DateRange `xml:"daterange"`
	Span  *DateRange `xml:"datespan"`
	Str   *struct {
		Val string `xml:"val,attr"`
	} `xml:"datestr"`
}

// DateVal is a single date: "1890-05-01", "1890-05", "1890", with an
// optional modifier (before, after, about) and quality.
type DateVal struct {
	Val     string `xml:"val,attr"`
	Type    string `xml:"type,attr"`
	Quality string `xml:"quality,attr"`
	Format  string `xml:"cformat,attr"`
}

// DateRange is "between start and stop" (daterange) or "from start to
// stop" (datespan).
type DateRange struct {
	Start   string `xml:"start,attr"`
	Stop    string `xml:"stop,attr"`
	Quality string `xml:"quality,attr"`
	Format  string `xml:"cformat,attr"`
}

// Attribute is a typed value such as an occupation or a nickname.
type Attribute struct {
	Private bool   `xml:"priv,attr"`
	Type    string `xml:"type,attr"`
	Value   string `xml:"value,attr"`
	Cites   []Ref  `xml:"citationref"`
	Notes   []Ref  `xml:"noteref"`
}

// Event is a shared event; people and families point at it with a role.
type Event struct {
	Base
	Date
	Type        string      `xml:"type"`
	Place       *Ref        `xml:"place"`
	Description string      `xml:"description"`
	Cause       string      `xml:"cause"`
	Attributes  []Attribute `xml:"attribute"`
}

// EventRef is a person's or family's link to an event.
type EventRef struct {
	Handle     string      `xml:"hlink,attr"`
	Role       string      `xml:"role,attr"`
	Private    bool        `xml:"priv,attr"`
	Attributes []Attribute `xml:"attribute"`
	Notes      []Ref       `xml:"noteref"`
}

// Surname is one part of a name's family name.
type Surname struct {
	Text       string `xml:",chardata"`
	Prefix     string `xml:"prefix,attr"`
	Primary    string `xml:"prim,attr"`
	Connector  string `xml:"connector,attr"`
	Derivation string `xml:"derivation,attr"`
}

// Name is one of a person's names; the first without alt="1" is the
// main one.
type Name struct {
	Alt      bool      `xml:"alt,attr"`
	Type     string    `xml:"type,attr"`
	Private  bool      `xml:"priv,attr"`
	First    string    `xml:"first"`
	Call     string    `xml:"call"`
	Surnames []Surname `xml:"surname"`
	Suffix   string    `xml:"suffix"`
	Title    string    `xml:"title"`
	Nick     string    `xml:"nick"`
	Cites    []Ref     `xml:"citationref"`
	Notes    []Ref     `xml:"noteref"`
	Date
}

// Address is a postal address with an optional date.
type Address struct {
	Private  bool   `xml:"priv,attr"`
	Street   string `xml:"street"`
	Locality string `xml:"locality"`
	City     string `xml:"city"`
	County   string `xml:"county"`
	State    string `xml:"state"`
	Country  string `xml:"country"`
	Postal   string `xml:"postal"`
	Phone    string `xml:"phone"`
	Date
}

// URL is a web address.
type URL struct {
	Href        string `xml:"href,attr"`
	Type        string `xml:"type,attr"`
	Description string `xml:"description,attr"`
}

// PersonRef is an association such as a godparent.
type PersonRef struct {
	Handle   string `xml:"hlink,attr"`
	Relation string `xml:"rel,attr"`
}

// Person is someone in the tree.
type Person struct {
	Base
	Gender       string      `xml:"gender"`
	Names        []Name      `xml:"name"`
	EventRefs    []EventRef  `xml:"eventref"`
	Attributes   []Attribute `xml:"attribute"`
	Addresses    []Address   `xml:"address"`
	URLs         []URL       `xml:"url"`
	ChildOf      []Ref       `xml:"childof"`
	ParentIn     []Ref       `xml:"parentin"`
	Associations []PersonRef `xml:"personref"`
	LDS          []struct{}  `xml:"lds_ord"`
}

// ChildRef is a child of a family with its relation to each parent.
type ChildRef struct {
	Handle         string `xml:"hlink,attr"`
	MotherRelation string `xml:"mrel,attr"`
	FatherRelation string `xml:"frel,attr"`
	Cites          []Ref  `xml:"citationref"`
	Notes          []Ref  `xml:"noteref"`
}

// Family is a couple and their children.
type Family struct {
	Base
	Relation struct {
		Type string `xml:"type,attr"`
	} `xml:"rel"`
	Father     *Ref        `xml:"father"`
	Mother     *Ref        `xml:"mother"`
	EventRefs  []EventRef  `xml:"eventref"`
	Children   []ChildRef  `xml:"childref"`
	Attributes []Attribute `xml:"attribute"`
	LDS        []struct{}  `xml:"lds_ord"`
}

// Citation is a source with a page and a confidence (0 very low to 4
// very high).
type Citation struct {
	Base
	Date
	Page       string `xml:"page"`
	Confidence *int   `xml:"confidence"`
	Source     Ref    `xml:"sourceref"`
}

// RepoRef links a source to the archive that holds it.
type RepoRef struct {
	Handle     string `xml:"hlink,attr"`
	CallNumber string `xml:"callno,attr"`
	Medium     string `xml:"medium,attr"`
}

// Source is a book, register or other record.
type Source struct {
	Base
	Title        string    `xml:"stitle"`
	Author       string    `xml:"sauthor"`
	PubInfo      string    `xml:"spubinfo"`
	Abbrev       string    `xml:"sabbrev"`
	Repositories []RepoRef `xml:"reporef"`
}

// PlaceName is one name of a place; the first is the main one.
type PlaceName struct {
	Value string `xml:"value,attr"`
	Lang  string `xml:"lang,attr"`
}

// Place is a place in Gramps' hierarchy.
type Place struct {
	Base
	Type  string      `xml:"type,attr"`
	Title string      `xml:"ptitle"`
	Names []PlaceName `xml:"pname"`
	Coord *struct {
		Long string `xml:"long,attr"`
		Lat  string `xml:"lat,attr"`
	} `xml:"coord"`
	Parents []Ref `xml:"placeref"`
	URLs    []URL `xml:"url"`
}

// Object is a medium; its file is outside the XML.
type Object struct {
	Base
	Date
	File struct {
		Src         string `xml:"src,attr"`
		Mime        string `xml:"mime,attr"`
		Checksum    string `xml:"checksum,attr"`
		Description string `xml:"description,attr"`
	} `xml:"file"`
	Attributes []Attribute `xml:"attribute"`
}

// Region is a rectangle on a photo in percent of its width and height.
type Region struct {
	X1 int `xml:"corner1_x,attr"`
	Y1 int `xml:"corner1_y,attr"`
	X2 int `xml:"corner2_x,attr"`
	Y2 int `xml:"corner2_y,attr"`
}

// ObjRef links a medium to an object, optionally to a region of it.
type ObjRef struct {
	Handle string  `xml:"hlink,attr"`
	Region *Region `xml:"region"`
	Cites  []Ref   `xml:"citationref"`
	Notes  []Ref   `xml:"noteref"`
}

// Repository is an archive or library.
type Repository struct {
	Base
	Name      string    `xml:"rname"`
	Type      string    `xml:"type"`
	Addresses []Address `xml:"address"`
	URLs      []URL     `xml:"url"`
}

// Note is free text; Gramps' styling (bold, links) is not kept.
type Note struct {
	Base
	Type string `xml:"type,attr"`
	Text string `xml:"text"`
}

// Tag is a label on objects.
type Tag struct {
	Handle string `xml:"handle,attr"`
	Name   string `xml:"name,attr"`
}

// ErrTooLarge is returned when an import unpacks to more than its limits
// allow.
var ErrTooLarge = errors.New("the import unpacks to more than the allowed size")

// Limits bounds what an import may unpack, so that a small compressed
// upload cannot fill the disk or the memory.
type Limits struct {
	// XML is the most bytes of XML read, after decompression; the parsed
	// database is held in memory.
	XML int64
	// Total is the most bytes a package unpacks to, the XML and files
	// that are skipped included.
	Total int64
}

// Parse reads Gramps XML, gzipped as Gramps writes it or plain, of at most
// maxXML bytes after decompression.
func Parse(r io.Reader, maxXML int64) (*Database, error) {
	br := bufio.NewReader(r)
	var in io.Reader = br
	if head, _ := br.Peek(2); len(head) == 2 && head[0] == 0x1f && head[1] == 0x8b {
		gz, err := gzip.NewReader(br)
		if err != nil {
			return nil, fmt.Errorf("the file is not valid gzip: %w", err)
		}
		defer gz.Close()
		in = gz
	}
	dec := xml.NewDecoder(&limitReader{r: in, left: maxXML})
	// Gramps writes UTF-8; anything else declared is read as such.
	dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	var db Database
	if err := dec.Decode(&db); err != nil {
		if errors.Is(err, ErrTooLarge) {
			return nil, err
		}
		return nil, fmt.Errorf("this is not Gramps XML: %w", err)
	}
	if db.XMLName.Space != "" && !strings.HasPrefix(db.XMLName.Space, "http://gramps-project.org/xml/") {
		return nil, errors.New("this is not Gramps XML")
	}
	return &db, nil
}

// ReadPackage reads the data.gramps of a .gpkg: a gzipped tar with the
// XML and the media files under the paths the XML gives them. The media
// files are skipped; PackageFiles reads them.
func ReadPackage(r io.Reader, lim Limits) (*Database, error) {
	var db *Database
	err := walkPackage(r, lim.Total, func(name string, _ int64, r io.Reader) error {
		if name != "data.gramps" {
			return nil
		}
		var err error
		db, err = Parse(r, lim.XML)
		return err
	})
	if err != nil {
		return nil, err
	}
	if db == nil {
		return nil, errors.New("the package has no data.gramps")
	}
	return db, nil
}

// PackageFiles hands each regular file of a .gpkg but data.gramps to
// onFile with its cleaned path and size, without keeping it in memory.
// The package may unpack to at most total bytes.
func PackageFiles(r io.Reader, total int64, onFile func(name string, size int64, r io.Reader) error) error {
	return walkPackage(r, total, func(name string, size int64, r io.Reader) error {
		if name == "data.gramps" {
			return nil
		}
		return onFile(name, size, r)
	})
}

func walkPackage(r io.Reader, total int64, fn func(name string, size int64, r io.Reader) error) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return fmt.Errorf("the package is not valid gzip: %w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(&limitReader{r: gz, left: total})
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if errors.Is(err, ErrTooLarge) {
			return err
		}
		if err != nil {
			return fmt.Errorf("the package cannot be read: %w", err)
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		if err := fn(CleanPath(h.Name), h.Size, tr); err != nil {
			return err
		}
	}
}

// limitReader fails with ErrTooLarge once more than left bytes are read,
// where io.LimitReader would end the input silently.
type limitReader struct {
	r    io.Reader
	left int64
}

func (l *limitReader) Read(p []byte) (int, error) {
	if l.left < 0 {
		return 0, ErrTooLarge
	}
	if int64(len(p)) > l.left+1 {
		p = p[:l.left+1]
	}
	n, err := l.r.Read(p)
	l.left -= int64(n)
	if l.left < 0 {
		return n, ErrTooLarge
	}
	return n, err
}

// CleanPath is a file path as media are matched by: slashes, no leading
// "./" or "/", no "..".
func CleanPath(name string) string {
	name = path.Clean("/" + strings.ReplaceAll(name, "\\", "/"))
	return strings.TrimPrefix(name, "/")
}

// IsPackage reports whether data starts like a .gpkg rather than a
// .gramps file: both are gzip, but a package holds a tar archive.
func IsPackage(data []byte) bool {
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return false
	}
	defer gz.Close()
	head := make([]byte, 512)
	n, _ := io.ReadFull(gz, head)
	return n == 512 && string(head[257:262]) == "ustar"
}
