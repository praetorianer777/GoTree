package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/praetorianer777/gotree/internal/store"
)

func (s *Server) storyRoutes(r chi.Router) {
	r.Route("/stories", func(r chi.Router) {
		r.Get("/", s.listStories)
		r.Post("/", s.createStory)
		r.Get("/{id}", s.getStory)
		r.Put("/{id}", s.updateStory)
		r.Delete("/{id}", s.deleteStory)
	})
}

func (s *Server) listStories(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, err := s.Store.ListStories(r.Context(), actorFrom(r), store.StoryFilter{
		Query:    q.Get("q"),
		PersonID: int64(queryInt(r, "person", 0)),
		Kind:     q.Get("kind"),
		Mood:     q.Get("mood"),
		Year:     queryInt(r, "year", 0),
	})
	s.respond(w, http.StatusOK, list, err)
}

func (s *Server) createStory(w http.ResponseWriter, r *http.Request) {
	var in store.StoryInput
	if !decode(w, r, &in) {
		return
	}
	st, err := s.Store.CreateStory(r.Context(), actorFrom(r), in)
	s.respond(w, http.StatusCreated, st, err)
}

func (s *Server) getStory(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r, "id"); ok {
		st, err := s.Store.GetStory(r.Context(), actorFrom(r), id)
		s.respond(w, http.StatusOK, st, err)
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
	s.respond(w, http.StatusOK, st, err)
}

func (s *Server) deleteStory(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r, "id"); ok {
		s.noContent(w, s.Store.DeleteStory(r.Context(), actorFrom(r), id))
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
