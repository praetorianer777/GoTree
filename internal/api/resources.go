package api

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/praetorianer777/gotree/internal/gendate"
	"github.com/praetorianer777/gotree/internal/store"
)

func (s *Server) resourceRoutes(r chi.Router) {
	r.Route("/persons", func(r chi.Router) {
		read, write := s.need(store.ScopePersonsRead), s.need(store.ScopePersonsWrite)
		r.With(read).Get("/", s.listPersons)
		r.With(s.allow(need(store.ScopePersonsWrite).creates())).Post("/", s.createPerson)
		r.With(read).Get("/{id}", s.getPerson)
		r.With(write).Put("/{id}", s.updatePerson)
		r.With(write).Delete("/{id}", s.deletePerson)
		// A relative is a new person or a link between existing ones, in
		// families that may already exist.
		r.With(s.need(store.ScopeTreeWrite)).Post("/{id}/relatives", s.addRelative)
	})
	r.With(s.need(store.ScopeEventsRead)).Get("/dates/parse", parseDate)
	r.With(s.need(store.ScopeTreeRead)).Get("/tree/{id}", s.tree)
	r.Route("/families", func(r chi.Router) {
		write := s.need(store.ScopeFamiliesWrite)
		r.With(s.allow(need(store.ScopeFamiliesWrite).creates())).Post("/", s.createFamily)
		r.With(s.need(store.ScopeFamiliesRead)).Get("/{id}", s.getFamily)
		r.With(write).Put("/{id}", s.updateFamily)
		r.With(write).Delete("/{id}", s.deleteFamily)
		r.With(write).Put("/{id}/children/{childID}", s.setChild)
		r.With(write).Delete("/{id}/children/{childID}", s.removeChild)
	})
	r.Route("/events", func(r chi.Router) {
		write := s.need(store.ScopeEventsWrite)
		r.With(s.allow(need(store.ScopeEventsWrite).creates())).Post("/", s.createEvent)
		r.With(s.need(store.ScopeEventsRead)).Get("/{id}", s.getEvent)
		r.With(write).Put("/{id}", s.updateEvent)
		r.With(write).Delete("/{id}", s.deleteEvent)
	})
	r.Route("/places", func(r chi.Router) {
		read, write := s.need(store.ScopePlacesRead), s.need(store.ScopePlacesWrite)
		r.With(read).Get("/", s.listPlaces)
		r.With(s.allow(need(store.ScopePlacesWrite).creates())).Post("/", s.createPlace)
		r.With(read).Get("/{id}", s.getPlace)
		r.With(write).Put("/{id}", s.updatePlace)
		r.With(write).Delete("/{id}", s.deletePlace)
	})
}

// respond writes v, or maps err.
func (s *Server) respond(w http.ResponseWriter, status int, v any, err error) {
	if err != nil {
		writeStoreError(w, s.Log, err)
		return
	}
	writeJSON(w, status, v)
}

func (s *Server) noContent(w http.ResponseWriter, err error) {
	if err != nil {
		writeStoreError(w, s.Log, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listPersons(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListPersons(r.Context(), actorFrom(r), r.URL.Query().Get("q"), queryInt(r, "limit", 50), queryInt(r, "offset", 0))
	if f, ok := s.livingFilter(w, r, err); ok {
		f.Refs(list.Items)
		writeJSON(w, http.StatusOK, list)
	}
}

func (s *Server) createPerson(w http.ResponseWriter, r *http.Request) {
	var in store.PersonInput
	if !decode(w, r, &in) {
		return
	}
	p, err := s.Store.CreatePerson(r.Context(), actorFrom(r), in)
	if f, ok := s.livingFilter(w, r, err); ok {
		writeJSON(w, http.StatusCreated, f.PersonRecord(p))
	}
}

func (s *Server) getPerson(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	d, err := s.Store.GetPersonDetail(r.Context(), actorFrom(r), id)
	if f, ok := s.livingFilter(w, r, err); ok {
		writeJSON(w, http.StatusOK, f.Person(d))
	}
}

func (s *Server) updatePerson(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var in store.PersonInput
	if !decode(w, r, &in) {
		return
	}
	p, err := s.Store.UpdatePerson(r.Context(), actorFrom(r), id, in)
	if f, ok := s.livingFilter(w, r, err); ok {
		writeJSON(w, http.StatusOK, f.PersonRecord(p))
	}
}

func (s *Server) deletePerson(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r, "id"); ok {
		a := actorFrom(r)
		err := s.Store.DeletePerson(r.Context(), a, id)
		s.state().forgetSeen(a.TreeID)
		s.noContent(w, err)
	}
}

func (s *Server) createFamily(w http.ResponseWriter, r *http.Request) {
	var in store.FamilyInput
	if !decode(w, r, &in) {
		return
	}
	fam, err := s.Store.CreateFamily(r.Context(), actorFrom(r), in)
	s.respondFamily(w, r, http.StatusCreated, fam, err)
}

func (s *Server) getFamily(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r, "id"); ok {
		fam, err := s.Store.GetFamily(r.Context(), actorFrom(r), id)
		s.respondFamily(w, r, http.StatusOK, fam, err)
	}
}

func (s *Server) updateFamily(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var in store.FamilyInput
	if !decode(w, r, &in) {
		return
	}
	fam, err := s.Store.UpdateFamily(r.Context(), actorFrom(r), id, in)
	s.respondFamily(w, r, http.StatusOK, fam, err)
}

func (s *Server) deleteFamily(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r, "id"); ok {
		s.noContent(w, s.Store.DeleteFamily(r.Context(), actorFrom(r), id))
	}
}

func (s *Server) setChild(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	childID, ok := pathID(w, r, "childID")
	if !ok {
		return
	}
	var in store.ChildInput
	if !decode(w, r, &in) {
		return
	}
	fam, err := s.Store.SetChild(r.Context(), actorFrom(r), id, childID, in)
	s.respondFamily(w, r, http.StatusOK, fam, err)
}

func (s *Server) removeChild(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	childID, ok := pathID(w, r, "childID")
	if !ok {
		return
	}
	fam, err := s.Store.RemoveChild(r.Context(), actorFrom(r), id, childID)
	s.respondFamily(w, r, http.StatusOK, fam, err)
}

// respondFamily is s.respond for a family, reduced for a token without the
// private flag.
func (s *Server) respondFamily(w http.ResponseWriter, r *http.Request, status int, fam store.Family, err error) {
	if f, ok := s.livingFilter(w, r, err); ok {
		writeJSON(w, status, f.Family(fam))
	}
}

func (s *Server) createEvent(w http.ResponseWriter, r *http.Request) {
	var in store.EventInput
	if !decode(w, r, &in) {
		return
	}
	e, err := s.Store.CreateEvent(r.Context(), actorFrom(r), in)
	s.respondEvent(w, r, http.StatusCreated, e, err)
}

func (s *Server) getEvent(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r, "id"); ok {
		e, err := s.Store.GetEvent(r.Context(), actorFrom(r), id)
		s.respondEvent(w, r, http.StatusOK, e, err)
	}
}

// respondEvent is s.respond for an event, reduced for a token without the
// private flag.
func (s *Server) respondEvent(w http.ResponseWriter, r *http.Request, status int, e store.Event, err error) {
	if f, ok := s.livingFilter(w, r, err); ok {
		e, err = s.Store.FilterEvent(r.Context(), f, actorFrom(r), e)
		s.respond(w, status, e, err)
	}
}

func (s *Server) updateEvent(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var in store.EventInput
	if !decode(w, r, &in) {
		return
	}
	e, err := s.Store.UpdateEvent(r.Context(), actorFrom(r), id, in)
	s.respondEvent(w, r, http.StatusOK, e, err)
}

func (s *Server) deleteEvent(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r, "id"); ok {
		s.noContent(w, s.Store.DeleteEvent(r.Context(), actorFrom(r), id))
	}
}

func (s *Server) listPlaces(w http.ResponseWriter, r *http.Request) {
	places, err := s.Store.ListPlaces(r.Context(), actorFrom(r), r.URL.Query().Get("q"), queryInt(r, "limit", 100))
	s.respond(w, http.StatusOK, places, err)
}

func (s *Server) createPlace(w http.ResponseWriter, r *http.Request) {
	var in store.PlaceInput
	if !decode(w, r, &in) {
		return
	}
	p, err := s.Store.CreatePlace(r.Context(), actorFrom(r), in)
	s.respond(w, http.StatusCreated, p, err)
}

func (s *Server) getPlace(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r, "id"); ok {
		p, err := s.Store.GetPlace(r.Context(), actorFrom(r), id)
		s.respond(w, http.StatusOK, p, err)
	}
}

func (s *Server) updatePlace(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var in store.PlaceInput
	if !decode(w, r, &in) {
		return
	}
	p, err := s.Store.UpdatePlace(r.Context(), actorFrom(r), id, in)
	s.respond(w, http.StatusOK, p, err)
}

func (s *Server) deletePlace(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r, "id"); ok {
		s.noContent(w, s.Store.DeletePlace(r.Context(), actorFrom(r), id))
	}
}

func (s *Server) addRelative(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var in store.RelativeInput
	if !decode(w, r, &in) {
		return
	}
	res, err := s.Store.AddRelative(r.Context(), actorFrom(r), id, in)
	if f, ok := s.livingFilter(w, r, err); ok {
		res.Person, res.Family = f.PersonRecord(res.Person), f.Family(res.Family)
		writeJSON(w, http.StatusCreated, res)
	}
}

type parsedDate struct {
	Valid      bool   `json:"valid"`
	Empty      bool   `json:"empty"`
	Normalized string `json:"normalized"`
	Qualifier  string `json:"qualifier"`
	Error      string `json:"error,omitempty"`
}

// parseDate lets the UI preview how a date will be stored, using the same
// parser as the server instead of a second implementation in JavaScript.
func parseDate(w http.ResponseWriter, r *http.Request) {
	d, err := gendate.Parse(r.URL.Query().Get("q"))
	switch {
	case errors.Is(err, gendate.ErrEmpty):
		writeJSON(w, http.StatusOK, parsedDate{Empty: true})
	case err != nil:
		writeJSON(w, http.StatusOK, parsedDate{Error: err.Error()})
	default:
		writeJSON(w, http.StatusOK, parsedDate{Valid: true, Normalized: d.String(), Qualifier: string(d.Qualifier)})
	}
}

func (s *Server) tree(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	g, err := s.Store.Tree(r.Context(), actorFrom(r), id, treeOptions(r))
	if f, ok := s.livingFilter(w, r, err); ok {
		writeJSON(w, http.StatusOK, f.Tree(g))
	}
}

func treeOptions(r *http.Request) store.TreeOptions {
	siblings := r.URL.Query().Get("siblings")
	return store.TreeOptions{
		Up:       queryInt(r, "up", 0),
		Down:     queryInt(r, "down", 0),
		Siblings: siblings == "1" || siblings == "true",
	}
}
