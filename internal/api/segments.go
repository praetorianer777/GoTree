package api

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/praetorianer777/gotree/internal/store"
	"github.com/praetorianer777/gotree/internal/transcript"
)

// maxTranscript bounds an uploaded transcript; hours of speech as WebVTT
// stay well below it.
const maxTranscript = 8 << 20

func (s *Server) segmentRoutes(r chi.Router) {
	read, write := s.need(store.ScopeMediaRead), s.mediaWrite(ownMedia)
	r.With(read).Get("/{id}/transcript", s.getTranscript)
	r.With(read).Get("/{id}/transcript.vtt", s.transcriptVTT)
	r.With(write).Put("/{id}/transcript", s.putTranscript)
	r.With(write).Delete("/{id}/transcript", s.deleteTranscript)
	r.With(write).Put("/{id}/speakers", s.setSpeaker)
	r.With(write).Post("/{id}/voices", s.addVoice)
	r.With(write).Delete("/{id}/voices/{personID}", s.removeVoice)
}

func (s *Server) getTranscript(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r, "id"); ok {
		t, err := s.Store.Transcript(r.Context(), actorFrom(r), id)
		s.respond(w, http.StatusOK, t, err)
	}
}

// transcriptVTT serves the timed transcript as WebVTT, for a <track> and
// for download.
func (s *Server) transcriptVTT(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	t, err := s.Store.Transcript(r.Context(), actorFrom(r), id)
	if err != nil {
		writeStoreError(w, s.Log, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/vtt; charset=utf-8")
	if r.URL.Query().Get("download") == "1" {
		h.Set("Content-Disposition", `attachment; filename="transcript-`+strconv.FormatInt(id, 10)+`.vtt"`)
	}
	_ = transcript.WriteVTT(w, t.Cues())
}

// putTranscript replaces the timed transcript with the body: WebVTT, SRT,
// Whisper JSON or GoTree's segments JSON, recognised from the content
// unless ?format= names it.
func (s *Server) putTranscript(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	format := r.URL.Query().Get("format")
	switch format {
	case "", transcript.FormatVTT, transcript.FormatSRT, transcript.FormatWhisper, transcript.FormatSegments:
	default:
		writeError(w, http.StatusBadRequest, "format must be vtt, srt, whisper or json")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxTranscript))
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "the transcript is larger than 8 MB")
		return
	}
	cues, _, err := transcript.Parse(body, format)
	if err != nil {
		if errors.Is(err, transcript.ErrUnknownFormat) {
			writeError(w, http.StatusUnsupportedMediaType, "the transcript is not WebVTT, SRT, Whisper JSON or GoTree segments")
			return
		}
		writeJSON(w, http.StatusUnprocessableEntity, errorBody{Error: "invalid transcript", Fields: map[string]string{"transcript": err.Error()}})
		return
	}
	t, err := s.Store.ReplaceTranscript(r.Context(), actorFrom(r), id, cues)
	s.respond(w, http.StatusOK, t, err)
}

func (s *Server) deleteTranscript(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r, "id"); ok {
		s.noContent(w, s.Store.DeleteTranscript(r.Context(), actorFrom(r), id))
	}
}

func (s *Server) setSpeaker(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	var in store.SpeakerInput
	if ok && decode(w, r, &in) {
		t, err := s.Store.SetSpeaker(r.Context(), actorFrom(r), id, in)
		s.respond(w, http.StatusOK, t, err)
	}
}

func (s *Server) addVoice(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	var in store.VoiceInput
	if ok && decode(w, r, &in) {
		m, err := s.Store.AddVoice(r.Context(), actorFrom(r), id, in)
		s.respond(w, http.StatusOK, m, err)
	}
}

func (s *Server) removeVoice(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if personID, ok := pathID(w, r, "personID"); ok {
		s.noContent(w, s.Store.RemoveVoice(r.Context(), actorFrom(r), id, personID))
	}
}
