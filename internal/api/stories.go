package api

import (
	"errors"
	"net/http"
	"net/url"

	"github.com/go-chi/chi/v5"
	"github.com/praetorianer777/gotree/internal/store"
)

func (s *Server) storyRoutes(r chi.Router) {
	r.Route("/stories", func(r chi.Router) {
		read := s.need(store.ScopeStoriesRead)
		own := func(rule ownRule) func(http.Handler) http.Handler {
			return s.allow(need(store.ScopeStoriesWrite).owns(rule))
		}
		r.With(read).Get("/", s.listStories)
		r.With(own(ownCreates)).Post("/", s.createStory)
		r.With(read).Get("/{id}", s.getStory)
		r.With(own(ownStory)).Put("/{id}", s.updateStory)
		r.With(own(ownStory)).Delete("/{id}", s.deleteStory)
		r.With(read).Get("/by-external/{externalId}", s.getStoryByExternalID)
		r.With(own(ownStoryExternal)).Put("/by-external/{externalId}", s.putStoryByExternalID)
		r.With(own(ownStoryExternal)).Delete("/by-external/{externalId}", s.deleteStoryByExternalID)
	})
}

// externalIDParam returns the external id from the path, percent-decoded.
// chi matches on the escaped path whenever it differs from the decoded one
// (r.URL.RawPath is set, e.g. for "%2F"), and then hands out the escaped
// parameter; otherwise the parameter is already decoded and must not be
// decoded twice, or an id such as "100%" would break.
func externalIDParam(w http.ResponseWriter, r *http.Request) (string, bool) {
	id, err := externalID(r)
	if err != nil {
		writeError(w, http.StatusNotFound, "not found")
		return "", false
	}
	return id, true
}

func externalID(r *http.Request) (string, error) {
	id := chi.URLParam(r, "externalId")
	if r.URL.RawPath != "" {
		return url.PathUnescape(id)
	}
	return id, nil
}

// externalIDTaken is the 409 answer for an external id another story has.
type externalIDTaken struct {
	Error string `json:"error"`
	// ID is the story that has the external id; left out when the caller
	// may not see that story.
	ID int64 `json:"id,omitempty"`
}

// respondStory is s.respond, but answers a taken external id with the id
// of the story that has it, and reduces living people for a token without
// the private flag.
func (s *Server) respondStory(w http.ResponseWriter, r *http.Request, status int, st store.Story, err error) {
	if taken, ok := errors.AsType[*store.ExternalIDTakenError](err); ok {
		body := externalIDTaken{Error: "externalId is already used", ID: taken.StoryID}
		if _, err := s.Store.GetStory(r.Context(), actorFrom(r), taken.StoryID); err != nil {
			body.ID = 0
		}
		writeJSON(w, http.StatusConflict, body)
		return
	}
	if f, ok := s.livingFilter(w, r, err); ok {
		writeJSON(w, status, f.Story(st))
	}
}

func (s *Server) listStories(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, err := s.Store.ListStories(r.Context(), actorFrom(r), store.StoryFilter{
		Query:      q.Get("q"),
		PersonID:   int64(queryInt(r, "person", 0)),
		Kind:       q.Get("kind"),
		Mood:       q.Get("mood"),
		Year:       queryInt(r, "year", 0),
		ExternalID: q.Get("externalId"),
	})
	if f, ok := s.livingFilter(w, r, err); ok {
		f.StoryRefs(list)
		writeJSON(w, http.StatusOK, list)
	}
}

func (s *Server) createStory(w http.ResponseWriter, r *http.Request) {
	var in store.StoryInput
	if !decode(w, r, &in) {
		return
	}
	st, err := s.Store.CreateStory(r.Context(), actorFrom(r), in)
	s.respondStory(w, r, http.StatusCreated, st, err)
}

func (s *Server) getStory(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r, "id"); ok {
		st, err := s.Store.GetStory(r.Context(), actorFrom(r), id)
		s.respondStory(w, r, http.StatusOK, st, err)
	}
}

func (s *Server) updateStory(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var in store.StoryInput
	if !decode(w, r, &in) {
		return
	}
	st, err := s.Store.UpdateStory(r.Context(), actorFrom(r), id, in)
	s.respondStory(w, r, http.StatusOK, st, err)
}

func (s *Server) deleteStory(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r, "id"); ok {
		s.noContent(w, s.Store.DeleteStory(r.Context(), actorFrom(r), id))
	}
}

func (s *Server) getStoryByExternalID(w http.ResponseWriter, r *http.Request) {
	if id, ok := externalIDParam(w, r); ok {
		st, err := s.Store.GetStoryByExternalID(r.Context(), actorFrom(r), id)
		s.respondStory(w, r, http.StatusOK, st, err)
	}
}

func (s *Server) putStoryByExternalID(w http.ResponseWriter, r *http.Request) {
	id, ok := externalIDParam(w, r)
	if !ok {
		return
	}
	var in store.StoryInput
	if !decode(w, r, &in) {
		return
	}
	st, created, err := s.Store.PutStoryByExternalID(r.Context(), actorFrom(r), id, in)
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	s.respondStory(w, r, status, st, err)
}

func (s *Server) deleteStoryByExternalID(w http.ResponseWriter, r *http.Request) {
	if id, ok := externalIDParam(w, r); ok {
		s.noContent(w, s.Store.DeleteStoryByExternalID(r.Context(), actorFrom(r), id))
	}
}

func (s *Server) shareStories(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r, "id"); ok {
		list, err := s.Store.ShareStories(r.Context(), shareFrom(r.Context()), id)
		s.respond(w, http.StatusOK, list, err)
	}
}

func (s *Server) shareStory(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r, "id"); ok {
		st, err := s.Store.ShareStory(r.Context(), shareFrom(r.Context()), id)
		s.respond(w, http.StatusOK, st, err)
	}
}
