package api

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/praetorianer777/gotree/internal/immich"
	"github.com/praetorianer777/gotree/internal/match"
	"github.com/praetorianer777/gotree/internal/media"
	"github.com/praetorianer777/gotree/internal/store"
)

// ImmichFactory makes a client for an Immich server; tests swap it.
type ImmichFactory func(baseURL, apiKey string) (immich.Client, error)

func defaultImmich(baseURL, apiKey string) (immich.Client, error) {
	return immich.New(baseURL, apiKey)
}

// immichState caches what the person page asks for again and again: the
// people list for the picker, and which assets a tree may see through the
// proxy.
type immichState struct {
	mu     sync.Mutex
	people map[int64]peopleEntry
	seen   map[seenKey]time.Time
	// clients are kept per tree so the thumbnails of a page of linked
	// photos share connections to Immich.
	clients map[int64]clientEntry
}

type clientEntry struct {
	key    string
	client immich.Client
}

type peopleEntry struct {
	key    string
	people []immich.Person
	at     time.Time
}

type seenKey struct {
	tree  int64
	asset string
}

const (
	peopleTTL     = time.Minute
	seenTTL       = 6 * time.Hour
	maxSeen       = 20000
	maxPickPeople = 20000
	maxImport     = 50
)

func (s *Server) immichRoutes(r chi.Router) {
	r.Route("/immich", func(r chi.Router) {
		r.With(s.need(store.ScopeMediaRead)).Get("/settings", s.getImmichSettings)
		r.With(requireBrowserSession).Put("/settings", s.putImmichSettings)
		r.With(requireBrowserSession).Delete("/settings", s.deleteImmichSettings)
		r.With(requireBrowserSession).Post("/test", s.testImmich)
		r.With(s.mediaWrite(ownMedia)).Post("/media/{id}/copy", s.copyLinkedMedia)
		r.With(s.need(store.ScopeMediaRead)).Get("/people/{immichID}/thumbnail", s.immichPersonThumbnail)
		r.With(s.need(store.ScopeMediaRead)).Get("/assets/{assetID}/preview", s.immichAssetPreview)
	})
	// Immich finds a person's photos by face, so these show photos of
	// living people that GoTree does not hold.
	r.Route("/persons/{id}/immich", func(r chi.Router) {
		read := s.allow(need(store.ScopePersonsRead, store.ScopeMediaRead).withPrivate())
		write := s.allow(need(store.ScopePersonsWrite, store.ScopeMediaRead).withPrivate())
		r.With(read).Get("/", s.getPersonImmich)
		r.With(write).Put("/", s.linkPersonImmich)
		r.With(write).Delete("/", s.unlinkPersonImmich)
		r.With(read).Get("/candidates", s.immichCandidates)
		r.With(read).Get("/assets", s.personImmichAssets)
		r.With(s.allow(need(store.ScopeMediaWrite, store.ScopePersonsRead).withPrivate().creates())).Post("/add", s.addImmich)
		r.With(s.allow(need(store.ScopePersonsWrite, store.ScopeMediaWrite).withPrivate())).Post("/portrait", s.immichPortrait)
	})
}

// immichErrorBody adds a code the browser translates; Permission names
// the missing Immich key permission.
type immichErrorBody struct {
	Error      string `json:"error"`
	Code       string `json:"code"`
	Permission string `json:"permission,omitempty"`
}

var (
	errImmichNotConfigured = errors.New("Immich is not set up for this tree")
	errNotAPhoto           = errors.New("only photos can be added from Immich")
)

func immichErrorInfo(err error) (status int, body immichErrorBody) {
	var pe *immich.PermissionError
	var se *immich.StatusError
	switch {
	case errors.Is(err, errImmichNotConfigured):
		return http.StatusConflict, immichErrorBody{Error: err.Error(), Code: "immich_not_configured"}
	case errors.As(err, &pe):
		return http.StatusBadGateway, immichErrorBody{Error: "the Immich API key lacks a permission", Code: "immich_permission", Permission: pe.Permission}
	case errors.Is(err, immich.ErrUnauthorized):
		return http.StatusBadGateway, immichErrorBody{Error: "Immich rejected the API key", Code: "immich_unauthorized"}
	case errors.Is(err, immich.ErrUnreachable):
		return http.StatusBadGateway, immichErrorBody{Error: "the Immich server cannot be reached", Code: "immich_unreachable"}
	case errors.Is(err, immich.ErrNotFound):
		return http.StatusNotFound, immichErrorBody{Error: "not found in Immich", Code: "immich_not_found"}
	case errors.Is(err, immich.ErrTooLarge):
		return http.StatusBadGateway, immichErrorBody{Error: "the Immich response is too large", Code: "immich_too_large"}
	case errors.Is(err, immich.ErrRedirect):
		return http.StatusBadGateway, immichErrorBody{Error: "Immich redirected to another host", Code: "immich_redirect"}
	case errors.Is(err, errNotAPhoto):
		return http.StatusUnprocessableEntity, immichErrorBody{Error: err.Error(), Code: "immich_not_a_photo"}
	case errors.Is(err, media.ErrTooManyPixels):
		return http.StatusUnprocessableEntity, immichErrorBody{Error: err.Error(), Code: "image_too_many_pixels"}
	case errors.Is(err, immich.ErrNotImmich):
		return http.StatusBadGateway, immichErrorBody{Error: "the server does not answer like Immich", Code: "immich_not_immich"}
	case errors.As(err, &se):
		return http.StatusBadGateway, immichErrorBody{Error: "Immich reported an error", Code: "immich_error"}
	}
	return 0, immichErrorBody{}
}

func (s *Server) writeImmichError(w http.ResponseWriter, err error) {
	status, body := immichErrorInfo(err)
	if status == 0 {
		writeStoreError(w, s.Log, err)
		return
	}
	if status == http.StatusBadGateway {
		s.Log.Warn("immich", "err", err)
	}
	writeJSON(w, status, body)
}

// canManageImmich: the tree's owner or an instance admin.
func canManageImmich(r *http.Request) bool {
	sess := sessionFrom(r.Context())
	return sess.TreeRole == store.RoleOwner || (sess.TokenID == 0 && sess.User.Role == store.UserRoleAdmin)
}

// canChangeImmichURL: instance admins only. The server sends requests to
// whatever address is set and reports how they went, which would let an
// owner map hosts and ports on the server's network.
func canChangeImmichURL(r *http.Request) bool {
	sess := sessionFrom(r.Context())
	return sess.TokenID == 0 && sess.User.Role == store.UserRoleAdmin
}

func (s *Server) immichClient(ctx context.Context, a store.Actor) (immich.Client, error) {
	cfg, err := s.Store.ImmichConfig(ctx, a)
	if errors.Is(err, store.ErrNotFound) {
		return nil, errImmichNotConfigured
	}
	if err != nil {
		return nil, err
	}
	key := cfg.URL + "\x00" + cfg.APIKey
	st := s.state()
	st.mu.Lock()
	e, ok := st.clients[a.TreeID]
	st.mu.Unlock()
	if ok && e.key == key {
		return e.client, nil
	}
	factory := s.Immich
	if factory == nil {
		factory = defaultImmich
	}
	c, err := factory(cfg.URL, cfg.APIKey)
	if err != nil {
		return nil, err
	}
	st.mu.Lock()
	st.clients[a.TreeID] = clientEntry{key: key, client: c}
	st.mu.Unlock()
	return c, nil
}

func (s *Server) state() *immichState {
	s.immichOnce.Do(func() {
		s.immichCache = &immichState{people: map[int64]peopleEntry{}, seen: map[seenKey]time.Time{}, clients: map[int64]clientEntry{}}
	})
	return s.immichCache
}

func (st *immichState) markSeen(tree int64, ids ...string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if len(st.seen)+len(ids) > maxSeen {
		clear(st.seen)
	}
	now := time.Now()
	for _, id := range ids {
		st.seen[seenKey{tree, id}] = now
	}
}

func (st *immichState) wasSeen(tree int64, id string) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	at, ok := st.seen[seenKey{tree, id}]
	return ok && time.Since(at) < seenTTL
}

func (st *immichState) forget(tree int64) {
	st.mu.Lock()
	delete(st.people, tree)
	delete(st.clients, tree)
	st.mu.Unlock()
	st.forgetSeen(tree)
}

// forgetSeen drops what the tree was allowed to see. Call it whenever a
// link to an Immich person goes away, or the photos listed for that person
// would stay viewable for up to seenTTL.
func (st *immichState) forgetSeen(tree int64) {
	st.mu.Lock()
	defer st.mu.Unlock()
	for k := range st.seen {
		if k.tree == tree {
			delete(st.seen, k)
		}
	}
}

type immichSettingsView struct {
	Configured bool `json:"configured"`
	CanManage  bool `json:"canManage"`
	// CanChangeURL is false for owners who are not administrators: they
	// may replace the key or remove the settings, but not the address.
	CanChangeURL bool   `json:"canChangeUrl"`
	URL          string `json:"url,omitempty"`
	KeyHint      string `json:"keyHint,omitempty"`
	UpdatedAt    string `json:"updatedAt,omitempty"`
	// Permissions the key needs, and the one that only adds the version.
	Permissions        []string `json:"permissions"`
	OptionalPermission string   `json:"optionalPermission"`
}

func (s *Server) immichSettingsView(r *http.Request) (immichSettingsView, error) {
	v := immichSettingsView{CanManage: canManageImmich(r), CanChangeURL: canChangeImmichURL(r), Permissions: immich.Permissions, OptionalPermission: immich.OptionalPermission}
	cfg, err := s.Store.ImmichConfig(r.Context(), actorFrom(r))
	if errors.Is(err, store.ErrNotFound) {
		return v, nil
	}
	if err != nil {
		return v, err
	}
	v.Configured = true
	if v.CanManage {
		v.URL, v.KeyHint, v.UpdatedAt = cfg.URL, cfg.KeyHint(), cfg.UpdatedAt
	}
	return v, nil
}

func (s *Server) getImmichSettings(w http.ResponseWriter, r *http.Request) {
	v, err := s.immichSettingsView(r)
	s.respond(w, http.StatusOK, v, err)
}

// immichSettingsInput sets the address and the key; an empty key keeps
// the stored one for the same address.
type immichSettingsInput struct {
	URL    string `json:"url"`
	APIKey string `json:"apiKey"`
}

func (s *Server) putImmichSettings(w http.ResponseWriter, r *http.Request) {
	if !canManageImmich(r) {
		writeError(w, http.StatusForbidden, "only the owner of the tree or an admin can set up Immich")
		return
	}
	var in immichSettingsInput
	if !decode(w, r, &in) {
		return
	}
	url, err := immich.NormalizeURL(in.URL)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, errorBody{Error: "invalid input", Fields: map[string]string{"url": "enter an http:// or https:// address"}})
		return
	}
	a := actorFrom(r)
	if !canChangeImmichURL(r) {
		cfg, err := s.Store.ImmichConfig(r.Context(), a)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			writeStoreError(w, s.Log, err)
			return
		}
		if err != nil || cfg.URL != url {
			writeJSON(w, http.StatusForbidden, errorBody{Error: "only an administrator can change the Immich address", Fields: map[string]string{"url": "only an administrator can change the address"}})
			return
		}
	}
	if _, err := s.Store.SetImmichConfig(r.Context(), a, url, in.APIKey); err != nil {
		writeStoreError(w, s.Log, err)
		return
	}
	s.state().forget(a.TreeID)
	v, err := s.immichSettingsView(r)
	s.respond(w, http.StatusOK, v, err)
}

func (s *Server) deleteImmichSettings(w http.ResponseWriter, r *http.Request) {
	if !canManageImmich(r) {
		writeError(w, http.StatusForbidden, "only the owner of the tree or an admin can set up Immich")
		return
	}
	a := actorFrom(r)
	s.state().forget(a.TreeID)
	s.noContent(w, s.Store.DeleteImmichConfig(r.Context(), a))
}

type immichTestResult struct {
	OK      bool     `json:"ok"`
	Version string   `json:"version"`
	Missing []string `json:"missing"`
}

// testImmich checks the stored settings: the address answers like Immich,
// the key is accepted, and which needed permissions it lacks.
func (s *Server) testImmich(w http.ResponseWriter, r *http.Request) {
	if !canManageImmich(r) {
		writeError(w, http.StatusForbidden, "only the owner of the tree or an admin can set up Immich")
		return
	}
	c, err := s.immichClient(r.Context(), actorFrom(r))
	if err != nil {
		s.writeImmichError(w, err)
		return
	}
	if err := c.Ping(r.Context()); err != nil {
		s.writeImmichError(w, err)
		return
	}
	missing, err := c.CheckPermissions(r.Context())
	if err != nil {
		s.writeImmichError(w, err)
		return
	}
	version, _ := c.Version(r.Context())
	writeJSON(w, http.StatusOK, immichTestResult{OK: len(missing) == 0, Version: version, Missing: missing})
}

type personImmichView struct {
	Configured bool              `json:"configured"`
	Link       *store.ImmichLink `json:"link"`
}

func (s *Server) getPersonImmich(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	a := actorFrom(r)
	if _, err := s.Store.GetPerson(r.Context(), a, id); err != nil {
		writeStoreError(w, s.Log, err)
		return
	}
	var v personImmichView
	_, err := s.Store.ImmichConfig(r.Context(), a)
	switch {
	case err == nil:
		v.Configured = true
	case !errors.Is(err, store.ErrNotFound):
		writeStoreError(w, s.Log, err)
		return
	}
	l, err := s.Store.ImmichLink(r.Context(), a, id)
	switch {
	case err == nil:
		v.Link = &l
	case !errors.Is(err, store.ErrNotFound):
		writeStoreError(w, s.Log, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) immichPeople(ctx context.Context, a store.Actor, c immich.Client) ([]immich.Person, error) {
	cfg, err := s.Store.ImmichConfig(ctx, a)
	if err != nil {
		return nil, err
	}
	st := s.state()
	cacheKey := cfg.URL + "\x00" + cfg.UpdatedAt
	st.mu.Lock()
	e, ok := st.people[a.TreeID]
	st.mu.Unlock()
	if ok && e.key == cacheKey && time.Since(e.at) < peopleTTL {
		return e.people, nil
	}
	people, err := c.People(ctx, maxPickPeople)
	if err != nil {
		return nil, err
	}
	st.mu.Lock()
	st.people[a.TreeID] = peopleEntry{key: cacheKey, people: people, at: time.Now()}
	st.mu.Unlock()
	return people, nil
}

type immichCandidates struct {
	Candidates []store.ImmichCandidate `json:"candidates"`
	Total      int                     `json:"total"`
}

// immichCandidates lists Immich people for the link picker, likely
// matches first. ?q= filters by name.
func (s *Server) immichCandidates(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	a := actorFrom(r)
	if !a.CanEdit() {
		writeError(w, http.StatusForbidden, "you can only view this tree")
		return
	}
	c, err := s.immichClient(r.Context(), a)
	if err != nil {
		s.writeImmichError(w, err)
		return
	}
	people, err := s.immichPeople(r.Context(), a, c)
	if err != nil {
		s.writeImmichError(w, err)
		return
	}
	in := make([]store.ImmichPerson, 0, len(people))
	for _, p := range people {
		in = append(in, store.ImmichPerson{ID: p.ID, Name: p.Name, BirthDate: p.BirthDate})
	}
	ranked, err := s.Store.RankImmichPeople(r.Context(), a, id, in)
	if err != nil {
		writeStoreError(w, s.Log, err)
		return
	}
	if q := r.URL.Query().Get("q"); q != "" {
		filtered := ranked[:0:0]
		for _, c := range ranked {
			if containsFold(c.Name, q) {
				filtered = append(filtered, c)
			}
		}
		ranked = filtered
	}
	limit := min(max(queryInt(r, "limit", 48), 1), 200)
	offset := min(max(queryInt(r, "offset", 0), 0), len(ranked))
	out := immichCandidates{Total: len(ranked), Candidates: ranked[offset:min(offset+limit, len(ranked))]}
	writeJSON(w, http.StatusOK, out)
}

type linkImmichInput struct {
	ImmichPersonID string `json:"immichPersonId"`
}

func (s *Server) linkPersonImmich(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	var in linkImmichInput
	if !ok || !decode(w, r, &in) {
		return
	}
	if !immich.ValidID(in.ImmichPersonID) {
		writeJSON(w, http.StatusUnprocessableEntity, errorBody{Error: "invalid input", Fields: map[string]string{"immichPersonId": "is not an Immich id"}})
		return
	}
	a := actorFrom(r)
	if _, err := s.Store.GetPerson(r.Context(), a, id); err != nil {
		writeStoreError(w, s.Log, err)
		return
	}
	c, err := s.immichClient(r.Context(), a)
	if err != nil {
		s.writeImmichError(w, err)
		return
	}
	p, err := c.Person(r.Context(), in.ImmichPersonID)
	if err != nil {
		s.writeImmichError(w, err)
		return
	}
	l, err := s.Store.LinkImmich(r.Context(), a, id, p.ID, p.Name)
	if errors.Is(err, store.ErrImmichTaken) {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	// Linking replaces an earlier link of the person.
	s.state().forgetSeen(a.TreeID)
	s.respond(w, http.StatusOK, l, err)
}

func (s *Server) unlinkPersonImmich(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r, "id"); ok {
		a := actorFrom(r)
		err := s.Store.UnlinkImmich(r.Context(), a, id)
		s.state().forgetSeen(a.TreeID)
		s.noContent(w, err)
	}
}

// immichPhoto is an Immich photo of a person as the grid shows it.
type immichPhoto struct {
	ID       string `json:"id"`
	FileName string `json:"fileName"`
	TakenAt  string `json:"takenAt"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	// MediaID is set once the photo is in the tree; Linked tells whether
	// it is only linked or kept as a copy.
	MediaID *int64 `json:"mediaId"`
	Linked  bool   `json:"linked"`
}

type immichPhotoPage struct {
	Photos  []immichPhoto `json:"photos"`
	Page    int           `json:"page"`
	HasNext bool          `json:"hasNext"`
	// Total counts the photos up to the end of this page, as Immich does
	// not tell the total; it is the total once HasNext is false.
	Total int `json:"total"`
}

// maxPhotoPage keeps (page-1)*size from overflowing.
const maxPhotoPage = 1 << 20

func (s *Server) personLinkAndClient(w http.ResponseWriter, r *http.Request) (int64, store.ImmichLink, immich.Client, bool) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return 0, store.ImmichLink{}, nil, false
	}
	a := actorFrom(r)
	l, err := s.Store.ImmichLink(r.Context(), a, id)
	if err != nil {
		writeStoreError(w, s.Log, err)
		return 0, store.ImmichLink{}, nil, false
	}
	c, err := s.immichClient(r.Context(), a)
	if err != nil {
		s.writeImmichError(w, err)
		return 0, store.ImmichLink{}, nil, false
	}
	return id, l, c, true
}

func (s *Server) personImmichAssets(w http.ResponseWriter, r *http.Request) {
	_, l, c, ok := s.personLinkAndClient(w, r)
	if !ok {
		return
	}
	a := actorFrom(r)
	page := min(max(queryInt(r, "page", 1), 1), maxPhotoPage)
	size := min(max(queryInt(r, "size", 24), 1), 100)
	res, err := c.PersonAssets(r.Context(), l.ImmichPersonID, page, size)
	if err != nil {
		s.writeImmichError(w, err)
		return
	}
	ids := make([]string, 0, len(res.Assets))
	for _, as := range res.Assets {
		ids = append(ids, as.ID)
	}
	s.state().markSeen(a.TreeID, ids...)
	inTree, err := s.Store.ImmichAssetsInTree(r.Context(), a, ids)
	if err != nil {
		writeStoreError(w, s.Log, err)
		return
	}
	out := immichPhotoPage{Photos: []immichPhoto{}, Page: page, HasNext: res.HasNext, Total: (page-1)*size + len(res.Assets)}
	for _, as := range res.Assets {
		p := immichPhoto{ID: as.ID, FileName: as.OriginalFileName, TakenAt: as.TakenAt, Width: as.Width, Height: as.Height}
		if in, ok := inTree[as.ID]; ok {
			p.MediaID, p.Linked = &in.MediaID, in.Linked
		}
		out.Photos = append(out.Photos, p)
	}
	writeJSON(w, http.StatusOK, out)
}

// assetAllowed tells whether the tree may see an asset: it was listed for
// a linked person, or one of the tree's linked people is in it.
func (s *Server) assetAllowed(ctx context.Context, a store.Actor, c immich.Client, id string) (immich.Asset, bool, error) {
	if s.state().wasSeen(a.TreeID, id) {
		return immich.Asset{ID: id}, true, nil
	}
	as, err := c.Asset(ctx, id)
	if err != nil {
		return immich.Asset{}, false, err
	}
	links, err := s.Store.ImmichLinks(ctx, a)
	if err != nil {
		return immich.Asset{}, false, err
	}
	for _, f := range as.Faces {
		if _, ok := links[f.PersonID]; ok {
			s.state().markSeen(a.TreeID, id)
			return as, true, nil
		}
	}
	return as, false, nil
}

func writeImage(w http.ResponseWriter, img immich.Image) {
	h := w.Header()
	h.Set("Content-Type", img.ContentType)
	h.Set("Cache-Control", "private, max-age=3600")
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	_, _ = w.Write(img.Data)
}

func (s *Server) immichAssetPreview(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "assetID")
	if !immich.ValidID(id) {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	a := actorFrom(r)
	c, err := s.immichClient(r.Context(), a)
	if err != nil {
		s.writeImmichError(w, err)
		return
	}
	if _, ok, err := s.assetAllowed(r.Context(), a, c, id); err != nil || !ok {
		if err == nil {
			err = store.ErrNotFound
		}
		s.writeImmichError(w, err)
		return
	}
	img, err := c.AssetPreview(r.Context(), id)
	if err != nil {
		s.writeImmichError(w, err)
		return
	}
	writeImage(w, img)
}

// immichPersonThumbnail shows Immich's face crop of a person: of anyone to
// editors choosing whom to link, of linked people only to viewers.
func (s *Server) immichPersonThumbnail(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "immichID")
	if !immich.ValidID(id) {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	a := actorFrom(r)
	if !a.CanEdit() {
		links, err := s.Store.ImmichLinks(r.Context(), a)
		if err != nil {
			writeStoreError(w, s.Log, err)
			return
		}
		if _, ok := links[id]; !ok {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
	}
	c, err := s.immichClient(r.Context(), a)
	if err != nil {
		s.writeImmichError(w, err)
		return
	}
	img, err := c.PersonThumbnail(r.Context(), id)
	if err != nil {
		s.writeImmichError(w, err)
		return
	}
	writeImage(w, img)
}

// addImmichInput adds photos to a person: linked by default, kept as a
// copy in GoTree with Copy.
type addImmichInput struct {
	AssetIDs []string `json:"assetIds"`
	Copy     bool     `json:"copy"`
}

// immichAddResult is the outcome for one asset; Code is an
// immichErrorBody code when it failed.
type immichAddResult struct {
	AssetID    string `json:"assetId"`
	MediaID    int64  `json:"mediaId,omitempty"`
	Created    bool   `json:"created"`
	Linked     bool   `json:"linked"`
	Code       string `json:"code,omitempty"`
	Permission string `json:"permission,omitempty"`
	// Preview is true when a copy could not keep the original (a HEIC or
	// RAW file, say) and Immich's JPEG preview was stored instead.
	Preview bool `json:"preview,omitempty"`
}

func (s *Server) addImmich(w http.ResponseWriter, r *http.Request) {
	personID, l, c, ok := s.personLinkAndClient(w, r)
	if !ok {
		return
	}
	var in addImmichInput
	if !decode(w, r, &in) {
		return
	}
	if len(in.AssetIDs) == 0 || len(in.AssetIDs) > maxImport {
		writeJSON(w, http.StatusUnprocessableEntity, errorBody{Error: "invalid input", Fields: map[string]string{"assetIds": fmt.Sprintf("choose between 1 and %d photos", maxImport)}})
		return
	}
	results := make([]immichAddResult, 0, len(in.AssetIDs))
	for _, id := range in.AssetIDs {
		res, err := s.addImmichAsset(r.Context(), actorFrom(r), c, l, personID, id, in.Copy)
		if err != nil {
			status, body := immichErrorInfo(err)
			if status == 0 {
				var ve *store.ValidationError
				if !errors.As(err, &ve) && !errors.Is(err, store.ErrNotFound) && !errors.Is(err, store.ErrSameFileInTree) {
					s.Log.Error("immich add", "asset", id, "err", err)
				}
				body.Code = "import_failed"
			}
			res = immichAddResult{AssetID: id, Code: body.Code, Permission: body.Permission}
		}
		results = append(results, res)
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

// immichAssetFaces fetches an asset the person l is in, with the faces of
// everyone linked in the tree.
func (s *Server) immichAssetFaces(ctx context.Context, a store.Actor, c immich.Client, l store.ImmichLink, id string) (immich.Asset, []store.ImmichFace, error) {
	if !immich.ValidID(id) {
		return immich.Asset{}, nil, immich.ErrNotFound
	}
	as, err := c.Asset(ctx, id)
	if err != nil {
		return immich.Asset{}, nil, err
	}
	links, err := s.Store.ImmichLinks(ctx, a)
	if err != nil {
		return immich.Asset{}, nil, err
	}
	inPhoto := false
	var faces []store.ImmichFace
	for _, f := range as.Faces {
		pid, linked := links[f.PersonID]
		if !linked {
			continue
		}
		inPhoto = inPhoto || f.PersonID == l.ImmichPersonID
		if x, y, w, h, ok := f.Relative(); ok {
			faces = append(faces, store.ImmichFace{PersonID: pid, X: x, Y: y, W: w, H: h})
		}
	}
	if !inPhoto {
		return immich.Asset{}, nil, immich.ErrNotFound
	}
	if as.Type != "" && as.Type != "IMAGE" {
		return immich.Asset{}, nil, errNotAPhoto
	}
	return as, faces, nil
}

func (s *Server) addImmichAsset(ctx context.Context, a store.Actor, c immich.Client, l store.ImmichLink, personID int64, id string, keepCopy bool) (immichAddResult, error) {
	as, faces, err := s.immichAssetFaces(ctx, a, c, l, id)
	if err != nil {
		return immichAddResult{}, err
	}
	nm, preview := linkedMedia(as), false
	if keepCopy {
		var release func()
		if nm, release, preview, err = s.fetchImmichFile(ctx, c, as); err != nil {
			return immichAddResult{}, err
		}
		defer s.releaseFile(nm.SHA256, release)
		in, err := s.Store.ImmichAssetsInTree(ctx, a, []string{id})
		if err != nil {
			return immichAddResult{}, err
		}
		if e, ok := in[id]; ok && e.Linked {
			_, unused, err := s.Store.CopyLinkedMedia(ctx, a, e.MediaID, nm)
			s.removeFiles(unused...)
			if err != nil {
				return immichAddResult{}, err
			}
		}
	}
	m, created, err := s.Store.AddImmichMedia(ctx, a, nm, id, personID, faces)
	if err != nil {
		return immichAddResult{}, err
	}
	return immichAddResult{AssetID: id, MediaID: m.ID, Created: created, Linked: m.Linked(), Preview: preview}, nil
}

// webImages are the photo types browsers show; a linked photo of another
// type is shown as Immich's JPEG preview.
var webImages = map[string]bool{"image/jpeg": true, "image/png": true, "image/gif": true, "image/webp": true}

// linkedMedia describes an asset to be linked without a file: an empty
// SHA256 asks the store for a link.
func linkedMedia(as immich.Asset) store.NewMedia {
	nm := store.NewMedia{Mime: "image/jpeg", Kind: "image", Size: as.FileSize, OriginalName: immichFileName(as), Orientation: 1}
	if webImages[as.OriginalMimeType] {
		nm.Mime = as.OriginalMimeType
	}
	w, h := as.Width, as.Height
	// Immich measures faces on the upright preview, while the size of an
	// asset may be the sensor's; a face tells which way up the photo is.
	if len(as.Faces) > 0 {
		f := as.Faces[0]
		if f.ImageWidth > 0 && f.ImageHeight > 0 && w != h && (f.ImageWidth > f.ImageHeight) != (w > h) {
			w, h = h, w
		}
	}
	if w > 0 && h > 0 {
		nm.Width, nm.Height = &w, &h
	}
	nm.TakenAt = immichTakenAt(as.TakenAt)
	return nm
}

func immichTakenAt(v string) string {
	if t, err := time.Parse(time.RFC3339Nano, v); err == nil {
		return t.Format("2006-01-02 15:04:05")
	}
	return ""
}

func immichFileName(as immich.Asset) string {
	name := filepath.Base(as.OriginalFileName)
	if name == "." || name == "/" || name == "" {
		name = as.ID + ".jpg"
	}
	return name
}

// fetchImmichFile stores the original of an asset, or Immich's preview
// when the original is not a photo GoTree can show or is too large to keep
// (in bytes or in pixels). The stored file is held until the caller has
// recorded it; it must pass release to releaseFile once it has, or has
// given up.
func (s *Server) fetchImmichFile(ctx context.Context, c immich.Client, as immich.Asset) (nm store.NewMedia, release func(), preview bool, err error) {
	nm, release, preview, err = s.fetchImmichBytes(ctx, c, as)
	if err == nil && nm.TakenAt == "" {
		nm.TakenAt = immichTakenAt(as.TakenAt)
	}
	return nm, release, preview, err
}

func (s *Server) fetchImmichBytes(ctx context.Context, c immich.Client, as immich.Asset) (store.NewMedia, func(), bool, error) {
	name := immichFileName(as)
	o, err := c.Original(ctx, as.ID, s.MaxUpload)
	if err != nil && !errors.Is(err, immich.ErrTooLarge) {
		return store.NewMedia{}, nil, false, err
	}
	if err == nil {
		nm, release, err := s.storeImmichStream(o.Body, name)
		o.Body.Close()
		if err != nil && !errors.Is(err, media.ErrTooManyPixels) {
			return store.NewMedia{}, nil, false, err
		}
		if release != nil {
			return nm, release, false, nil
		}
	}
	img, err := c.AssetPreview(ctx, as.ID)
	if err != nil {
		return store.NewMedia{}, nil, false, err
	}
	nm, release, err := s.storeImmichStream(bytes.NewReader(img.Data), previewName(name))
	if err == nil && release == nil {
		err = immich.ErrNotImmich
	}
	return nm, release, true, err
}

// releaseFile gives up the hold on a stored file and deletes it if no
// medium refers to it, as when recording it failed.
func (s *Server) releaseFile(sha string, release func()) {
	release()
	s.removeFiles(sha)
}

func previewName(name string) string {
	return strings.TrimSuffix(name, filepath.Ext(name)) + ".jpg"
}

// storeImmichStream saves a photo and holds it, like media.Files.SaveHeld;
// release is nil when it is not an image of a kind GoTree keeps or larger
// than the upload limit. An image with more than media.MaxPixels is not
// kept and fails with media.ErrTooManyPixels.
func (s *Server) storeImmichStream(body io.Reader, name string) (store.NewMedia, func(), error) {
	buffered := bufio.NewReaderSize(body, 4096)
	head, _ := buffered.Peek(512)
	mimeType, kind, ok := media.Detect(head, name)
	if !ok || kind != media.KindImage {
		return store.NewMedia{}, nil, nil
	}
	stored, release, err := s.Files.SaveHeld(buffered, s.MaxUpload)
	if errors.Is(err, media.ErrTooLarge) {
		return store.NewMedia{}, nil, nil
	}
	if err != nil {
		return store.NewMedia{}, nil, err
	}
	in := store.NewMedia{SHA256: stored.SHA256, Mime: mimeType, Kind: string(kind), Size: stored.Size, OriginalName: name, Orientation: 1}
	s.readImageMeta(&in)
	if in.Width != nil && media.CheckPixels(*in.Width, *in.Height) != nil {
		s.releaseFile(stored.SHA256, release)
		return store.NewMedia{}, nil, media.ErrTooManyPixels
	}
	return in, release, nil
}

type immichPortraitInput struct {
	AssetID string `json:"assetId"`
}

// immichPortrait adds a photo to the person if needed (linked, unless the
// tree has it already) and makes their face on it the portrait. For a
// linked photo the face is also stored as a small JPEG, so the portrait
// shows while Immich is offline.
func (s *Server) immichPortrait(w http.ResponseWriter, r *http.Request) {
	personID, l, c, ok := s.personLinkAndClient(w, r)
	if !ok {
		return
	}
	var in immichPortraitInput
	if !decode(w, r, &in) {
		return
	}
	a := actorFrom(r)
	res, err := s.addImmichAsset(r.Context(), a, c, l, personID, in.AssetID, false)
	if err != nil {
		s.writeImmichError(w, err)
		return
	}
	mediaID := res.MediaID
	pin := store.PortraitInput{MediaID: &mediaID}
	if region, err := s.Store.ImmichFaceRegion(r.Context(), a, mediaID, personID); err == nil {
		pin.RegionID = &region
	} else if !errors.Is(err, store.ErrNotFound) {
		writeStoreError(w, s.Log, err)
		return
	}
	p, err := s.Store.SetPortrait(r.Context(), a, personID, pin)
	if err == nil && pin.RegionID != nil {
		s.keepFaceCrop(r.Context(), a, mediaID, *pin.RegionID)
	}
	s.respond(w, http.StatusOK, p, err)
}

type copyLinkedResult struct {
	Media   store.Media `json:"media"`
	Preview bool        `json:"preview"`
}

// copyLinkedMedia downloads a linked photo from Immich and keeps it in
// GoTree from then on, as if it had been added with "keep a copy".
func (s *Server) copyLinkedMedia(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	a := actorFrom(r)
	m, err := s.Store.GetMedia(r.Context(), a, id)
	if err != nil {
		writeStoreError(w, s.Log, err)
		return
	}
	if !m.Linked() || m.ImmichAssetID == nil {
		writeJSON(w, http.StatusUnprocessableEntity, errorBody{Error: "invalid input", Fields: map[string]string{"id": "this photo is already kept in GoTree"}})
		return
	}
	c, err := s.immichClient(r.Context(), a)
	if err != nil {
		s.writeImmichError(w, err)
		return
	}
	as, err := c.Asset(r.Context(), *m.ImmichAssetID)
	if err != nil {
		s.writeImmichError(w, err)
		return
	}
	nm, release, preview, err := s.fetchImmichFile(r.Context(), c, as)
	if err != nil {
		s.writeImmichError(w, err)
		return
	}
	defer s.releaseFile(nm.SHA256, release)
	copied, unused, err := s.Store.CopyLinkedMedia(r.Context(), a, id, nm)
	if errors.Is(err, store.ErrSameFileInTree) {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		writeStoreError(w, s.Log, err)
		return
	}
	s.removeFiles(unused...)
	writeJSON(w, http.StatusOK, copyLinkedResult{Media: copied, Preview: preview})
}

// containsFold matches names the way spelling variants are compared
// elsewhere: "Muller" finds "Müller".
func containsFold(s, sub string) bool {
	return strings.Contains(match.Normalize(s), match.Normalize(sub))
}
