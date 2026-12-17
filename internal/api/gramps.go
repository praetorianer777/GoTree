package api

import (
	"archive/zip"
	"bufio"
	"context"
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
	if !s.checkImport(w, r, mode) {
		return
	}
	release, ok := s.startHeavy(w)
	if !ok {
		return
	}
	defer release()
	// A package or media archive carries every photo of the tree, so it may
	// be far larger than one uploaded file.
	limit := s.MaxUpload * 20
	// Photos do not compress, the XML does by far; the parsed XML is held
	// in memory, so it gets a budget of its own.
	lim := gramps.Limits{XML: 2 * s.MaxUpload, Total: 2 * limit}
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
			writeUploadError(w, err, limit)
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
		body := &bodyReader{r: part}
		if target != "" {
			err = spoolTo(target, body)
		}
		part.Close()
		if body.err != nil {
			writeBodyError(w, body.err, fmt.Sprintf("the upload is larger than %d MB", limit>>20))
			return
		}
		if err != nil {
			s.Log.Error("spool gramps upload", "err", err)
			writeError(w, http.StatusInternalServerError, "could not store the file")
			return
		}
	}
	if dataPath == "" {
		writeError(w, http.StatusBadRequest, "no file in the upload")
		return
	}

	db, err := readGrampsXML(dataPath, lim)
	if errors.Is(err, gramps.ErrTooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, tooLargeUnpacked(lim))
		return
	}
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	sp := newGrampsSpool(r.Context(), filepath.Join(dir, "files"), db, s.MaxUpload, lim.Total)
	if err := os.Mkdir(sp.dir, 0o750); err != nil {
		writeStoreError(w, s.Log, err)
		return
	}
	err = sp.addPackage(dataPath)
	if err == nil && zipPath != "" {
		err = sp.addZip(zipPath)
	}
	if errors.Is(err, gramps.ErrTooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, tooLargeUnpacked(lim))
		return
	}
	if r.Context().Err() != nil {
		return
	}
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	files := map[string]store.NewMedia{}
	var saved []string
	var releases []func()
	defer func() {
		for _, release := range releases {
			release()
		}
		s.removeUnusedFiles(saved...)
	}()
	for _, o := range db.Objects {
		if r.Context().Err() != nil {
			return
		}
		file := sp.find(o.File.Src, o.File.Checksum)
		if file == "" {
			continue
		}
		in, release, err := s.storeGrampsFile(file, path.Base(gramps.CleanPath(o.File.Src)))
		if err != nil {
			writeStoreError(w, s.Log, err)
			return
		}
		if release != nil {
			files[o.Handle] = in
			saved = append(saved, in.SHA256)
			releases = append(releases, release)
		}
	}

	report, err := s.Store.ImportGramps(r.Context(), actorFrom(r), db, files, mode)
	// A replace drops every person, and with them their Immich links.
	s.state().forgetSeen(actorFrom(r).TreeID)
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

// checkImport refuses an import the tree cannot take before any of the
// upload is read, so that a refused import costs no parsing.
func (s *Server) checkImport(w http.ResponseWriter, r *http.Request, mode string) bool {
	err := s.Store.CheckImport(r.Context(), actorFrom(r), mode)
	if errors.Is(err, store.ErrTreeNotEmpty) {
		writeError(w, http.StatusConflict, err.Error())
		return false
	}
	if err != nil {
		writeStoreError(w, s.Log, err)
		return false
	}
	return true
}

func tooLargeUnpacked(lim gramps.Limits) string {
	return fmt.Sprintf("the upload unpacks to more than allowed: %d MB of Gramps XML, %d MB in all", lim.XML>>20, lim.Total>>20)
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

// readGrampsXML reads the XML of a .gramps file or a .gpkg package.
func readGrampsXML(dataPath string, lim gramps.Limits) (*gramps.Database, error) {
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
		return gramps.ReadPackage(f, lim)
	}
	return gramps.Parse(f, lim.XML)
}

// grampsSpool holds the media files of an upload on disk, findable the
// ways Gramps refers to them. Only files the XML may refer to are kept,
// each at most maxFile bytes, and all files read together, kept or not,
// at most left bytes.
type grampsSpool struct {
	dir     string
	n       int
	maxFile int64
	left    int64
	bases   map[string]bool
	sums    map[string]bool
	byPath  map[string]string
	// bySuffix holds the shorter paths each spooled path ends in, so that
	// find needs no scan over all files.
	bySuffix map[string]string
	byBase   map[string][]string
	byMD5    map[string]string
	// kept and maxKept bound the spooled files to twice the objects in
	// the XML, as a package and a media zip may both hold them; any more
	// can only be padding.
	kept, maxKept int
	ctx           context.Context
}

func newGrampsSpool(ctx context.Context, dir string, db *gramps.Database, maxFile, total int64) *grampsSpool {
	sp := &grampsSpool{
		dir: dir, maxFile: maxFile, left: total, maxKept: 2 * len(db.Objects), ctx: ctx,
		bases: map[string]bool{}, sums: map[string]bool{},
		byPath: map[string]string{}, bySuffix: map[string]string{}, byBase: map[string][]string{}, byMD5: map[string]string{},
	}
	for _, o := range db.Objects {
		sp.bases[strings.ToLower(path.Base(gramps.CleanPath(o.File.Src)))] = true
		if o.File.Checksum != "" {
			sp.sums[strings.ToLower(o.File.Checksum)] = true
		}
	}
	return sp
}

// addPackage spools the media files of a .gpkg; a .gramps file has none.
func (sp *grampsSpool) addPackage(dataPath string) error {
	f, err := os.Open(dataPath)
	if err != nil {
		return err
	}
	defer f.Close()
	head := make([]byte, 64<<10)
	n, _ := io.ReadFull(f, head)
	if !gramps.IsPackage(head[:n]) {
		return nil
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return gramps.PackageFiles(f, sp.left, sp.add)
}

// add spools a file whose name or, failing that, checksum the XML refers
// to. Files larger than maxFile would not be stored, so are skipped.
func (sp *grampsSpool) add(name string, size int64, r io.Reader) error {
	if err := sp.ctx.Err(); err != nil {
		return err
	}
	name = gramps.CleanPath(name)
	base := strings.ToLower(path.Base(name))
	byName := sp.bases[base]
	if (!byName && len(sp.sums) == 0) || size > sp.maxFile {
		return nil
	}
	if size > sp.left {
		return gramps.ErrTooLarge
	}
	if sp.kept >= sp.maxKept {
		return nil
	}
	sp.n++
	target := filepath.Join(sp.dir, strconv.Itoa(sp.n))
	f, err := os.Create(target)
	if err != nil {
		return err
	}
	h := md5.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(r, min(sp.maxFile, sp.left)+1))
	sp.left -= n
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	sum := hex.EncodeToString(h.Sum(nil))
	switch {
	case err != nil:
		os.Remove(target)
		return err
	case sp.left < 0:
		os.Remove(target)
		return gramps.ErrTooLarge
	case n > sp.maxFile || (!byName && !sp.sums[sum]):
		return os.Remove(target)
	}
	sp.kept++
	sp.byPath[name] = target
	for i, depth := strings.IndexByte(name, '/'), 0; i >= 0 && depth < maxSuffixDepth; i, depth = strings.IndexByte(name, '/'), depth+1 {
		name = name[i+1:]
		if _, ok := sp.bySuffix[name]; !ok {
			sp.bySuffix[name] = target
		}
	}
	sp.byBase[base] = append(sp.byBase[base], target)
	sp.byMD5[sum] = target
	return nil
}

// maxSuffixDepth bounds how many of its shorter paths a spooled path is
// indexed under, so that a path of thousands of folders cannot blow up
// the index. Real media paths are far shallower.
const maxSuffixDepth = 32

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
		size := int64(min(zf.UncompressedSize64, uint64(sp.maxFile)+1))
		rc, err := zf.Open()
		if err != nil {
			return fmt.Errorf("the media archive cannot be read: %w", err)
		}
		err = sp.add(zf.Name, size, rc)
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// find looks a Gramps media path up by its path, or a path one of the
// two ends in, then by its file name if that is unambiguous, then by the
// checksum Gramps keeps of the file: media archives rarely keep the
// folders the paths in the XML name.
func (sp *grampsSpool) find(src, checksum string) string {
	clean := gramps.CleanPath(src)
	for p := clean; ; {
		if f, ok := sp.byPath[p]; ok {
			return f
		}
		i := strings.IndexByte(p, '/')
		if i < 0 {
			break
		}
		p = p[i+1:]
	}
	if f, ok := sp.bySuffix[clean]; ok {
		return f
	}
	if fs := sp.byBase[strings.ToLower(path.Base(clean))]; len(fs) == 1 {
		return fs[0]
	}
	return sp.byMD5[strings.ToLower(checksum)]
}

// storeGrampsFile moves a spooled file into the media store, held until
// release is called. Files of a kind GoTree does not keep, too large or
// with too many pixels are skipped, release is nil, and so they are
// reported as missing.
func (s *Server) storeGrampsFile(file, name string) (in store.NewMedia, release func(), err error) {
	f, err := os.Open(file)
	if err != nil {
		return store.NewMedia{}, nil, err
	}
	defer f.Close()
	buffered := bufio.NewReaderSize(f, 4096)
	head, _ := buffered.Peek(512)
	mimeType, kind, ok := media.Detect(head, name)
	if !ok {
		return store.NewMedia{}, nil, nil
	}
	stored, release, err := s.Files.SaveHeld(buffered, s.MaxUpload)
	if errors.Is(err, media.ErrTooLarge) {
		return store.NewMedia{}, nil, nil
	}
	if err != nil {
		return store.NewMedia{}, nil, err
	}
	in = store.NewMedia{
		SHA256: stored.SHA256, Mime: mimeType, Kind: string(kind), Size: stored.Size, OriginalName: name, Orientation: 1,
	}
	if kind == media.KindImage {
		s.readImageMeta(&in)
		if in.Width != nil && media.CheckPixels(*in.Width, *in.Height) != nil {
			release()
			s.removeUnusedFiles(in.SHA256)
			return store.NewMedia{}, nil, nil
		}
	}
	return in, release, nil
}
