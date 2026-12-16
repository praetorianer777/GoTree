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

// newAPIToken is a token request with the user's password: a token
// outlives the session, so a hijacked session must not be able to mint one.
type newAPIToken struct {
	store.APITokenInput
	CurrentPassword string `json:"currentPassword"`
}

// confirmPassword checks the signed-in user's password before a step a
// hijacked session must not be able to take alone, under the login
// throttle. It writes the error response and returns false if the
// password is wrong.
func (s *Server) confirmPassword(w http.ResponseWriter, r *http.Request, password string) bool {
	user := sessionFrom(r.Context()).User
	try, ok := s.throttle.reserve(s.clientIP(r), user.Username)
	if !ok {
		tooManyAttempts(w)
		return false
	}
	match, err := s.Store.CheckPassword(r.Context(), user.ID, password)
	if err != nil {
		try.release()
		writeStoreError(w, s.Log, err)
		return false
	}
	if !match {
		writeJSON(w, http.StatusUnprocessableEntity, errorBody{Error: "invalid input", Fields: map[string]string{"currentPassword": "is not your current password"}})
		return false
	}
	try.succeed()
	return true
}

func (s *Server) createAPIToken(w http.ResponseWriter, r *http.Request) {
	var in newAPIToken
	if !decode(w, r, &in) {
		return
	}
	if !s.confirmPassword(w, r, in.CurrentPassword) {
		return
	}
	t, err := s.Store.CreateAPIToken(r.Context(), actorFrom(r), in.APITokenInput)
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
