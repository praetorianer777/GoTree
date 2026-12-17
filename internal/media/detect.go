package media

import (
	"bytes"
	"net/http"
	"path/filepath"
	"strings"
)

// Kind groups media types for the UI.
type Kind string

// Kinds of media.
const (
	KindImage    Kind = "image"
	KindDocument Kind = "document"
	KindAudio    Kind = "audio"
	KindVideo    Kind = "video"
)

// allowed lists the accepted types. Anything that a browser could run as
// a page (HTML, SVG, XML) is deliberately absent.
var allowed = map[string]Kind{
	"image/jpeg":      KindImage,
	"image/png":       KindImage,
	"image/gif":       KindImage,
	"image/webp":      KindImage,
	"application/pdf": KindDocument,
	"audio/mpeg":      KindAudio,
	"audio/mp4":       KindAudio,
	"audio/ogg":       KindAudio,
	"audio/wav":       KindAudio,
	"audio/webm":      KindAudio,
	"video/mp4":       KindVideo,
	"video/quicktime": KindVideo,
	"video/webm":      KindVideo,
}

// UnsupportedPhotos are photo types Detect recognises but refuses: Go
// has no decoder for them, so GoTree could neither read their size nor
// render thumbnails, and most browsers do not show HEIC either.
var UnsupportedPhotos = map[string]bool{"image/heic": true, "image/heif": true, "image/avif": true}

// isoBrands maps the major brands of ISO base media files (MP4 and its
// relatives) that are not plain MP4 video to their type.
var isoBrands = map[string]string{
	"M4A ": "audio/mp4", "M4B ": "audio/mp4", "M4P ": "audio/mp4",
	"qt  ": "video/quicktime",
	"heic": "image/heic", "heix": "image/heic", "heim": "image/heic", "heis": "image/heic",
	"hevc": "image/heic", "hevx": "image/heic", "hevm": "image/heic", "hevs": "image/heic",
	"mif1": "image/heif", "msf1": "image/heif", "mif2": "image/heif",
	"avif": "image/avif", "avis": "image/avif", "avio": "image/avif",
	// Canon raw photos.
	"crx ": "image/x-canon-cr3",
}

// Detect identifies a file from its first bytes, using the file name only
// to tell apart containers the content cannot (MP4 audio vs. video, WebM
// audio vs. video). ok is false for types that are not accepted; mime is
// set even then, so callers can tell UnsupportedPhotos apart.
func Detect(head []byte, name string) (mime string, kind Kind, ok bool) {
	ext := strings.ToLower(filepath.Ext(name))
	switch {
	case len(head) >= 12 && bytes.Equal(head[4:8], []byte("ftyp")):
		// ISO base media is told apart by its major brand. Other brands
		// are the many flavours of MP4 video, unless the name says audio:
		// some encoders write M4A files with a video brand.
		var known bool
		if mime, known = isoBrands[string(head[8:12])]; !known {
			mime = "video/mp4"
		}
		if ext == ".m4a" && (mime == "video/mp4" || mime == "audio/mp4") {
			mime = "audio/mp4"
		}
	case bytes.HasPrefix(head, []byte{0x1A, 0x45, 0xDF, 0xA3}):
		if ext == ".weba" {
			mime = "audio/webm"
		} else {
			mime = "video/webm"
		}
	case bytes.HasPrefix(head, []byte("RIFF")) && len(head) >= 12 && bytes.Equal(head[8:12], []byte("WAVE")):
		mime = "audio/wav"
	case bytes.HasPrefix(head, []byte("ID3")) || (len(head) >= 2 && head[0] == 0xFF && head[1]&0xE0 == 0xE0):
		mime = "audio/mpeg"
	default:
		mime, _, _ = strings.Cut(http.DetectContentType(head), ";")
		if mime == "application/ogg" {
			mime = "audio/ogg"
		}
	}
	kind, ok = allowed[mime]
	return mime, kind, ok
}
