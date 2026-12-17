package store

import (
	"context"
	"database/sql"
	"errors"
	"sort"
)

// shareScope decides, per person, what a share link reveals. Everything a
// visitor sees passes through it: people outside the scope do not exist
// for them, and with living_names, living people keep their name and sex
// but lose dates, events, notes and other names.
type shareScope struct {
	// visible is nil when the whole tree is in scope.
	visible   map[int64]bool
	living    map[int64]bool
	namesOnly bool
	deceased  bool
}

func (sc *shareScope) sees(id int64) bool {
	if sc.visible != nil && !sc.visible[id] {
		return false
	}
	return !(sc.deceased && sc.living[id])
}

// reduced reports whether only the name of a visible person may be shown.
func (sc *shareScope) reduced(id int64) bool { return sc.namesOnly && sc.living[id] }

func (sc *shareScope) full(id int64) bool { return sc.sees(id) && !sc.reduced(id) }

// story reports whether the link shows a story: everyone it is about and
// its author in full. A link limited to one branch only shows stories that
// are about someone in it, not those about nobody.
func (sc *shareScope) story(links []StoryLink, author sql.NullInt64) bool {
	return storyShown(links, author, sc.full) && (sc.visible == nil || storyAboutAnyone(links, author))
}

func (s *Store) scopeOf(ctx context.Context, sh Share) (*shareScope, error) {
	living, err := s.livingAll(ctx, sh.Actor)
	if err != nil {
		return nil, err
	}
	sc := &shareScope{
		living:    living,
		namesOnly: sh.Link.Privacy == SharePrivacyLivingNames,
		deceased:  sh.Link.Privacy == SharePrivacyDeceased,
	}
	if sh.Link.Scope == ShareScopeDescendants && sh.Link.Root != nil {
		sc.visible, err = s.descendantsWithPartners(ctx, sh.Actor, sh.Link.Root.ID)
		if err != nil {
			return nil, err
		}
	}
	return sc, nil
}

// descendantsWithPartners is root, everyone descending from root, and the
// partners of all of them.
func (s *Store) descendantsWithPartners(ctx context.Context, a Actor, root int64) (map[int64]bool, error) {
	fams, err := s.familyLinks(ctx, a)
	if err != nil {
		return nil, err
	}
	byPartner := map[int64][]familyRow{}
	for _, f := range fams {
		for _, p := range []int64{f.p1, f.p2} {
			if p != 0 {
				byPartner[p] = append(byPartner[p], f)
			}
		}
	}
	out := map[int64]bool{root: true}
	// Descendants are tracked apart from out, which also holds partners:
	// someone who married into the line can be a descendant as well, and
	// their own branch must still be walked.
	walked := map[int64]bool{root: true}
	queue := []int64{root}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		for _, f := range byPartner[id] {
			for _, p := range []int64{f.p1, f.p2} {
				if p != 0 {
					out[p] = true
				}
			}
			for _, c := range f.children {
				out[c.id] = true
				if !walked[c.id] {
					walked[c.id] = true
					queue = append(queue, c.id)
				}
			}
		}
	}
	return out, nil
}

// ref keeps the portrait of people shown in full only; a visitor loads it
// through SharePortrait, never through the media endpoints.
func (sc *shareScope) ref(r PersonRef) PersonRef {
	if !sc.full(r.ID) {
		r.Portrait = nil
	}
	if sc.reduced(r.ID) {
		r.BirthDate, r.DeathDate = "", ""
	}
	return r
}

func (sc *shareScope) refPtr(r *PersonRef) *PersonRef {
	if r == nil || !sc.sees(r.ID) {
		return nil
	}
	v := sc.ref(*r)
	return &v
}

func (sc *shareScope) family(f Family) Family {
	whole := true
	for _, p := range []*PersonRef{f.Partner1, f.Partner2} {
		if p != nil && !sc.full(p.ID) {
			whole = false
		}
	}
	f.Partner1, f.Partner2 = sc.refPtr(f.Partner1), sc.refPtr(f.Partner2)
	children := []ChildLink{}
	for _, c := range f.Children {
		if sc.sees(c.Person.ID) {
			c.Person = sc.ref(c.Person)
			children = append(children, c)
		}
	}
	f.Children = children
	// A marriage date or note says as much about a hidden partner as about
	// the visible one.
	if !whole {
		f.Events, f.Notes, f.Citations = []Event{}, "", []CitationRef{}
	} else {
		f.Events = sc.events(f.Events)
	}
	return f
}

func (sc *shareScope) events(events []Event) []Event {
	out := []Event{}
	for _, e := range events {
		parts := []Participant{}
		for _, p := range e.Participants {
			if sc.sees(p.Person.ID) {
				p.Person = sc.ref(p.Person)
				parts = append(parts, p)
			}
		}
		e.Participants = parts
		out = append(out, e)
	}
	return out
}

// ShareInfo describes a share link to its visitor.
type ShareInfo struct {
	TreeName string     `json:"treeName"`
	Label    string     `json:"label"`
	Scope    string     `json:"scope"`
	Privacy  string     `json:"privacy"`
	Root     *PersonRef `json:"root"`
	// StartID is the person to open first: the root, or else the first
	// visible person.
	StartID *int64 `json:"startId"`
}

// ShareInfo returns what the link shows.
func (s *Store) ShareInfo(ctx context.Context, sh Share) (ShareInfo, error) {
	sc, err := s.scopeOf(ctx, sh)
	if err != nil {
		return ShareInfo{}, err
	}
	info := ShareInfo{TreeName: sh.TreeName, Label: sh.Link.Label, Scope: sh.Link.Scope, Privacy: sh.Link.Privacy}
	if sh.Link.Root != nil && sc.sees(sh.Link.Root.ID) {
		info.Root = sc.refPtr(sh.Link.Root)
		info.StartID = &sh.Link.Root.ID
		return info, nil
	}
	list, err := s.SharePersons(ctx, sh, "")
	if err != nil {
		return ShareInfo{}, err
	}
	if len(list.Items) > 0 {
		info.StartID = &list.Items[0].ID
	}
	return info, nil
}

// maxShareResults bounds a share link's person list.
const maxShareResults = 100

// SharePersons searches the people a link shows.
func (s *Store) SharePersons(ctx context.Context, sh Share, query string) (PersonList, error) {
	sc, err := s.scopeOf(ctx, sh)
	if err != nil {
		return PersonList{}, err
	}
	out := PersonList{Items: []PersonRef{}}
	for offset := 0; ; offset += 500 {
		page, err := s.ListPersons(ctx, sh.Actor, query, 500, offset)
		if err != nil {
			return PersonList{}, err
		}
		for _, p := range page.Items {
			if !sc.sees(p.ID) || (query != "" && sc.reduced(p.ID) && !nameMatches(query, p)) {
				continue
			}
			out.Total++
			if len(out.Items) < maxShareResults {
				out.Items = append(out.Items, sc.ref(p))
			}
		}
		if offset+len(page.Items) >= page.Total || len(page.Items) == 0 {
			return out, nil
		}
	}
}

// SharePerson returns a person as the link may show them.
func (s *Store) SharePerson(ctx context.Context, sh Share, id int64) (PersonDetail, error) {
	sc, err := s.scopeOf(ctx, sh)
	if err != nil {
		return PersonDetail{}, err
	}
	if !sc.sees(id) {
		return PersonDetail{}, ErrNotFound
	}
	d, err := s.GetPersonDetail(ctx, sh.Actor, id)
	if err != nil {
		return PersonDetail{}, err
	}
	d = sc.person(d)
	d.CreatedAt, d.UpdatedAt = "", ""
	return d, nil
}

// person reduces a person the scope sees to what it may show of them.
func (sc *shareScope) person(d PersonDetail) PersonDetail {
	id := d.ID
	if !sc.full(id) {
		d.Portrait = nil
	}
	if sc.reduced(id) {
		d.NamePrefix, d.NameSuffix, d.Nickname, d.Notes = "", "", "", ""
		d.IsLiving = nil
		d.AlternateNames, d.Citations, d.Events = []AlternateName{}, []CitationRef{}, []Event{}
	} else {
		var events []Event
		for _, e := range d.Events {
			// Taking part in someone else's event reveals that event; it
			// stays only when its principal could be shown in full.
			if e.Role != "" && (e.PersonID == nil || !sc.full(*e.PersonID)) {
				continue
			}
			events = append(events, e)
		}
		d.Events = sc.events(events)
	}
	for i := range d.ParentFamilies {
		d.ParentFamilies[i] = sc.family(d.ParentFamilies[i])
	}
	for i := range d.PartnerFamilies {
		d.PartnerFamilies[i] = sc.family(d.PartnerFamilies[i])
	}
	return d
}

// ShareTree is Tree limited to what the link shows.
func (s *Store) ShareTree(ctx context.Context, sh Share, rootID int64, opt TreeOptions) (TreeGraph, error) {
	sc, err := s.scopeOf(ctx, sh)
	if err != nil {
		return TreeGraph{}, err
	}
	if !sc.sees(rootID) {
		return TreeGraph{}, ErrNotFound
	}
	g, err := s.Tree(ctx, sh.Actor, rootID, opt)
	if err != nil {
		return TreeGraph{}, err
	}
	persons := map[int64]PersonRef{}
	for id, p := range g.Persons {
		if sc.sees(id) {
			persons[id] = sc.ref(p)
		}
	}
	keep := func(p *int64) *int64 {
		if p != nil && !sc.sees(*p) {
			return nil
		}
		return p
	}
	fams := []TreeFamily{}
	for _, f := range g.Families {
		f.Partner1ID, f.Partner2ID = keep(f.Partner1ID), keep(f.Partner2ID)
		var children []TreeChild
		for _, c := range f.Children {
			if sc.sees(c.PersonID) {
				children = append(children, c)
			}
		}
		f.Children = children
		if f.Partner1ID == nil && f.Partner2ID == nil && len(f.Children) == 0 {
			continue
		}
		if f.Children == nil {
			f.Children = []TreeChild{}
		}
		fams = append(fams, f)
	}
	g.Persons, g.Families = persons, fams
	return g, nil
}

// DayEvent is a birth, marriage or death on a given day of the year.
type DayEvent struct {
	EventID   int64   `json:"eventId"`
	Type      string  `json:"type"`
	Year      int     `json:"year"`
	PersonIDs []int64 `json:"personIds"`
}

// DayReport lists what happened on one day of the year.
type DayReport struct {
	Events []DayEvent `json:"events"`
	// Stories are stories dated to the day; private ones only for those
	// who may edit the tree.
	Stories []DayStory          `json:"stories"`
	Persons map[int64]PersonRef `json:"persons"`
}

// OnThisDay lists births, marriages and deaths of deceased people on the
// given month and day, oldest first, and the stories dated to that day.
// Only exact dates count; for a share link, only people the link shows in
// full, and stories only when it shows everyone they are about in full.
func (s *Store) OnThisDay(ctx context.Context, a Actor, month, day int) (DayReport, error) {
	living, err := s.livingAll(ctx, a)
	if err != nil {
		return DayReport{}, err
	}
	rep, err := s.onThisDay(ctx, a, month, day, func(id int64) bool { return !living[id] })
	if err != nil {
		return rep, err
	}
	show := func(id int64) bool { return !a.HidesLiving() || !living[id] }
	rep.Stories, err = s.storiesOnDay(ctx, a, month, day, func(links []StoryLink, author sql.NullInt64) bool {
		return storyShown(links, author, show)
	})
	return rep, err
}

// ShareOnThisDay is OnThisDay for a share link.
func (s *Store) ShareOnThisDay(ctx context.Context, sh Share, month, day int) (DayReport, error) {
	sc, err := s.scopeOf(ctx, sh)
	if err != nil {
		return DayReport{}, err
	}
	rep, err := s.onThisDay(ctx, sh.Actor, month, day, func(id int64) bool { return sc.full(id) && !sc.living[id] })
	if err != nil {
		return rep, err
	}
	rep.Stories, err = s.storiesOnDay(ctx, sh.Actor, month, day, sc.story)
	return rep, err
}

// ShareStories lists the family stories about a person the link shows in
// full, leaving out those about anyone else it does not show in full.
func (s *Store) ShareStories(ctx context.Context, sh Share, personID int64) ([]StoryRef, error) {
	sc, err := s.scopeOf(ctx, sh)
	if err != nil {
		return nil, err
	}
	if !sc.full(personID) {
		return []StoryRef{}, nil
	}
	list, err := s.ListStories(ctx, sh.Actor, StoryFilter{PersonID: personID})
	if err != nil {
		return nil, err
	}
	out := []StoryRef{}
	for _, r := range list {
		st, err := s.shareStory(ctx, sh, sc, r.ID)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		r.Author, r.HasRecording, r.ExternalID = st.Author, false, nil
		out = append(out, r)
	}
	return out, nil
}

// ShareStory returns a family story when the link shows everyone it is
// about in full.
func (s *Store) ShareStory(ctx context.Context, sh Share, id int64) (Story, error) {
	sc, err := s.scopeOf(ctx, sh)
	if err != nil {
		return Story{}, err
	}
	return s.shareStory(ctx, sh, sc, id)
}

func (s *Store) shareStory(ctx context.Context, sh Share, sc *shareScope, id int64) (Story, error) {
	st, err := s.GetStory(ctx, sh.Actor, id)
	if err != nil {
		return Story{}, err
	}
	var author sql.NullInt64
	if st.Author != nil {
		author = sql.NullInt64{Int64: st.Author.ID, Valid: true}
	}
	if !sc.story(st.Links, author) {
		return Story{}, ErrNotFound
	}
	st.Author = sc.refPtr(st.Author)
	for i := range st.Links {
		for j := range st.Links[i].Persons {
			st.Links[i].Persons[j] = sc.ref(st.Links[i].Persons[j])
		}
	}
	st.CreatedAt, st.UpdatedAt, st.ExternalID = "", "", nil
	return st, nil
}

func (s *Store) onThisDay(ctx context.Context, a Actor, month, day int, show func(int64) bool) (DayReport, error) {
	if month < 1 || month > 12 || day < 1 || day > 31 {
		return DayReport{}, &ValidationError{Fields: map[string]string{"date": "month and day are out of range"}}
	}
	rows, err := s.DB.QueryContext(ctx, `
		SELECT e.id, e.type, e.date_sort / 10000, e.person_id, f.partner1_id, f.partner2_id
		FROM events e LEFT JOIN families f ON f.id = e.family_id
		WHERE e.tree_id = ? AND e.type IN ('BIRT', 'MARR', 'DEAT') AND e.status <> 'disproven'
			AND e.date_qualifier = '' AND e.date_sort > 0 AND e.date_sort % 10000 = ?
		ORDER BY e.date_sort, e.id`, a.TreeID, month*100+day)
	if err != nil {
		return DayReport{}, err
	}
	defer rows.Close()
	rep := DayReport{Events: []DayEvent{}}
	var ids []int64
	for rows.Next() {
		var e DayEvent
		var person, p1, p2 sql.NullInt64
		if err := rows.Scan(&e.EventID, &e.Type, &e.Year, &person, &p1, &p2); err != nil {
			return DayReport{}, err
		}
		for _, p := range []sql.NullInt64{person, p1, p2} {
			if p.Valid {
				e.PersonIDs = append(e.PersonIDs, p.Int64)
			}
		}
		ok := len(e.PersonIDs) > 0
		for _, id := range e.PersonIDs {
			ok = ok && show(id)
		}
		if ok {
			rep.Events = append(rep.Events, e)
			ids = append(ids, e.PersonIDs...)
		}
	}
	if err := rows.Err(); err != nil {
		return DayReport{}, err
	}
	rows.Close()
	rep.Persons, err = s.personRefsChunked(ctx, a, ids)
	for id, r := range rep.Persons {
		r.Portrait = nil
		rep.Persons[id] = r
	}
	sort.SliceStable(rep.Events, func(i, j int) bool { return rep.Events[i].Year < rep.Events[j].Year })
	return rep, err
}

// SharePortrait returns the portrait photo of a person the link shows in
// full, and the face tag it is cropped to (0 for none).
func (s *Store) SharePortrait(ctx context.Context, sh Share, id int64) (Media, int64, error) {
	sc, err := s.scopeOf(ctx, sh)
	if err != nil {
		return Media{}, 0, err
	}
	if !sc.full(id) {
		return Media{}, 0, ErrNotFound
	}
	var mediaID, regionID sql.NullInt64
	err = s.DB.QueryRowContext(ctx, `SELECT portrait_media_id, portrait_region_id FROM persons WHERE id = ? AND tree_id = ?`,
		id, sh.Actor.TreeID).Scan(&mediaID, &regionID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !mediaID.Valid) {
		return Media{}, 0, ErrNotFound
	}
	if err != nil {
		return Media{}, 0, err
	}
	m, err := s.GetMedia(ctx, sh.Actor, mediaID.Int64)
	if err != nil {
		return Media{}, 0, err
	}
	if m.Kind != "image" {
		return Media{}, 0, ErrNotFound
	}
	return m, regionID.Int64, nil
}
