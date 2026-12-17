package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/praetorianer777/gotree/internal/gendate"
)

var storyKinds = []string{"diary", "memory", "anecdote", "other"}

var storyMoods = []string{"", "positive", "negative", "informative"}

// Story privacy. Private stories are shown only to those who may edit the
// tree; family stories also to viewers and share links.
const (
	StoryPrivate = "private"
	StoryFamily  = "family"
)

var storyLinkTables = map[string]string{"person": "persons", "family": "families", "event": "events"}

// StoryLink is a person, family or event a story is about.
type StoryLink struct {
	EntityType string `json:"entityType"`
	EntityID   int64  `json:"entityId"`
	// Persons is the person, the partners of the family, or the people
	// the event belongs to.
	Persons   []PersonRef `json:"persons"`
	EventType string      `json:"eventType,omitempty"`
	EventDate string      `json:"eventDate,omitempty"`
}

// StoryLinkInput names a person, family or event.
type StoryLinkInput struct {
	EntityType string `json:"entityType"`
	EntityID   int64  `json:"entityId"`
}

// Story is a diary entry, memory or anecdote.
type Story struct {
	ID      int64      `json:"id"`
	Title   string     `json:"title"`
	Text    string     `json:"text"`
	Date    string     `json:"date"`
	Place   *PlaceRef  `json:"place"`
	Kind    string     `json:"kind"`
	Mood    string     `json:"mood"`
	Author  *PersonRef `json:"author"`
	Privacy string     `json:"privacy"`
	// ExternalID is the id a companion app gave the story; see
	// PutStoryByExternalID.
	ExternalID *string       `json:"externalId"`
	Links      []StoryLink   `json:"links"`
	Citations  []CitationRef `json:"citations"`
	CreatedAt  string        `json:"createdAt"`
	UpdatedAt  string        `json:"updatedAt"`
}

// StoryRef is a story in a list.
type StoryRef struct {
	ID         int64      `json:"id"`
	Title      string     `json:"title"`
	Date       string     `json:"date"`
	Kind       string     `json:"kind"`
	Mood       string     `json:"mood"`
	Privacy    string     `json:"privacy"`
	ExternalID *string    `json:"externalId"`
	Author     *PersonRef `json:"author"`
	// Excerpt is the start of the text.
	Excerpt      string `json:"excerpt"`
	HasRecording bool   `json:"hasRecording"`
}

// StoryInput is the editable part of a Story. Links replaces the list, in
// order.
type StoryInput struct {
	Title    string `json:"title"`
	Text     string `json:"text"`
	Date     string `json:"date"`
	PlaceID  *int64 `json:"placeId"`
	Kind     string `json:"kind"`
	Mood     string `json:"mood"`
	AuthorID *int64 `json:"authorId"`
	Privacy  string `json:"privacy"`
	// ExternalID sets the story's external id; "" removes it. Omitted (or
	// null) it keeps the one the story has, so an editor that does not know
	// the field does not wipe it.
	ExternalID      *string          `json:"externalId,omitempty"`
	Links           []StoryLinkInput `json:"links"`
	AddCitations    []NewCitation    `json:"addCitations,omitempty"`
	RemoveCitations []int64          `json:"removeCitations,omitempty"`
}

// StoryFilter narrows ListStories.
type StoryFilter struct {
	Query    string
	PersonID int64
	Kind     string
	Mood     string
	Year     int
	// ExternalID matches one external id exactly.
	ExternalID string
}

// MaxExternalIDLength is the longest external id a story may have, in
// characters.
const MaxExternalIDLength = 200

// ExternalIDTakenError is returned when a story would get an external id
// another story of the tree already has.
type ExternalIDTakenError struct {
	// StoryID is the story that has the external id.
	StoryID int64
}

func (e *ExternalIDTakenError) Error() string {
	return fmt.Sprintf("externalId is already used by story %d", e.StoryID)
}

// ValidExternalID reports whether id may be an external id: 1 to
// MaxExternalIDLength characters of valid UTF-8, without control
// characters or leading or trailing white space. It is compared exactly,
// so it is never trimmed or folded.
func ValidExternalID(id string) bool {
	if id == "" || !utf8.ValidString(id) || utf8.RuneCountInString(id) > MaxExternalIDLength || strings.TrimSpace(id) != id {
		return false
	}
	return !strings.ContainsFunc(id, unicode.IsControl)
}

func (in *StoryInput) normalize() {
	in.Title, in.Text = strings.Join(strings.Fields(in.Title), " "), strings.TrimSpace(in.Text)
	in.Date = canonicalDate(in.Date)
	if in.Kind == "" {
		in.Kind = "memory"
	}
	if in.Privacy == "" {
		in.Privacy = StoryFamily
	}
}

func (s *Store) validateStory(ctx context.Context, q queryer, a Actor, in StoryInput) error {
	var v validator
	v.check(in.Title != "" && utf8.RuneCountInString(in.Title) <= 200, "title", "give the story a title of at most 200 characters")
	v.check(utf8.RuneCountInString(in.Text) <= 200000, "text", "is too long")
	v.check(utf8.RuneCountInString(in.Date) <= 120, "date", "is too long")
	v.check(oneOf(in.Kind, storyKinds...), "kind", "unknown kind")
	v.check(oneOf(in.Mood, storyMoods...), "mood", "unknown mood")
	v.check(oneOf(in.Privacy, StoryPrivate, StoryFamily), "privacy", "unknown privacy")
	v.check(len(in.Links) <= 200, "links", "too many links")
	if in.ExternalID != nil && *in.ExternalID != "" {
		v.check(ValidExternalID(*in.ExternalID), "externalId",
			"use at most 200 characters, without control characters or leading or trailing spaces")
	}
	for _, ref := range []struct {
		id           *int64
		table, field string
	}{{in.PlaceID, "places", "placeId"}, {in.AuthorID, "persons", "authorId"}} {
		if ref.id == nil {
			continue
		}
		if err := requireInTree(ctx, q, ref.table, *ref.id, a.TreeID); errors.Is(err, ErrNotFound) {
			v.add(ref.field, "does not exist")
		} else if err != nil {
			return err
		}
	}
	seen := map[StoryLinkInput]bool{}
	for _, l := range in.Links {
		table, ok := storyLinkTables[l.EntityType]
		if !ok {
			v.add("links", "a story can be linked to people, families and events")
			continue
		}
		if seen[l] {
			v.add("links", "is linked twice")
			continue
		}
		seen[l] = true
		if err := requireInTree(ctx, q, table, l.EntityID, a.TreeID); errors.Is(err, ErrNotFound) {
			v.add("links", "a linked "+l.EntityType+" does not exist")
		} else if err != nil {
			return err
		}
	}
	return v.err()
}

// storyDate is what the stories table keeps about a date: its sort key,
// and whether it is a single exact day (for "On this day").
func storyDate(date string) (sortKey sql.NullInt64, exact bool) {
	d, err := gendate.Parse(date)
	if err != nil {
		return sql.NullInt64{}, false
	}
	if k, ok := d.SortKey(); ok {
		sortKey = sql.NullInt64{Int64: int64(k), Valid: true}
	}
	exact = d.Qualifier == gendate.QualifierNone && d.Start != nil && d.Start.Month != 0 && d.Start.Day != 0
	return sortKey, exact
}

func writeStoryLinks(ctx context.Context, tx *sql.Tx, id int64, links []StoryLinkInput) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM story_links WHERE story_id = ?`, id); err != nil {
		return err
	}
	for i, l := range links {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO story_links (story_id, entity_type, entity_id, sort_order) VALUES (?, ?, ?, ?)`,
			id, l.EntityType, l.EntityID, i); err != nil {
			return err
		}
	}
	return nil
}

func insertStory(ctx context.Context, tx *sql.Tx, a Actor, in StoryInput, xref, now string) (int64, error) {
	sortKey, exact := storyDate(in.Date)
	res, err := tx.ExecContext(ctx, `
		INSERT INTO stories (tree_id, title, body, date_raw, date_sort, date_exact, place_id, kind, mood, author_person_id, privacy,
			external_id, gedcom_xref, created_at, updated_at, created_by, updated_by, created_by_token)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.TreeID, in.Title, in.Text, in.Date, sortKey, exact, nullIDPtr(in.PlaceID), in.Kind, in.Mood, nullIDPtr(in.AuthorID),
		in.Privacy, externalIDValue(in.ExternalID), xref, now, now, nullID(a.UserID), nullID(a.UserID), a.tokenID())
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	return id, writeStoryLinks(ctx, tx, id, in.Links)
}

func externalIDValue(id *string) sql.NullString {
	if id == nil || *id == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: *id, Valid: true}
}

// storyIDByExternalID finds the story of the tree with the external id
// that the actor may see.
func storyIDByExternalID(ctx context.Context, q queryer, a Actor, externalID string) (int64, error) {
	var id int64
	err := q.QueryRowContext(ctx, `SELECT id FROM stories st WHERE tree_id = ? AND external_id = ?`+storyVisible(a),
		a.TreeID, externalID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return id, err
}

// checkExternalIDFree fails with ExternalIDTakenError when a story other
// than self has the external id in.ExternalID.
func checkExternalIDFree(ctx context.Context, q queryer, a Actor, self int64, in StoryInput) error {
	if in.ExternalID == nil || *in.ExternalID == "" {
		return nil
	}
	var other int64
	err := q.QueryRowContext(ctx, `SELECT id FROM stories WHERE tree_id = ? AND external_id = ? AND id <> ?`,
		a.TreeID, *in.ExternalID, self).Scan(&other)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return &ExternalIDTakenError{StoryID: other}
}

// CreateStory adds a story.
func (s *Store) CreateStory(ctx context.Context, a Actor, in StoryInput) (Story, error) {
	in.normalize()
	var st Story
	err := s.tx(ctx, func(tx *sql.Tx) (err error) {
		st, err = s.createStory(ctx, tx, a, in)
		return err
	})
	return st, err
}

func (s *Store) createStory(ctx context.Context, tx *sql.Tx, a Actor, in StoryInput) (Story, error) {
	if err := s.validateStory(ctx, tx, a, in); err != nil {
		return Story{}, err
	}
	if err := checkExternalIDFree(ctx, tx, a, 0, in); err != nil {
		return Story{}, err
	}
	id, err := insertStory(ctx, tx, a, in, "", s.now())
	if err != nil {
		return Story{}, err
	}
	if err := s.addCitations(ctx, tx, a, "story", id, in.AddCitations); err != nil {
		return Story{}, err
	}
	st, err := s.getStory(ctx, tx, a, id)
	if err != nil {
		return Story{}, err
	}
	return st, s.logChange(ctx, tx, a, "story", id, "create", nil, st)
}

// UpdateStory replaces a story and its links. Its external id stays unless
// in.ExternalID is given.
func (s *Store) UpdateStory(ctx context.Context, a Actor, id int64, in StoryInput) (Story, error) {
	in.normalize()
	var st Story
	err := s.tx(ctx, func(tx *sql.Tx) (err error) {
		st, err = s.updateStory(ctx, tx, a, id, in)
		return err
	})
	return st, err
}

func (s *Store) updateStory(ctx context.Context, tx *sql.Tx, a Actor, id int64, in StoryInput) (Story, error) {
	before, err := s.getStory(ctx, tx, a, id)
	if err != nil {
		return Story{}, err
	}
	if in.ExternalID == nil {
		in.ExternalID = before.ExternalID
	}
	if err := s.validateStory(ctx, tx, a, in); err != nil {
		return Story{}, err
	}
	if err := checkExternalIDFree(ctx, tx, a, id, in); err != nil {
		return Story{}, err
	}
	sortKey, exact := storyDate(in.Date)
	if _, err := tx.ExecContext(ctx, `
		UPDATE stories SET title = ?, body = ?, date_raw = ?, date_sort = ?, date_exact = ?, place_id = ?, kind = ?, mood = ?,
			author_person_id = ?, privacy = ?, external_id = ?, updated_at = ?, updated_by = ?
		WHERE id = ? AND tree_id = ?`,
		in.Title, in.Text, in.Date, sortKey, exact, nullIDPtr(in.PlaceID), in.Kind, in.Mood, nullIDPtr(in.AuthorID), in.Privacy,
		externalIDValue(in.ExternalID), s.now(), nullID(a.UserID), id, a.TreeID); err != nil {
		return Story{}, err
	}
	if err := writeStoryLinks(ctx, tx, id, in.Links); err != nil {
		return Story{}, err
	}
	if err := s.addCitations(ctx, tx, a, "story", id, in.AddCitations); err != nil {
		return Story{}, err
	}
	if err := s.removeCitations(ctx, tx, a, "story", id, in.RemoveCitations); err != nil {
		return Story{}, err
	}
	st, err := s.getStory(ctx, tx, a, id)
	if err != nil {
		return Story{}, err
	}
	return st, s.logChange(ctx, tx, a, "story", id, "update", before, st)
}

// PutStoryByExternalID creates the story with the external id, or replaces
// the one that has it, so a companion app can send a story again without
// making a duplicate. created reports which of the two happened.
// in.ExternalID may be left out; if given, it must be externalID.
func (s *Store) PutStoryByExternalID(ctx context.Context, a Actor, externalID string, in StoryInput) (st Story, created bool, err error) {
	if !ValidExternalID(externalID) {
		return Story{}, false, &ValidationError{Fields: map[string]string{
			"externalId": "use 1 to 200 characters, without control characters or leading or trailing spaces"}}
	}
	if in.ExternalID != nil && *in.ExternalID != externalID {
		return Story{}, false, &ValidationError{Fields: map[string]string{"externalId": "does not match the address"}}
	}
	in.ExternalID = &externalID
	in.normalize()
	err = s.tx(ctx, func(tx *sql.Tx) error {
		id, err := storyIDByExternalID(ctx, tx, a, externalID)
		switch {
		case errors.Is(err, ErrNotFound):
			created = true
			st, err = s.createStory(ctx, tx, a, in)
		case err == nil:
			st, err = s.updateStory(ctx, tx, a, id, in)
		}
		return err
	})
	return st, created, err
}

// DeleteStory removes a story; its recordings and photos stay in the media
// list.
func (s *Store) DeleteStory(ctx context.Context, a Actor, id int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		return s.deleteStory(ctx, tx, a, id)
	})
}

// DeleteStoryByExternalID removes the story with the external id.
func (s *Store) DeleteStoryByExternalID(ctx context.Context, a Actor, externalID string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		id, err := storyIDByExternalID(ctx, tx, a, externalID)
		if err != nil {
			return err
		}
		return s.deleteStory(ctx, tx, a, id)
	})
}

func (s *Store) deleteStory(ctx context.Context, tx *sql.Tx, a Actor, id int64) error {
	before, err := s.getStory(ctx, tx, a, id)
	if err != nil {
		return err
	}
	cited, err := citedBy(ctx, tx, "story", []int64{id})
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM stories WHERE id = ? AND tree_id = ?`, id, a.TreeID); err != nil {
		return err
	}
	if err := s.logChange(ctx, tx, a, "story", id, "delete", before, nil); err != nil {
		return err
	}
	return s.pruneCitations(ctx, tx, a, cited)
}

// GetStoryByExternalID returns the story with the external id, under the
// same rules as GetStory.
func (s *Store) GetStoryByExternalID(ctx context.Context, a Actor, externalID string) (Story, error) {
	id, err := storyIDByExternalID(ctx, s.DB, a, externalID)
	if err != nil {
		return Story{}, err
	}
	return s.getStory(ctx, s.DB, a, id)
}

// GetStory returns one story with its links and citations. A private story
// does not exist for those who may not edit the tree.
func (s *Store) GetStory(ctx context.Context, a Actor, id int64) (Story, error) {
	return s.getStory(ctx, s.DB, a, id)
}

// storyVisible is a condition on stories st for what the actor may see. A
// token always sees the stories it created itself.
func storyVisible(a Actor) string {
	if a.SeesPrivate() {
		return ""
	}
	return ` AND (st.privacy = 'family' OR ` + a.ownedBy("st.created_by_token") + `)`
}

// hiddenStories returns which of the stories do not exist for the actor:
// private stories it may not see, stories about living people hidden from
// it, and ids of no story in its tree.
func (s *Store) hiddenStories(ctx context.Context, q queryer, a Actor, ids []int64) (map[int64]bool, error) {
	hidden := map[int64]bool{}
	if a.SeesPrivate() {
		return hidden, nil
	}
	for _, id := range ids {
		if _, done := hidden[id]; done {
			continue
		}
		_, err := s.getStory(ctx, q, a, id)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return nil, err
		}
		hidden[id] = err != nil
	}
	return hidden, nil
}

func (s *Store) getStory(ctx context.Context, q queryer, a Actor, id int64) (Story, error) {
	var st Story
	var place, author sql.NullInt64
	var externalID sql.NullString
	var own bool
	err := q.QueryRowContext(ctx, `
		SELECT id, title, body, date_raw, place_id, kind, mood, author_person_id, privacy, external_id, created_at, updated_at,
			`+a.ownedBy("st.created_by_token")+`
		FROM stories st WHERE id = ? AND tree_id = ?`+storyVisible(a), id, a.TreeID).Scan(
		&st.ID, &st.Title, &st.Text, &st.Date, &place, &st.Kind, &st.Mood, &author, &st.Privacy, &externalID, &st.CreatedAt, &st.UpdatedAt, &own)
	if errors.Is(err, sql.ErrNoRows) {
		return Story{}, ErrNotFound
	}
	if err != nil {
		return Story{}, err
	}
	if externalID.Valid {
		st.ExternalID = &externalID.String
	}
	if place.Valid {
		refs, err := placeRefs(ctx, q, a, []int64{place.Int64})
		if err != nil {
			return Story{}, err
		}
		if r, ok := refs[place.Int64]; ok {
			st.Place = &r
		}
	}
	links, err := s.storyLinks(ctx, q, a, []int64{id})
	if err != nil {
		return Story{}, err
	}
	st.Links = links[id]
	if st.Links == nil {
		st.Links = []StoryLink{}
	}
	if author.Valid {
		refs, err := s.personRefs(ctx, q, a, []int64{author.Int64})
		if err != nil {
			return Story{}, err
		}
		if r, ok := refs[author.Int64]; ok {
			st.Author = &r
		}
	}
	if !own && hidesStory(a, st.Links, st.Author) {
		return Story{}, ErrNotFound
	}
	cits, err := citationRefs(ctx, q, a, "story", []int64{id})
	if err != nil {
		return Story{}, err
	}
	st.Citations = orEmpty(cits[id])
	return st, nil
}

// storyLinks returns the links of the given stories, in order, with the
// people each link stands for.
func (s *Store) storyLinks(ctx context.Context, q queryer, a Actor, storyIDs []int64) (map[int64][]StoryLink, error) {
	out := map[int64][]StoryLink{}
	if len(storyIDs) == 0 {
		return out, nil
	}
	rows, err := q.QueryContext(ctx, `
		SELECT l.story_id, l.entity_type, l.entity_id,
			CASE l.entity_type WHEN 'person' THEN l.entity_id WHEN 'event' THEN e.person_id ELSE NULL END,
			COALESCE(f.partner1_id, ef.partner1_id), COALESCE(f.partner2_id, ef.partner2_id),
			COALESCE(e.type || CASE WHEN e.custom_label <> '' THEN ':' || e.custom_label ELSE '' END, ''), COALESCE(e.date_raw, '')
		FROM story_links l
			LEFT JOIN families f ON l.entity_type = 'family' AND f.id = l.entity_id
			LEFT JOIN events e ON l.entity_type = 'event' AND e.id = l.entity_id
			LEFT JOIN families ef ON ef.id = e.family_id
		WHERE l.story_id IN (`+placeholders(len(storyIDs))+`)
		ORDER BY l.story_id, l.sort_order`, int64Args(storyIDs)...)
	if err != nil {
		return nil, err
	}
	type row struct {
		storyID int64
		link    StoryLink
		persons []int64
	}
	var list []row
	var ids []int64
	for rows.Next() {
		var r row
		var p, p1, p2 sql.NullInt64
		if err := rows.Scan(&r.storyID, &r.link.EntityType, &r.link.EntityID, &p, &p1, &p2, &r.link.EventType, &r.link.EventDate); err != nil {
			rows.Close()
			return nil, err
		}
		for _, id := range []sql.NullInt64{p, p1, p2} {
			if id.Valid {
				r.persons = append(r.persons, id.Int64)
			}
		}
		list = append(list, r)
		ids = append(ids, r.persons...)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	refs, err := s.personRefs(ctx, q, a, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range list {
		r.link.Persons = []PersonRef{}
		for _, id := range r.persons {
			if p, ok := refs[id]; ok {
				r.link.Persons = append(r.link.Persons, p)
			}
		}
		out[r.storyID] = append(out[r.storyID], r.link)
	}
	return out, nil
}

// storyOfPerson is a condition on stories st: written by the person, or
// linked to them, to one of their events, or to a family or family event
// in which they are a partner.
const storyOfPerson = `(st.author_person_id = ? OR EXISTS (
	SELECT 1 FROM story_links sl
		LEFT JOIN events se ON sl.entity_type = 'event' AND se.id = sl.entity_id
		LEFT JOIN families sf ON sf.id = CASE sl.entity_type WHEN 'family' THEN sl.entity_id ELSE se.family_id END
	WHERE sl.story_id = st.id AND ((sl.entity_type = 'person' AND sl.entity_id = ?) OR se.person_id = ?
		OR sf.partner1_id = ? OR sf.partner2_id = ?)))`

// ListStories lists stories by date, undated ones last.
func (s *Store) ListStories(ctx context.Context, a Actor, f StoryFilter) ([]StoryRef, error) {
	where, args := []string{"st.tree_id = ?"}, []any{a.TreeID}
	for _, word := range strings.Fields(f.Query) {
		like := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(word) + "%"
		where = append(where, `(st.title LIKE ? ESCAPE '\' OR st.body LIKE ? ESCAPE '\')`)
		args = append(args, like, like)
	}
	if f.PersonID != 0 {
		where = append(where, storyOfPerson)
		for range 5 {
			args = append(args, f.PersonID)
		}
	}
	if f.Kind != "" {
		where, args = append(where, "st.kind = ?"), append(args, f.Kind)
	}
	if f.Mood != "" {
		where, args = append(where, "st.mood = ?"), append(args, f.Mood)
	}
	if f.ExternalID != "" {
		where, args = append(where, "st.external_id = ?"), append(args, f.ExternalID)
	}
	if f.Year != 0 {
		where, args = append(where, "st.date_sort >= ? AND st.date_sort < ?"), append(args, f.Year*10000, (f.Year+1)*10000)
	}
	rows, err := s.DB.QueryContext(ctx, `
		SELECT st.id, st.title, st.date_raw, st.kind, st.mood, st.privacy, st.external_id, st.author_person_id, substr(st.body, 1, 400),
			EXISTS (SELECT 1 FROM media_links l JOIN media m ON m.id = l.media_id
				WHERE l.entity_type = 'story' AND l.entity_id = st.id AND m.kind = 'audio'),
			`+a.ownedBy("st.created_by_token")+`
		FROM stories st WHERE `+strings.Join(where, " AND ")+storyVisible(a)+`
		ORDER BY st.date_sort IS NULL, st.date_sort, st.id LIMIT 1000`, args...)
	if err != nil {
		return nil, err
	}
	list := []StoryRef{}
	var authors []sql.NullInt64
	var ids, foreign []int64
	for rows.Next() {
		var r StoryRef
		var author sql.NullInt64
		var externalID sql.NullString
		var own bool
		if err := rows.Scan(&r.ID, &r.Title, &r.Date, &r.Kind, &r.Mood, &r.Privacy, &externalID, &author, &r.Excerpt, &r.HasRecording, &own); err != nil {
			rows.Close()
			return nil, err
		}
		if externalID.Valid {
			r.ExternalID = &externalID.String
		}
		r.Excerpt = excerpt(r.Excerpt, 200)
		if !own {
			foreign = append(foreign, r.ID)
		}
		list = append(list, r)
		authors = append(authors, author)
		if author.Valid {
			ids = append(ids, author.Int64)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	refs, err := s.personRefsChunked(ctx, a, ids)
	if err != nil {
		return nil, err
	}
	for i, au := range authors {
		if au.Valid {
			if r, ok := refs[au.Int64]; ok {
				list[i].Author = &r
			}
		}
	}
	if !a.HidesLiving() || len(foreign) == 0 {
		return list, nil
	}
	links, err := s.storyLinks(ctx, s.DB, a, foreign)
	if err != nil {
		return nil, err
	}
	isForeign := map[int64]bool{}
	for _, id := range foreign {
		isForeign[id] = true
	}
	shown := []StoryRef{}
	for _, r := range list {
		if !isForeign[r.ID] || !hidesStory(a, links[r.ID], r.Author) {
			shown = append(shown, r)
		}
	}
	return shown, nil
}

// excerpt is the start of a Markdown text as plain words, cut at a word
// boundary.
func excerpt(s string, n int) string {
	s = strings.NewReplacer("#", "", "*", "", "_", "", ">", "", "`", "").Replace(s)
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)[:n]
	if i := strings.LastIndexByte(string(r), ' '); i > n/2 {
		return string(r)[:i] + "…"
	}
	return string(r) + "…"
}

// DayStory is a story dated to a given day of the year.
type DayStory struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	Year  int    `json:"year"`
	Kind  string `json:"kind"`
}

// storiesOnDay lists stories dated exactly to month and day that the actor
// may see and that shown accepts, given whom they are about and the author.
func (s *Store) storiesOnDay(ctx context.Context, a Actor, month, day int, shown func([]StoryLink, sql.NullInt64) bool) ([]DayStory, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT st.id, st.title, st.date_sort / 10000, st.kind, st.author_person_id FROM stories st
		WHERE st.tree_id = ? AND st.date_exact = 1 AND st.date_sort % 10000 = ?`+storyVisible(a)+`
		ORDER BY st.date_sort, st.id`, a.TreeID, month*100+day)
	if err != nil {
		return nil, err
	}
	var list []DayStory
	var authors []sql.NullInt64
	for rows.Next() {
		var d DayStory
		var author sql.NullInt64
		if err := rows.Scan(&d.ID, &d.Title, &d.Year, &d.Kind, &author); err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, d)
		authors = append(authors, author)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	ids := make([]int64, len(list))
	for i, d := range list {
		ids[i] = d.ID
	}
	links, err := s.storyLinks(ctx, s.DB, a, ids)
	if err != nil {
		return nil, err
	}
	out := []DayStory{}
	for i, d := range list {
		if shown(links[d.ID], authors[i]) {
			out = append(out, d)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Year < out[j].Year })
	return out, nil
}

// hidesStory reports whether a story is hidden from the actor because it is
// about, or by, a living person: for a token without the private flag, as
// for a share link with living_names. A token still sees the stories it
// created itself.
func hidesStory(a Actor, links []StoryLink, author *PersonRef) bool {
	if !a.HidesLiving() {
		return false
	}
	if author != nil && author.Living {
		return true
	}
	for _, l := range links {
		for _, p := range l.Persons {
			if p.Living {
				return true
			}
		}
	}
	return false
}

// storyShown reports whether show accepts everyone a story is about and
// its author. A story about nobody passes.
func storyShown(links []StoryLink, author sql.NullInt64, show func(int64) bool) bool {
	if author.Valid && !show(author.Int64) {
		return false
	}
	for _, l := range links {
		for _, p := range l.Persons {
			if !show(p.ID) {
				return false
			}
		}
	}
	return true
}

// storyAboutAnyone reports whether a story names an author or anyone it is
// about.
func storyAboutAnyone(links []StoryLink, author sql.NullInt64) bool {
	if author.Valid {
		return true
	}
	for _, l := range links {
		if len(l.Persons) > 0 {
			return true
		}
	}
	return false
}
