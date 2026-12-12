package api

import (
	"archive/zip"
	"bufio"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/praetorianer777/gotree/internal/gramps"
	"github.com/praetorianer777/gotree/internal/media"
	"github.com/praetorianer777/gotree/internal/store"
)

// importGramps reads a Gramps XML file (.gramps) or a Gramps package
// (.gpkg), with an optional zip of the media files, and imports it.
func (s *Server) importGramps(w http.ResponseWriter, r *http.Request) {
	mode := r.URL.Query().Get("mode")
	if mode == "" {
		mode = store.ImportIntoEmpty
	}
	// A package or media archive carries every photo of the tree, so it may
	// be far larger than one uploaded file.
	limit := s.MaxUpload * 20
	r.Body = http.MaxBytesReader(w, r.Body, limit+1<<20)
	mr, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "expected a multipart upload")
		return
	}
	tmpRoot := filepath.Join(s.Files.Root, "tmp")
	if err := os.MkdirAll(tmpRoot, 0o750); err != nil {
		writeStoreError(w, s.Log, err)
		return
	}
	dir, err := os.MkdirTemp(tmpRoot, "gramps-*")
	if err != nil {
		writeStoreError(w, s.Log, err)
		return
	}
	defer os.RemoveAll(dir)

	var dataPath, zipPath, name string
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid upload")
			return
		}
		target := ""
		switch part.FormName() {
		case "file":
			name, dataPath = part.FileName(), filepath.Join(dir, "upload")
			target = dataPath
		case "media":
			zipPath = filepath.Join(dir, "media.zip")
			target = zipPath
		}
		if target != "" {
			err = spoolTo(target, part)
		}
		part.Close()
		if err != nil {
			writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("the upload is larger than %d MB", limit>>20))
			return
		}
	}
	if dataPath == "" {
		writeError(w, http.StatusBadRequest, "no file in the upload")
		return
	}

	sp := &grampsSpool{dir: filepath.Join(dir, "files"), byPath: map[string]string{}, byBase: map[string][]string{}, byMD5: map[string]string{}}
	if err := os.Mkdir(sp.dir, 0o750); err != nil {
		writeStoreError(w, s.Log, err)
		return
	}
	db, err := readGrampsUpload(dataPath, sp)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if zipPath != "" {
		if err := sp.addZip(zipPath); err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
	}

	files := map[string]store.NewMedia{}
	for _, o := range db.Objects {
		file := sp.find(o.File.Src, o.File.Checksum)
		if file == "" {
			continue
		}
		in, ok, err := s.storeGrampsFile(file, path.Base(gramps.CleanPath(o.File.Src)))
		if err != nil {
			writeStoreError(w, s.Log, err)
			return
		}
		if ok {
			files[o.Handle] = in
		}
	}

	report, err := s.Store.ImportGramps(r.Context(), actorFrom(r), db, files, mode)
	if errors.Is(err, store.ErrTreeNotEmpty) {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		writeStoreError(w, s.Log, err)
		return
	}
	s.Log.Info("gramps imported", "file", name, "persons", report.Counts["persons"], "media", len(files),
		"missing", len(report.MissingMedia), "ms", report.DurationMS)
	writeJSON(w, http.StatusOK, report)
}

func spoolTo(target string, r io.Reader) error {
	f, err := os.Create(target)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func readGrampsUpload(dataPath string, sp *grampsSpool) (*gramps.Database, error) {
	f, err := os.Open(dataPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	head := make([]byte, 64<<10)
	n, _ := io.ReadFull(f, head)
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	if gramps.IsPackage(head[:n]) {
		return gramps.ReadPackage(f, sp.add)
	}
	return gramps.Parse(f)
}

// grampsSpool holds the media files of an upload on disk, findable the
// ways Gramps refers to them.
type grampsSpool struct {
	dir    string
	n      int
	byPath map[string]string
	byBase map[string][]string
	byMD5  map[string]string
}

func (sp *grampsSpool) add(name string, r io.Reader) error {
	sp.n++
	target := filepath.Join(sp.dir, strconv.Itoa(sp.n))
	f, err := os.Create(target)
	if err != nil {
		return err
	}
	h := md5.New()
	if _, err := io.Copy(io.MultiWriter(f, h), r); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	name = gramps.CleanPath(name)
	sp.byPath[name] = target
	base := strings.ToLower(path.Base(name))
	sp.byBase[base] = append(sp.byBase[base], target)
	sp.byMD5[hex.EncodeToString(h.Sum(nil))] = target
	return nil
}

func (sp *grampsSpool) addZip(zipPath string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return errors.New("the media file is not a zip archive")
	}
	defer zr.Close()
	for _, zf := range zr.File {
		if zf.FileInfo().IsDir() {
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			return fmt.Errorf("the media archive cannot be read: %w", err)
		}
		err = sp.add(zf.Name, rc)
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// find looks a Gramps media path up by its path, then by its file name if
// that is unambiguous, then by the checksum Gramps keeps of the file:
// media archives rarely keep the folders the paths in the XML name.
func (sp *grampsSpool) find(src, checksum string) string {
	clean := gramps.CleanPath(src)
	if f, ok := sp.byPath[clean]; ok {
		return f
	}
	for p, f := range sp.byPath {
		if strings.HasSuffix(clean, "/"+p) || strings.HasSuffix(p, "/"+clean) {
			return f
		}
	}
	if fs := sp.byBase[strings.ToLower(path.Base(clean))]; len(fs) == 1 {
		return fs[0]
	}
	return sp.byMD5[strings.ToLower(checksum)]
}

// storeGrampsFile moves a spooled file into the media store. Files of a
// kind GoTree does not keep, or too large, are skipped and so reported
// as missing.
func (s *Server) storeGrampsFile(file, name string) (store.NewMedia, bool, error) {
	f, err := os.Open(file)
	if err != nil {
		return store.NewMedia{}, false, err
	}
	defer f.Close()
	buffered := bufio.NewReaderSize(f, 4096)
	head, _ := buffered.Peek(512)
	mimeType, kind, ok := media.Detect(head, name)
	if !ok {
		return store.NewMedia{}, false, nil
	}
	stored, err := s.Files.Save(buffered, s.MaxUpload)
	if errors.Is(err, media.ErrTooLarge) {
		return store.NewMedia{}, false, nil
	}
	if err != nil {
		return store.NewMedia{}, false, err
	}
	in := store.NewMedia{
		SHA256: stored.SHA256, Mime: mimeType, Kind: string(kind), Size: stored.Size, OriginalName: name, Orientation: 1,
	}
	if kind == media.KindImage {
		s.readImageMeta(&in)
	}
	return in, true, nil
}
