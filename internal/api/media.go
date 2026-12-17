package api

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/praetorianer777/gotree/internal/media"
	"github.com/praetorianer777/gotree/internal/store"
)

func (s *Server) mediaRoutes(r chi.Router) {
	r.Route("/media", func(r chi.Router) {
		read := s.need(store.ScopeMediaRead)
		r.With(read).Get("/", s.listMedia)
		r.With(s.mediaWrite(ownCreates)).Post("/", s.uploadMedia)
		r.With(read).Get("/{id}", s.getMedia)
		r.With(s.mediaWrite(ownMedia)).Put("/{id}", s.updateMedia)
		r.With(s.mediaWrite(ownMedia)).Delete("/{id}", s.deleteMedia)
		r.With(read).Get("/{id}/file", s.mediaFile)
		r.With(read).Get("/{id}/thumb", s.mediaThumb)
		r.With(s.mediaWrite(ownMedia)).Post("/{id}/links", s.linkMedia)
		r.With(s.mediaWrite(ownMedia)).Delete("/{id}/links/{type}/{entityID}", s.unlinkMedia)
		r.With(s.mediaWrite(ownMedia)).Post("/{id}/regions", s.addRegion)
		r.With(s.mediaWrite(ownRegion)).Put("/regions/{regionID}", s.updateRegion)
		r.With(s.mediaWrite(ownRegion)).Delete("/regions/{regionID}", s.deleteRegion)
		s.segmentRoutes(r)
	})
	r.With(s.need(store.ScopePersonsWrite, store.ScopeMediaRead)).Put("/persons/{id}/portrait", s.setPortrait)
}

func (s *Server) mediaWrite(rule ownRule) func(http.Handler) http.Handler {
	return s.allow(need(store.ScopeMediaWrite).owns(rule))
}

func (s *Server) listMedia(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var entityID int64
	if t := q.Get("entityType"); t != "" {
		var err error
		if entityID, err = strconv.ParseInt(q.Get("entityId"), 10, 64); err != nil {
			writeError(w, http.StatusBadRequest, "entityId is required with entityType")
			return
		}
	}
	if v := q.Get("voiceOf"); v != "" {
		personID, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "voiceOf must be a person id")
			return
		}
		list, err := s.Store.ListVoices(r.Context(), actorFrom(r), personID)
		s.respond(w, http.StatusOK, list, err)
		return
	}
	list, err := s.Store.ListMedia(r.Context(), actorFrom(r), q.Get("entityType"), entityID, queryInt(r, "limit", 100), queryInt(r, "offset", 0))
	s.respond(w, http.StatusOK, list, err)
}

// uploadMedia streams one file ("file" part of a multipart form) to disk,
// identifies it from its content and reads its photo metadata. An
// optional ?entityType=&entityId= links it in the same step, ?voiceOf=
// records whose voice a recording keeps.
func (s *Server) uploadMedia(w http.ResponseWriter, r *http.Request) {
	var voiceOf *int64
	if v := r.URL.Query().Get("voiceOf"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "voiceOf must be a person id")
			return
		}
		voiceOf = &id
	}
	var link *store.MediaLinkInput
	if t := r.URL.Query().Get("entityType"); t != "" {
		id, err := strconv.ParseInt(r.URL.Query().Get("entityId"), 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "entityId is required with entityType")
			return
		}
		link = &store.MediaLinkInput{EntityType: t, EntityID: id}
		if !s.checkOwnStoryLink(w, r, t, id) {
			return
		}
	}

	// The multipart framing adds a little to the file itself.
	r.Body = http.MaxBytesReader(w, r.Body, s.MaxUpload+1<<20)
	mr, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "expected a multipart upload")
		return
	}
	var part *multipart.Part
	for {
		part, err = mr.NextPart()
		if errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, "no file in the upload")
			return
		}
		if err != nil {
			writeUploadError(w, err, s.MaxUpload)
			return
		}
		if part.FormName() == "file" {
			break
		}
	}
	defer part.Close()

	body := &bodyReader{r: part}
	buffered := bufio.NewReaderSize(body, 4096)
	head, _ := buffered.Peek(512)
	mimeType, kind, ok := media.Detect(head, part.FileName())
	if !ok && media.UnsupportedPhotos[mimeType] {
		writeError(w, http.StatusUnsupportedMediaType, "HEIC and AVIF photos are not supported; save the photo as JPEG and upload that")
		return
	}
	if !ok {
		writeError(w, http.StatusUnsupportedMediaType, "this kind of file is not supported; use JPEG, PNG, GIF, WebP, PDF, MP3, M4A, OGG, WAV, MP4, MOV or WebM")
		return
	}
	stored, release, err := s.Files.SaveHeld(buffered, s.MaxUpload)
	if errors.Is(err, media.ErrTooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, tooLargeMsg(s.MaxUpload))
		return
	}
	if body.err != nil {
		writeBodyError(w, body.err, tooLargeMsg(s.MaxUpload))
		return
	}
	if err != nil {
		s.Log.Error("store upload", "err", err)
		writeError(w, http.StatusInternalServerError, "could not store the file")
		return
	}

	in := store.NewMedia{
		SHA256: stored.SHA256, Mime: mimeType, Kind: string(kind), Size: stored.Size,
		OriginalName: filepath.Base(part.FileName()), Orientation: 1, VoiceOf: voiceOf,
	}
	if kind == media.KindImage {
		s.readImageMeta(&in)
		if in.Width != nil && media.CheckPixels(*in.Width, *in.Height) != nil {
			release()
			s.removeFiles(stored.SHA256)
			writeError(w, http.StatusUnprocessableEntity, media.ErrTooManyPixels.Error())
			return
		}
	}
	m, created, err := s.Store.CreateMedia(r.Context(), actorFrom(r), in, link)
	release()
	if err != nil {
		s.removeFiles(stored.SHA256)
		writeStoreError(w, s.Log, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, m)
}

func (s *Server) readImageMeta(in *store.NewMedia) {
	path, err := s.Files.Path(in.SHA256)
	if err != nil {
		return
	}
	if in.Mime == "image/jpeg" {
		if f, err := os.Open(path); err == nil {
			meta := media.ReadMeta(f)
			f.Close()
			in.Orientation, in.TakenAt, in.Lat, in.Lng = meta.Orientation, meta.TakenAt, meta.Lat, meta.Lng
			for _, reg := range meta.Regions {
				in.Regions = append(in.Regions, store.RegionInput{Name: reg.Name, X: reg.X, Y: reg.Y, W: reg.W, H: reg.H})
			}
		}
	}
	if w, h, err := media.DisplaySize(path, in.Orientation); err == nil {
		in.Width, in.Height = &w, &h
	}
}

func (s *Server) getMedia(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r, "id"); ok {
		m, err := s.Store.GetMedia(r.Context(), actorFrom(r), id)
		s.respond(w, http.StatusOK, m, err)
	}
}

func (s *Server) updateMedia(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	var in store.MediaUpdate
	if ok && decode(w, r, &in) {
		m, err := s.Store.UpdateMedia(r.Context(), actorFrom(r), id, in)
		s.respond(w, http.StatusOK, m, err)
	}
}

func (s *Server) deleteMedia(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	unused, err := s.Store.DeleteMedia(r.Context(), actorFrom(r), id)
	if err != nil {
		writeStoreError(w, s.Log, err)
		return
	}
	s.removeFiles(unused...)
	w.WriteHeader(http.StatusNoContent)
}

// mediaFile serves the original; range requests let players seek. A linked
// photo comes from Immich. See privateMediaCache for the caching.
func (s *Server) mediaFile(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	a := actorFrom(r)
	m, err := s.Store.GetMedia(r.Context(), a, id)
	if err != nil {
		writeStoreError(w, s.Log, err)
		return
	}
	if m.Linked() {
		s.serveLinkedFile(w, r, a, m)
		return
	}
	path, err := s.Files.Path(m.SHA256)
	if err != nil {
		writeStoreError(w, s.Log, err)
		return
	}
	f, err := os.Open(path)
	if err != nil {
		s.Log.Error("open media file", "id", id, "err", err)
		writeError(w, http.StatusNotFound, "the file is missing on the server")
		return
	}
	defer f.Close()
	h := w.Header()
	h.Set("Content-Type", m.Mime)
	h.Set("Cache-Control", privateMediaCache)
	h.Set("ETag", `"`+m.SHA256+`"`)
	// Only types that cannot run scripts are accepted, but in case a
	// browser thinks otherwise the file gets no powers. Chrome's PDF
	// viewer does not run in a sandboxed document, so PDFs skip that.
	if m.Mime == "application/pdf" {
		h.Set("Content-Security-Policy", "default-src 'none'; object-src 'self'; style-src 'unsafe-inline'")
	} else {
		h.Set("Content-Security-Policy", "sandbox; default-src 'none'; img-src 'self'; media-src 'self'")
	}
	disposition := "inline"
	if r.URL.Query().Get("download") == "1" {
		disposition = "attachment"
	}
	h.Set("Content-Disposition", fmt.Sprintf("%s; filename=%q", disposition, safeFilename(m)))
	http.ServeContent(w, r, "", parseTime(m.CreatedAt), f)
}

// privateMediaCache lets the browser keep media but makes it ask the server
// before every use. The URLs name a media id, not the content, and who may
// see a photo changes: it is made private, its person turns living, a
// member is removed, a share link is revoked, or another person signs in
// at the same browser. Clear-Site-Data on logout does not help there,
// because browsers ignore it over plain HTTP and it never runs when a
// session simply expires. A revalidation that still has access costs a
// 304 without a body.
const privateMediaCache = "private, no-cache"

func safeFilename(m store.Media) string {
	name := m.OriginalName
	if name == "" {
		name = fmt.Sprintf("media-%d", m.ID)
	}
	out := []rune{}
	for _, c := range name {
		if c < 32 || c == '"' || c == '\\' || c == 127 {
			c = '_'
		}
		out = append(out, c)
	}
	return string(out)
}

func parseTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339Nano, s)
	return t
}

func (s *Server) mediaThumb(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	a := actorFrom(r)
	m, err := s.Store.GetMedia(r.Context(), a, id)
	if err != nil {
		writeStoreError(w, s.Log, err)
		return
	}
	s.serveThumb(w, r, a, m, int64(max(queryInt(r, "region", 0), 0)), queryInt(r, "size", 256), false)
}

func (s *Server) linkMedia(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	var in store.MediaLinkInput
	if ok && decode(w, r, &in) && s.checkOwnStoryLink(w, r, in.EntityType, in.EntityID) {
		m, err := s.Store.LinkMedia(r.Context(), actorFrom(r), id, in)
		s.respond(w, http.StatusOK, m, err)
	}
}

func (s *Server) unlinkMedia(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	entityID, ok := pathID(w, r, "entityID")
	if !ok {
		return
	}
	s.noContent(w, s.Store.UnlinkMedia(r.Context(), actorFrom(r), id, chi.URLParam(r, "type"), entityID))
}

func (s *Server) addRegion(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	var in store.RegionInput
	if ok && decode(w, r, &in) {
		m, err := s.Store.AddRegion(r.Context(), actorFrom(r), id, in)
		s.respond(w, http.StatusCreated, m, err)
	}
}

func (s *Server) updateRegion(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "regionID")
	var in store.RegionInput
	if ok && decode(w, r, &in) {
		a := actorFrom(r)
		m, unused, err := s.Store.UpdateRegion(r.Context(), a, id, in)
		s.removeFiles(unused...)
		if err == nil && m.Linked() {
			if portrait, perr := s.Store.IsPortraitRegion(r.Context(), a, id); perr == nil && portrait {
				s.keepFaceCrop(r.Context(), a, m.ID, id)
			}
		}
		s.respond(w, http.StatusOK, m, err)
	}
}

func (s *Server) deleteRegion(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r, "regionID"); ok {
		m, unused, err := s.Store.DeleteRegion(r.Context(), actorFrom(r), id)
		if err == nil {
			s.removeFiles(unused...)
		}
		s.respond(w, http.StatusOK, m, err)
	}
}

func (s *Server) setPortrait(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	var in store.PortraitInput
	if ok && decode(w, r, &in) {
		a := actorFrom(r)
		p, err := s.Store.SetPortrait(r.Context(), a, id, in)
		if err == nil && in.MediaID != nil && in.RegionID != nil {
			s.keepFaceCrop(r.Context(), a, *in.MediaID, *in.RegionID)
		}
		s.respond(w, http.StatusOK, p, err)
	}
}
