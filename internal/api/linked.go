package api

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/praetorianer777/gotree/internal/immich"
	"github.com/praetorianer777/gotree/internal/media"
	"github.com/praetorianer777/gotree/internal/store"
)

// maxCachedLinkedThumb is the largest thumbnail of a linked photo kept on
// disk. Lists, tree cards and portraits use the smaller sizes and stay
// fast while Immich is slow or offline; the large view is rendered from
// Immich's preview on each request, so the cache stays small.
const maxCachedLinkedThumb = 512

// removeFiles deletes stored files (and their thumbnails) that no medium
// uses any more. For the key of a linked photo only its cached thumbnails
// exist; nothing is deleted in Immich. A file is kept when, by the time it
// is deleted, an upload holds it or another medium refers to it again: the
// caller's list of unused files was made before either could happen.
func (s *Server) removeFiles(shas ...string) {
	for _, sha := range shas {
		err := s.Files.RemoveUnused(sha, func() (bool, error) {
			return s.Store.FileInUse(context.Background(), sha)
		})
		if err != nil {
			s.Log.Warn("remove media file", "sha", sha, "err", err)
		}
	}
}

// linkedPreview fetches Immich's preview of a linked photo.
func (s *Server) linkedPreview(ctx context.Context, a store.Actor, m store.Media) (immich.Image, error) {
	if m.ImmichAssetID == nil {
		return immich.Image{}, immich.ErrNotFound
	}
	c, err := s.immichClient(ctx, a)
	if err != nil {
		return immich.Image{}, err
	}
	return c.AssetPreview(ctx, *m.ImmichAssetID)
}

// thumbFailure answers a thumbnail or file that could not be made. Share
// visitors only learn that it is not there.
func (s *Server) thumbFailure(w http.ResponseWriter, id int64, err error, public bool) {
	if status, _ := immichErrorInfo(err); status != 0 {
		if public {
			s.Log.Warn("immich for a share link", "media", id, "err", err)
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		s.writeImmichError(w, err)
		return
	}
	s.Log.Warn("thumbnail", "id", id, "err", err)
	writeError(w, http.StatusUnprocessableEntity, "could not render a thumbnail")
}

// serveThumb sends a JPEG thumbnail of a photo, cropped to a face tag when
// regionID is set. A linked photo comes from Immich: its face crop kept
// for a portrait first, then the cached thumbnail, then Immich's preview.
func (s *Server) serveThumb(w http.ResponseWriter, r *http.Request, a store.Actor, m store.Media, regionID int64, size int, public bool) {
	if m.Kind != string(media.KindImage) {
		writeError(w, http.StatusNotFound, "only photos have thumbnails")
		return
	}
	if !media.ValidSize(size) {
		writeError(w, http.StatusUnprocessableEntity, "could not render a thumbnail")
		return
	}
	var crop *media.Crop
	var cropSHA string
	if regionID > 0 {
		reg, err := s.Store.Region(r.Context(), a, m.ID, regionID)
		if err != nil {
			writeStoreError(w, s.Log, err)
			return
		}
		crop = &media.Crop{ID: reg.ID, X: reg.X, Y: reg.Y, W: reg.W, H: reg.H}
		cropSHA = reg.CropSHA256
	}
	var path string
	var err error
	switch {
	case m.Linked() && cropSHA != "":
		path, err = s.Files.Thumb(cropSHA, size, 1, nil)
	case m.Linked() && size > maxCachedLinkedThumb:
		var img immich.Image
		var data []byte
		if img, err = s.linkedPreview(r.Context(), a, m); err == nil {
			data, err = media.RenderJPEG(bytes.NewReader(img.Data), size, 1, crop)
		}
		if err != nil {
			s.thumbFailure(w, m.ID, err, public)
			return
		}
		w.Header().Set("Cache-Control", "private, max-age=3600")
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(data)
		return
	case m.Linked():
		// The render is shared with other requests for the thumbnail, so
		// this one going away must not cancel the fetch; the Immich client
		// still bounds it with its own timeout.
		ctx := context.WithoutCancel(r.Context())
		path, err = s.Files.ThumbFrom(m.SHA256, size, 1, crop, func() (io.ReadCloser, error) {
			img, err := s.linkedPreview(ctx, a, m)
			if err != nil {
				return nil, err
			}
			return io.NopCloser(bytes.NewReader(img.Data)), nil
		})
	default:
		path, err = s.Files.Thumb(m.SHA256, size, m.Orientation, crop)
	}
	if err != nil {
		s.thumbFailure(w, m.ID, err, public)
		return
	}
	w.Header().Set("Cache-Control", privateMediaCache)
	w.Header().Set("Content-Type", "image/jpeg")
	http.ServeFile(w, r, path)
}

// serveLinkedFile streams the original of a linked photo from Immich, or
// Immich's preview when the original is not a picture browsers show or
// is larger than the upload limit.
func (s *Server) serveLinkedFile(w http.ResponseWriter, r *http.Request, a store.Actor, m store.Media) {
	if m.ImmichAssetID == nil {
		s.writeImmichError(w, immich.ErrNotFound)
		return
	}
	c, err := s.immichClient(r.Context(), a)
	if err != nil {
		s.writeImmichError(w, err)
		return
	}
	name := safeFilename(m)
	o, err := c.Original(r.Context(), *m.ImmichAssetID, s.MaxUpload)
	if err != nil && !errors.Is(err, immich.ErrTooLarge) {
		s.writeImmichError(w, err)
		return
	}
	if err == nil {
		defer o.Body.Close()
		buffered := bufio.NewReaderSize(o.Body, 4096)
		head, _ := buffered.Peek(512)
		if mimeType, kind, ok := media.Detect(head, m.OriginalName); ok && kind == media.KindImage {
			if o.Size >= 0 {
				fileHeaders(w, r, mimeType, name)
				// With the length announced, a body cut short by Immich
				// ends in a broken download rather than a complete-looking
				// truncated photo.
				w.Header().Set("Content-Length", strconv.FormatInt(o.Size, 10))
				_, _ = io.CopyN(w, buffered, o.Size)
				return
			}
			served, err := s.serveUnsizedOriginal(w, r, buffered, mimeType, name)
			if err != nil {
				s.writeImmichError(w, fmt.Errorf("%w: %v", immich.ErrUnreachable, err))
				return
			}
			if served {
				return
			}
		}
	}
	img, err := c.AssetPreview(r.Context(), *m.ImmichAssetID)
	if err != nil {
		s.writeImmichError(w, err)
		return
	}
	fileHeaders(w, r, img.ContentType, previewName(name))
	_, _ = w.Write(img.Data)
}

// serveUnsizedOriginal sends an original whose length Immich did not
// announce. It is read to a temporary file first, so one larger than the
// upload limit falls back to the preview (served is false) instead of
// being cut off, and one Immich fails to send in full is not served.
func (s *Server) serveUnsizedOriginal(w http.ResponseWriter, r *http.Request, body io.Reader, mimeType, name string) (served bool, err error) {
	tmp, err := os.CreateTemp(s.Store.TempDir, "gotree-original-*")
	if err != nil {
		return false, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	n, err := io.Copy(tmp, io.LimitReader(body, s.MaxUpload+1))
	if err != nil {
		return false, err
	}
	if n > s.MaxUpload {
		return false, nil
	}
	fileHeaders(w, r, mimeType, name)
	http.ServeContent(w, r, "", time.Time{}, tmp)
	return true, nil
}

func fileHeaders(w http.ResponseWriter, r *http.Request, mimeType, name string) {
	h := w.Header()
	h.Set("Content-Type", mimeType)
	h.Set("Cache-Control", "private, max-age=3600")
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'; img-src 'self'; media-src 'self'")
	disposition := "inline"
	if r.URL.Query().Get("download") == "1" {
		disposition = "attachment"
	}
	h.Set("Content-Disposition", fmt.Sprintf("%s; filename=%q", disposition, name))
}

// faceCropSize is the longest side of the face crop kept for a portrait
// on a linked photo; the largest avatar asks for 256.
const faceCropSize = 512

// keepFaceCrop stores the face a portrait on a linked photo is cropped
// to, so the portrait shows while Immich is offline. It is best effort:
// without it the portrait still comes from Immich.
func (s *Server) keepFaceCrop(ctx context.Context, a store.Actor, mediaID, regionID int64) {
	if err := s.storeFaceCrop(ctx, a, mediaID, regionID); err != nil {
		s.Log.Warn("keep face crop", "media", mediaID, "region", regionID, "err", err)
	}
}

func (s *Server) storeFaceCrop(ctx context.Context, a store.Actor, mediaID, regionID int64) error {
	m, err := s.Store.GetMedia(ctx, a, mediaID)
	if err != nil || !m.Linked() {
		return err
	}
	reg, err := s.Store.Region(ctx, a, mediaID, regionID)
	if err != nil || reg.CropSHA256 != "" {
		return err
	}
	img, err := s.linkedPreview(ctx, a, m)
	if err != nil {
		return err
	}
	data, err := media.RenderJPEG(bytes.NewReader(img.Data), faceCropSize, 1, &media.Crop{ID: reg.ID, X: reg.X, Y: reg.Y, W: reg.W, H: reg.H})
	if err != nil {
		return err
	}
	stored, release, err := s.Files.SaveHeld(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	unused, err := s.Store.SetRegionCrop(ctx, a, mediaID, regionID, stored.SHA256)
	release()
	if err != nil {
		unused = append(unused, stored.SHA256)
	}
	s.removeFiles(unused...)
	return err
}
