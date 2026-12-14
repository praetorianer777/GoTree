package store

import (
	"context"
	"database/sql"
	"errors"
)

// LivingFilter reduces living people to their name and sex for an API token
// without the private flag, by the rules of a share link with living_names.
// A nil filter changes nothing.
type LivingFilter struct {
	sc *shareScope
}

// LivingFilter returns the filter for the actor; nil when the actor may
// see living people in full.
func (s *Store) LivingFilter(ctx context.Context, a Actor) (*LivingFilter, error) {
	if !a.HidesLiving() {
		return nil, nil
	}
	living, err := s.livingAll(ctx, a)
	if err != nil {
		return nil, err
	}
	return &LivingFilter{sc: &shareScope{living: living, namesOnly: true}}, nil
}

// Refs reduces a list of people in place.
func (f *LivingFilter) Refs(list []PersonRef) {
	if f == nil {
		return
	}
	for i := range list {
		list[i] = f.sc.ref(list[i])
	}
}

// Ref reduces one person.
func (f *LivingFilter) Ref(r *PersonRef) *PersonRef {
	if f == nil || r == nil {
		return r
	}
	v := f.sc.ref(*r)
	return &v
}

// Person reduces a person with their events and families.
func (f *LivingFilter) Person(d PersonDetail) PersonDetail {
	if f == nil {
		return d
	}
	return f.sc.person(d)
}

// Family drops the events, notes and citations of a family with a living
// partner and reduces the people in it.
func (f *LivingFilter) Family(fam Family) Family {
	if f == nil {
		return fam
	}
	return f.sc.family(fam)
}

// Tree reduces the people of a tree graph.
func (f *LivingFilter) Tree(g TreeGraph) TreeGraph {
	if f == nil {
		return g
	}
	for id, p := range g.Persons {
		g.Persons[id] = f.sc.ref(p)
	}
	return g
}

// Story reduces the people a story is about and its author.
func (f *LivingFilter) Story(st Story) Story {
	if f == nil {
		return st
	}
	st.Author = f.Ref(st.Author)
	for i := range st.Links {
		f.Refs(st.Links[i].Persons)
	}
	return st
}

// StoryRefs reduces the authors of a story list in place.
func (f *LivingFilter) StoryRefs(list []StoryRef) {
	if f == nil {
		return
	}
	for i := range list {
		list[i].Author = f.Ref(list[i].Author)
	}
}

// FilterEvent hides an event of a living person, or of a family with a living
// partner, behind ErrNotFound, and reduces its participants.
func (s *Store) FilterEvent(ctx context.Context, f *LivingFilter, a Actor, e Event) (Event, error) {
	if f == nil {
		return e, nil
	}
	principals := []int64{}
	if e.PersonID != nil {
		principals = append(principals, *e.PersonID)
	}
	if e.FamilyID != nil {
		var p1, p2 sql.NullInt64
		err := s.DB.QueryRowContext(ctx, `SELECT partner1_id, partner2_id FROM families WHERE id = ? AND tree_id = ?`,
			*e.FamilyID, a.TreeID).Scan(&p1, &p2)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return Event{}, err
		}
		for _, p := range []sql.NullInt64{p1, p2} {
			if p.Valid {
				principals = append(principals, p.Int64)
			}
		}
	}
	for _, id := range principals {
		if !f.sc.full(id) {
			return Event{}, ErrNotFound
		}
	}
	return f.sc.events([]Event{e})[0], nil
}
