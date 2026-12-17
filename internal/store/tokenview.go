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

// Relationship reduces the people on the way. The kind and the path are
// kept: they show no more than the tree graph does.
func (f *LivingFilter) Relationship(r RelationshipReport) RelationshipReport {
	if f == nil {
		return r
	}
	for id, p := range r.Persons {
		r.Persons[id] = f.sc.ref(p)
	}
	return r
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
	principals, err := eventPrincipals(ctx, s.DB, a, e.PersonID, e.FamilyID)
	if err != nil {
		return Event{}, err
	}
	for _, id := range principals {
		if !f.sc.full(id) {
			return Event{}, ErrNotFound
		}
	}
	return f.sc.events([]Event{e})[0], nil
}

// PersonRecord reduces a person's own record.
func (f *LivingFilter) PersonRecord(p Person) Person {
	if f == nil {
		return p
	}
	return f.sc.person(PersonDetail{Person: p}).Person
}

// eventPrincipals are the people an event belongs to: its person, or the
// partners of its family.
func eventPrincipals(ctx context.Context, q queryer, a Actor, personID, familyID *int64) ([]int64, error) {
	var out []int64
	if personID != nil {
		out = append(out, *personID)
	}
	if familyID != nil {
		var p1, p2 sql.NullInt64
		err := q.QueryRowContext(ctx, `SELECT partner1_id, partner2_id FROM families WHERE id = ? AND tree_id = ?`,
			*familyID, a.TreeID).Scan(&p1, &p2)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		for _, p := range []sql.NullInt64{p1, p2} {
			if p.Valid {
				out = append(out, p.Int64)
			}
		}
	}
	return out, nil
}

// ErrNeedsPrivate is returned when an API token without the private flag
// would change what it cannot see of a living person.
var ErrNeedsPrivate = errors.New("this API token lacks the private flag to change a living person's details")

// checkLivingWrite fails with ErrNeedsPrivate when the actor hides living
// people and one of the people is living. Such a token sees only their
// name and sex: it could not see what it overwrites, and declaring them
// dead would lift the protection for every token.
func (s *Store) checkLivingWrite(ctx context.Context, q queryer, a Actor, ids ...int64) error {
	if !a.HidesLiving() || len(ids) == 0 {
		return nil
	}
	refs, err := s.personRefs(ctx, q, a, ids)
	if err != nil {
		return err
	}
	for _, r := range refs {
		if r.Living {
			return ErrNeedsPrivate
		}
	}
	return nil
}

// checkLivingEvent is checkLivingWrite for the principals of an event.
func (s *Store) checkLivingEvent(ctx context.Context, q queryer, a Actor, personID, familyID *int64) error {
	if !a.HidesLiving() {
		return nil
	}
	ids, err := eventPrincipals(ctx, q, a, personID, familyID)
	if err != nil {
		return err
	}
	return s.checkLivingWrite(ctx, q, a, ids...)
}

// checkLivingRecord is checkLivingWrite for the people a person, event or
// family record belongs to; other records belong to no one.
func (s *Store) checkLivingRecord(ctx context.Context, q queryer, a Actor, entityType string, id int64) error {
	if !a.HidesLiving() {
		return nil
	}
	switch entityType {
	case "person":
		return s.checkLivingWrite(ctx, q, a, id)
	case "family":
		return s.checkLivingEvent(ctx, q, a, nil, &id)
	case "event":
		var personID, familyID sql.NullInt64
		err := q.QueryRowContext(ctx, `SELECT person_id, family_id FROM events WHERE id = ? AND tree_id = ?`, id, a.TreeID).
			Scan(&personID, &familyID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return s.checkLivingEvent(ctx, q, a, ptrID(personID), ptrID(familyID))
	}
	return nil
}

// checkLivingFamily is checkLivingWrite for the partners of a family.
func (s *Store) checkLivingFamily(ctx context.Context, q queryer, a Actor, partners ...*int64) error {
	var ids []int64
	for _, p := range partners {
		if p != nil {
			ids = append(ids, *p)
		}
	}
	return s.checkLivingWrite(ctx, q, a, ids...)
}

func partnerID(r *PersonRef) *int64 {
	if r == nil {
		return nil
	}
	return &r.ID
}
