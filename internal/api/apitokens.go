package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/praetorianer777/gotree/docs"
	"github.com/praetorianer777/gotree/internal/store"
)

// apiTokenRoutes manage the user's API tokens. They run behind
// requireBrowserSession, without requireEditor: a viewer may still create
// read tokens.
func (s *Server) apiTokenRoutes(r chi.Router) {
	r.Get("/tokens", s.listAPITokens)
	r.Post("/tokens", s.createAPIToken)
	r.Delete("/tokens/{id}", s.revokeAPIToken)
}

func (s *Server) listAPITokens(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListAPITokens(r.Context(), actorFrom(r))
	s.respond(w, http.StatusOK, list, err)
}

func (s *Server) createAPIToken(w http.ResponseWriter, r *http.Request) {
	var in store.APITokenInput
	if !decode(w, r, &in) {
		return
	}
	t, err := s.Store.CreateAPIToken(r.Context(), actorFrom(r), in)
	if err == nil {
		s.Log.Info("API token created", "user", sessionFrom(r.Context()).User.Username, "token", t.Name, "scopes", t.Scopes.String(), "private", t.Private)
	}
	s.respond(w, http.StatusCreated, t, err)
}

func (s *Server) revokeAPIToken(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r, "id"); ok {
		s.noContent(w, s.Store.RevokeAPIToken(r.Context(), actorFrom(r), id))
	}
}

func (s *Server) openAPI(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(docs.OpenAPI)
}
