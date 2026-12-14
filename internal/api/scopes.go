package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/praetorianer777/gotree/internal/store"
)

// access is what an API token needs for a route. Every route a token can
// reach declares one (TestEveryTokenRouteDeclaresScopes); browser sessions
// are not affected.
type access struct {
	scopes []store.Scope
	// private routes show data that cannot be reduced for a token without
	// the private flag, so such a token is refused instead.
	private bool
	// own says how a write route treats a token limited to its own content.
	own ownRule
}

type ownRule int

const (
	// ownRefused: the route changes existing data the token may not own.
	ownRefused ownRule = iota
	// ownCreates: the route only adds new data.
	ownCreates
	// ownStory, ownMedia: the route changes the story or medium {id}.
	ownStory
	ownMedia
	// ownStoryExternal: the route changes the story {externalId}, or
	// creates it.
	ownStoryExternal
	// ownRegion: the route changes the medium of face tag {regionID}.
	ownRegion
)

func need(scopes ...store.Scope) access { return access{scopes: scopes} }

func (a access) withPrivate() access { a.private = true; return a }

func (a access) creates() access { a.own = ownCreates; return a }

func (a access) owns(rule ownRule) access { a.own = rule; return a }

// privateScope stands for the private flag in missingScopes.
const privateScope = "private"

// need is s.allow for the common case.
func (s *Server) need(scopes ...store.Scope) func(http.Handler) http.Handler {
	return s.allow(need(scopes...))
}

// allow checks a token against what the route needs. A refusal is a 403
// that names every missing scope, in the body and, as RFC 6750 asks, in
// WWW-Authenticate.
func (s *Server) allow(acc access) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sess := sessionFrom(r.Context())
			if sess.TokenID == 0 {
				next.ServeHTTP(w, r)
				return
			}
			var missing []string
			for _, sc := range acc.scopes {
				if !sess.Scopes.Has(sc) {
					missing = append(missing, string(sc))
				}
			}
			if acc.private && !sess.Private {
				missing = append(missing, privateScope)
			}
			if len(missing) > 0 {
				w.Header().Set("WWW-Authenticate", `Bearer error="insufficient_scope", scope="`+strings.Join(missing, " ")+`"`)
				writeJSON(w, http.StatusForbidden, errorBody{
					Error:         "this API token lacks " + strings.Join(missing, ", "),
					MissingScopes: missing,
				})
				return
			}
			if sess.OwnContentOnly && !readMethod(r.Method) {
				if err := s.checkOwn(r, acc.own); err != nil {
					s.ownError(w, err)
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func readMethod(method string) bool {
	return method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions
}

func (s *Server) checkOwn(r *http.Request, rule ownRule) error {
	ctx, a := r.Context(), actorFrom(r)
	id := func(name string) int64 {
		n, _ := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
		return n
	}
	switch rule {
	case ownCreates:
		return nil
	case ownStory:
		return s.Store.CheckOwnContent(ctx, a, "story", id("id"))
	case ownMedia:
		return s.Store.CheckOwnContent(ctx, a, "media", id("id"))
	case ownRegion:
		mediaID, err := s.Store.MediaOfRegion(ctx, a, id("regionID"))
		if err != nil {
			return err
		}
		return s.Store.CheckOwnContent(ctx, a, "media", mediaID)
	case ownStoryExternal:
		externalID, err := externalID(r)
		if err != nil {
			return store.ErrNotFound
		}
		return s.Store.CheckOwnStoryByExternalID(ctx, a, externalID)
	}
	return store.ErrNotOwnContent
}

func (s *Server) ownError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotOwnContent) {
		writeError(w, http.StatusForbidden, err.Error())
		return
	}
	writeStoreError(w, s.Log, err)
}

// checkOwnStoryLink refuses a token limited to its own content to attach a
// medium to a story it did not create.
func (s *Server) checkOwnStoryLink(w http.ResponseWriter, r *http.Request, entityType string, entityID int64) bool {
	if entityType != "story" {
		return true
	}
	if err := s.Store.CheckOwnContent(r.Context(), actorFrom(r), "story", entityID); err != nil {
		s.ownError(w, err)
		return false
	}
	return true
}

// livingFilter answers err, or returns the filter that hides living
// people's details from a token without the private flag (nil otherwise).
func (s *Server) livingFilter(w http.ResponseWriter, r *http.Request, err error) (*store.LivingFilter, bool) {
	if err != nil {
		writeStoreError(w, s.Log, err)
		return nil, false
	}
	f, err := s.Store.LivingFilter(r.Context(), actorFrom(r))
	if err != nil {
		writeStoreError(w, s.Log, err)
		return nil, false
	}
	return f, true
}
