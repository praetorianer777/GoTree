package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
)

// Scope is a permission of an API token: an area and "read" or "write",
// such as "stories:write". Write implies read of the same area.
type Scope string

// API token scopes.
const (
	ScopePersonsRead    Scope = "persons:read"
	ScopePersonsWrite   Scope = "persons:write"
	ScopeFamiliesRead   Scope = "families:read"
	ScopeFamiliesWrite  Scope = "families:write"
	ScopeEventsRead     Scope = "events:read"
	ScopeEventsWrite    Scope = "events:write"
	ScopePlacesRead     Scope = "places:read"
	ScopePlacesWrite    Scope = "places:write"
	ScopeSourcesRead    Scope = "sources:read"
	ScopeSourcesWrite   Scope = "sources:write"
	ScopeStoriesRead    Scope = "stories:read"
	ScopeStoriesWrite   Scope = "stories:write"
	ScopeMediaRead      Scope = "media:read"
	ScopeMediaWrite     Scope = "media:write"
	ScopeHeirloomsRead  Scope = "heirlooms:read"
	ScopeHeirloomsWrite Scope = "heirlooms:write"
	ScopeResearchRead   Scope = "research:read"
	ScopeResearchWrite  Scope = "research:write"
	ScopeTreeRead       Scope = "tree:read"
	ScopeTreeWrite      Scope = "tree:write"
	ScopeExportRead     Scope = "export:read"
	ScopeImportWrite    Scope = "import:write"
)

// AllScopes lists every scope a token can have, in the order the app
// shows them. Tokens made before v0.6.0 may still hold "changes:read",
// which no endpoint ever checked; ParseScopes drops it.
var AllScopes = []Scope{
	ScopePersonsRead, ScopePersonsWrite, ScopeFamiliesRead, ScopeFamiliesWrite,
	ScopeEventsRead, ScopeEventsWrite, ScopePlacesRead, ScopePlacesWrite,
	ScopeSourcesRead, ScopeSourcesWrite, ScopeStoriesRead, ScopeStoriesWrite,
	ScopeMediaRead, ScopeMediaWrite, ScopeHeirloomsRead, ScopeHeirloomsWrite,
	ScopeResearchRead, ScopeResearchWrite, ScopeTreeRead, ScopeTreeWrite,
	ScopeExportRead, ScopeImportWrite,
}

// Area is the part before the colon.
func (sc Scope) Area() string {
	area, _, _ := strings.Cut(string(sc), ":")
	return area
}

// Write reports whether the scope changes data.
func (sc Scope) Write() bool { return strings.HasSuffix(string(sc), ":write") }

// Valid reports whether the scope exists.
func (sc Scope) Valid() bool { return slices.Contains(AllScopes, sc) }

// Scopes is a set of scopes in canonical form: valid, sorted, and without a
// read scope whose write scope is also there.
type Scopes []Scope

// NewScopes brings a list into canonical form, dropping unknown scopes.
func NewScopes(list []Scope) Scopes {
	out := Scopes{}
	for _, sc := range AllScopes {
		if !slices.Contains(list, sc) {
			continue
		}
		if !sc.Write() && slices.Contains(list, Scope(sc.Area()+":write")) {
			continue
		}
		out = append(out, sc)
	}
	slices.Sort(out)
	return out
}

// ParseScopes reads the space-separated form kept in the database.
func ParseScopes(s string) Scopes {
	var list []Scope
	for _, f := range strings.Fields(s) {
		list = append(list, Scope(f))
	}
	return NewScopes(list)
}

func (ss Scopes) String() string {
	parts := make([]string, len(ss))
	for i, sc := range ss {
		parts[i] = string(sc)
	}
	return strings.Join(parts, " ")
}

// Has reports whether the set grants sc; a write scope grants the read
// scope of its area.
func (ss Scopes) Has(sc Scope) bool {
	if slices.Contains(ss, sc) {
		return true
	}
	return !sc.Write() && slices.Contains(ss, Scope(sc.Area()+":write"))
}

// Writes reports whether any scope of the set changes data.
func (ss Scopes) Writes() bool {
	return slices.ContainsFunc(ss, Scope.Write)
}

// ReadOnly is the set with every write scope turned into the read scope of
// its area, where the area can be read. A token whose user may only view
// the tree acts with it.
func (ss Scopes) ReadOnly() Scopes {
	var list []Scope
	for _, sc := range ss {
		if sc.Write() {
			sc = Scope(sc.Area() + ":read")
		}
		list = append(list, sc)
	}
	return NewScopes(list)
}

// ErrNotOwnContent is returned when a token limited to its own content
// would change or delete something it did not create.
var ErrNotOwnContent = errors.New("this API token may only change what it created itself")

// CheckOwnContent fails with ErrNotOwnContent unless the actor may change
// the story or medium (kind "story" or "media"): always for a browser
// session or a token without the limit. A record that does not exist, or
// that the actor cannot see, gives ErrNotFound.
func (s *Store) CheckOwnContent(ctx context.Context, a Actor, kind string, id int64) error {
	if a.Token == nil || !a.Token.OwnContentOnly {
		return nil
	}
	var query string
	switch kind {
	case "story":
		query = `SELECT ` + a.ownedBy("st.created_by_token") + ` FROM stories st WHERE st.id = ? AND st.tree_id = ?` + storyVisible(a)
	case "media":
		query = `SELECT ` + a.ownedBy("m.created_by_token") + ` FROM media m WHERE m.id = ? AND m.tree_id = ?` + hiddenMedia(a)
	default:
		return ErrNotOwnContent
	}
	var own bool
	err := s.DB.QueryRowContext(ctx, query, id, a.TreeID).Scan(&own)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if !own {
		return ErrNotOwnContent
	}
	return nil
}

// CheckOwnStoryByExternalID is CheckOwnContent for the story with the
// external id; a story that does not exist yet passes, as sending it
// creates it.
func (s *Store) CheckOwnStoryByExternalID(ctx context.Context, a Actor, externalID string) error {
	if a.Token == nil || !a.Token.OwnContentOnly {
		return nil
	}
	id, err := storyIDByExternalID(ctx, s.DB, a, externalID)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.CheckOwnContent(ctx, a, "story", id)
}

// MediaOfRegion returns the medium a face tag belongs to.
func (s *Store) MediaOfRegion(ctx context.Context, a Actor, regionID int64) (int64, error) {
	var id int64
	err := s.DB.QueryRowContext(ctx, `
		SELECT m.id FROM media_regions r JOIN media m ON m.id = r.media_id WHERE r.id = ? AND m.tree_id = ?`,
		regionID, a.TreeID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return id, err
}
