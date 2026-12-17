package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/praetorianer777/gotree/internal/store"
)

// maxBody bounds JSON request bodies; uploads have their own limits.
const maxBody = 1 << 20

type errorBody struct {
	Error  string            `json:"error"`
	Fields map[string]string `json:"fields,omitempty"`
	// MissingScopes names what an API token lacks for the request: scopes,
	// and "private" for the private flag.
	MissingScopes []string `json:"missingScopes,omitempty"`
	// Code is a machine-readable reason the app reacts to, such as
	// codePasswordChange.
	Code string `json:"code,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, errorBody{Error: msg})
}

// writeStoreError maps store errors to HTTP responses; anything unexpected
// is logged and reported as a 500 without details.
func writeStoreError(w http.ResponseWriter, log *slog.Logger, err error) {
	var ve *store.ValidationError
	var re *store.RuleError
	switch {
	case errors.As(err, &re):
		writeError(w, http.StatusConflict, re.Error())
	case errors.As(err, &ve):
		writeJSON(w, http.StatusUnprocessableEntity, errorBody{Error: "invalid input", Fields: ve.Fields})
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not found")
	case errors.Is(err, store.ErrOwnerOnly), errors.Is(err, store.ErrNotOwnContent):
		writeError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, store.ErrNeedsPrivate):
		writeMissingScopes(w, []string{privateScope})
	case errors.Is(err, store.ErrApplied):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, "still in use")
	default:
		log.Error("request failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}

// decode reads a JSON body into v, rejecting unknown fields so typos in
// client code fail loudly instead of being silently dropped.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		if tooLarge(err) {
			writeError(w, http.StatusRequestEntityTooLarge, "the request body is larger than 1 MB")
			return false
		}
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return false
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid JSON: trailing data")
		return false
	}
	return true
}

func tooLarge(err error) bool {
	var mb *http.MaxBytesError
	return errors.As(err, &mb)
}

// writeBodyError answers a request whose body could not be read: 413 with
// msg when it is over its limit, else 400. Neither is the server's fault,
// so nothing is logged as an error: usually the client went away.
func writeBodyError(w http.ResponseWriter, err error, msg string) {
	if tooLarge(err) {
		writeError(w, http.StatusRequestEntityTooLarge, msg)
		return
	}
	writeError(w, http.StatusBadRequest, "the upload was interrupted")
}

// writeUploadError answers a failed read of the next part of a multipart
// upload of at most limit bytes.
func writeUploadError(w http.ResponseWriter, err error, limit int64) {
	if tooLarge(err) {
		writeError(w, http.StatusRequestEntityTooLarge, tooLargeMsg(limit))
		return
	}
	writeError(w, http.StatusBadRequest, "invalid upload")
}

func tooLargeMsg(limit int64) string {
	return fmt.Sprintf("the file is larger than %d MB", limit>>20)
}

// bodyReader remembers why reading the request body failed, so a failed
// copy can tell a client that went away from a disk that is full.
type bodyReader struct {
	r   io.Reader
	err error
}

func (b *bodyReader) Read(p []byte) (int, error) {
	n, err := b.r.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		b.err = err
	}
	return n, err
}

func pathID(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, "not found")
		return 0, false
	}
	return id, true
}

func queryInt(r *http.Request, name string, fallback int) int {
	v, err := strconv.Atoi(r.URL.Query().Get(name))
	if err != nil {
		return fallback
	}
	return v
}
