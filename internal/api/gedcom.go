package api

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/praetorianer777/gotree/internal/gedcom"
	"github.com/praetorianer777/gotree/internal/store"
)

// importGEDCOM reads an uploaded .ged file, or the .ged inside a zip
// (GEDZIP or a zipped export), and imports it.
func (s *Server) importGEDCOM(w http.ResponseWriter, r *http.Request) {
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
	r.Body = http.MaxBytesReader(w, r.Body, s.MaxUpload+1<<20)
	mr, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "expected a multipart upload")
		return
	}
	var data []byte
	var name string
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid upload")
			return
		}
		if part.FormName() == "file" {
			name = part.FileName()
			data, err = io.ReadAll(part)
			part.Close()
			if err != nil {
				writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("the file is larger than %d MB", s.MaxUpload>>20))
				return
			}
			break
		}
		part.Close()
	}
	if data == nil {
		writeError(w, http.StatusBadRequest, "no file in the upload")
		return
	}

	var zipped []byte
	if bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		zipped = data
		inner, err := gedcomFromZip(data, s.MaxUpload)
		if errors.Is(err, errGEDCOMTooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("the GEDCOM file in the zip is larger than %d MB", s.MaxUpload>>20))
			return
		}
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		data = inner
	}
	doc, err := gedcom.Parse(data)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	var files map[string]store.NewMedia
	if zipped != nil {
		var release func()
		files, release, err = s.gedzipMedia(r.Context(), zipped, doc)
		if release != nil {
			defer release()
		}
		if err != nil {
			writeStoreError(w, s.Log, err)
			return
		}
	}
	report, err := s.Store.ImportGEDCOMWithMedia(r.Context(), actorFrom(r), doc, files, mode)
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
	s.Log.Info("gedcom imported", "file", name, "persons", report.Counts["persons"], "ms", report.DurationMS)
	writeJSON(w, http.StatusOK, report)
}

var errGEDCOMTooLarge = errors.New("the GEDCOM file is too large")

// gedzipMedia stores the files a zip bundles for the OBJE records of doc,
// as a GEDZIP archive does, by the xref of their record. The files are
// held until release is called, which also removes those the import did
// not use. Files GoTree does not keep, or that are too large, are left
// out and so reported as missing.
func (s *Server) gedzipMedia(ctx context.Context, data []byte, doc *gedcom.Document) (files map[string]store.NewMedia, release func(), err error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, nil, err
	}
	byName := map[string]*zip.File{}
	for _, f := range zr.File {
		byName[zipKey(f.Name)] = f
	}
	tmpRoot := filepath.Join(s.Files.Root, "tmp")
	if err := os.MkdirAll(tmpRoot, 0o750); err != nil {
		return nil, nil, err
	}
	dir, err := os.MkdirTemp(tmpRoot, "gedzip-*")
	if err != nil {
		return nil, nil, err
	}
	var saved []string
	var releases []func()
	release = func() {
		for _, r := range releases {
			r()
		}
		s.removeUnusedFiles(saved...)
		os.RemoveAll(dir)
	}
	files = map[string]store.NewMedia{}
	stored := map[*zip.File]store.NewMedia{}
	for _, r := range doc.Records {
		if r.Tag != "OBJE" || r.Xref == "" {
			continue
		}
		for _, fn := range r.All("FILE") {
			zf, ok := byName[zipKey(fn.Value)]
			if !ok {
				continue
			}
			if in, ok := stored[zf]; ok {
				files[r.Xref] = in
				break
			}
			if ctx.Err() != nil {
				return nil, release, ctx.Err()
			}
			in, held, err := s.storeZipFile(zf, filepath.Join(dir, "file"))
			if err != nil {
				return nil, release, err
			}
			if held != nil {
				files[r.Xref], stored[zf] = in, in
				saved = append(saved, in.SHA256)
				releases = append(releases, held)
			}
			break
		}
	}
	return files, release, nil
}

// zipKey is how a FILE path and a zip entry are matched: relative, with
// forward slashes, case ignored.
func zipKey(name string) string {
	name = strings.ReplaceAll(strings.TrimSpace(name), "\\", "/")
	return strings.ToLower(strings.TrimPrefix(path.Clean("/"+name), "/"))
}

// storeZipFile unpacks one zip entry to target and moves it into the
// media store; see storeGrampsFile.
func (s *Server) storeZipFile(zf *zip.File, target string) (store.NewMedia, func(), error) {
	if zf.UncompressedSize64 > uint64(s.MaxUpload) {
		return store.NewMedia{}, nil, nil
	}
	rc, err := zf.Open()
	if err != nil {
		return store.NewMedia{}, nil, err
	}
	defer rc.Close()
	f, err := os.Create(target)
	if err != nil {
		return store.NewMedia{}, nil, err
	}
	defer os.Remove(target)
	// The size in the zip may lie; the limit holds anyway.
	n, err := io.Copy(f, io.LimitReader(rc, s.MaxUpload+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return store.NewMedia{}, nil, err
	}
	if n > s.MaxUpload {
		return store.NewMedia{}, nil, nil
	}
	return s.storeGrampsFile(target, path.Base(zf.Name))
}

// gedcomFromZip returns the GEDCOM file inside a zip: gedcom.ged as
// GEDZIP names it, else the only .ged file, of at most limit bytes.
func gedcomFromZip(data []byte, limit int64) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("the zip file cannot be read: %w", err)
	}
	var found []*zip.File
	for _, f := range zr.File {
		if strings.EqualFold(path.Ext(f.Name), ".ged") {
			if strings.EqualFold(f.Name, "gedcom.ged") {
				found = []*zip.File{f}
				break
			}
			found = append(found, f)
		}
	}
	switch len(found) {
	case 0:
		return nil, errors.New("the zip file contains no .ged file")
	case 1:
	default:
		return nil, errors.New("the zip file contains several .ged files; upload the one you want")
	}
	if found[0].UncompressedSize64 > uint64(limit) {
		return nil, errGEDCOMTooLarge
	}
	rc, err := found[0].Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	// The size in the zip may lie; the limit holds anyway.
	out, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err == nil && int64(len(out)) > limit {
		return nil, errGEDCOMTooLarge
	}
	return out, err
}
