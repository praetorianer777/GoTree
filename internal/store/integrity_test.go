package store

import (
	"testing"
)

func changeCount(t *testing.T, s *Store, entity string, id int64, action string) int {
	t.Helper()
	var n int
	if err := s.DB.QueryRow(`SELECT count(*) FROM change_log WHERE entity_type = ? AND entity_id = ? AND action = ?`,
		entity, id, action).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func exists(t *testing.T, s *Store, table string, id int64) bool {
	t.Helper()
	var ok bool
	if err := s.DB.QueryRow(`SELECT EXISTS (SELECT 1 FROM `+table+` WHERE id = ?)`, id).Scan(&ok); err != nil {
		t.Fatal(err)
	}
	return ok
}

// Deleting both partners of a couple whose marriage was recorded removes
// the family with it, so the export loses nothing.
func TestDeletePersonRemovesFamilyLeftWithEvents(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	paul := mustPerson(t, s, a, "Paul", "Weber")
	eva := newRelative(t, s, a, paul.ID, RelationPartner, "Eva")
	if len(eva.Family.Events) != 1 {
		t.Fatalf("marriage: %+v", eva.Family.Events)
	}
	marr := eva.Family.Events[0].ID
	if err := s.DeletePerson(ctx, a, paul.ID); err != nil {
		t.Fatal(err)
	}
	if !exists(t, s, "families", eva.Family.ID) {
		t.Fatal("family with one partner left was removed")
	}
	if n := changeCount(t, s, "family", eva.Family.ID, "update"); n != 1 {
		t.Errorf("family update logged %d times", n)
	}
	if err := s.DeletePerson(ctx, a, eva.Person.ID); err != nil {
		t.Fatal(err)
	}
	if exists(t, s, "families", eva.Family.ID) || exists(t, s, "events", marr) {
		t.Error("empty family with a marriage event is left")
	}
	if n := changeCount(t, s, "family", eva.Family.ID, "delete"); n != 1 {
		t.Errorf("family delete logged %d times", n)
	}
	rep, err := s.VerifyExport(ctx, a, false, "test")
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK {
		t.Errorf("verify export: %+v", rep.Rows)
	}
}

func TestDeletePersonLogsEvents(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	paul := mustPerson(t, s, a, "Paul", "Weber")
	birth, err := s.CreateEvent(ctx, a, EventInput{PersonID: &paul.ID, Type: "BIRT", Date: "1850"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeletePerson(ctx, a, paul.ID); err != nil {
		t.Fatal(err)
	}
	if n := changeCount(t, s, "event", birth.ID, "delete"); n != 1 {
		t.Errorf("event delete logged %d times", n)
	}
}

func TestAddExistingPartnerAgain(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	paul := mustPerson(t, s, a, "Paul", "Weber")
	eva := newRelative(t, s, a, paul.ID, RelationPartner, "Eva")
	again, err := s.AddRelative(ctx, a, eva.Person.ID, RelativeInput{Relation: RelationPartner, PersonID: &paul.ID})
	if err != nil {
		t.Fatal(err)
	}
	if again.Family.ID != eva.Family.ID {
		t.Errorf("second family %d for the couple of family %d", again.Family.ID, eva.Family.ID)
	}
	var n int
	if err := s.DB.QueryRow(`SELECT count(*) FROM families`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 || len(again.Family.Events) != 1 {
		t.Errorf("families %d, events %+v", n, again.Family.Events)
	}
}

// Deleting the only record a citation cites removes the citation; one that
// still cites something else stays.
func TestDeletingCitedRecordsRemovesOrphanCitations(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	src := mustSource(t, s, a, "Kirchenbuch")
	paul := mustPerson(t, s, a, "Paul", "Weber")
	anna := mustPerson(t, s, a, "Anna", "Weber")
	cite := func(links ...LinkInput) int64 {
		t.Helper()
		c, err := s.CreateCitation(ctx, a, CitationInput{SourceID: src.ID, Links: links})
		if err != nil {
			t.Fatal(err)
		}
		return c.ID
	}
	birth, err := s.CreateEvent(ctx, a, EventInput{PersonID: &paul.ID, Type: "BIRT", Date: "1850"})
	if err != nil {
		t.Fatal(err)
	}
	death, err := s.CreateEvent(ctx, a, EventInput{PersonID: &anna.ID, Type: "DEAT", Date: "1900"})
	if err != nil {
		t.Fatal(err)
	}
	onPaul := cite(LinkInput{EntityType: "person", EntityID: paul.ID})
	onBirth := cite(LinkInput{EntityType: "event", EntityID: birth.ID})
	shared := cite(LinkInput{EntityType: "person", EntityID: paul.ID}, LinkInput{EntityType: "person", EntityID: anna.ID})
	onDeath := cite(LinkInput{EntityType: "event", EntityID: death.ID})
	fam, err := s.CreateFamily(ctx, a, FamilyInput{Partner1ID: &paul.ID, Partner2ID: &anna.ID})
	if err != nil {
		t.Fatal(err)
	}
	onFamily := cite(LinkInput{EntityType: "family", EntityID: fam.ID})

	if err := s.DeletePerson(ctx, a, paul.ID); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{onPaul, onBirth} {
		if exists(t, s, "citations", id) {
			t.Errorf("citation %d of deleted person is left", id)
		}
		if n := changeCount(t, s, "citation", id, "delete"); n != 1 {
			t.Errorf("citation %d delete logged %d times", id, n)
		}
	}
	if !exists(t, s, "citations", shared) || !exists(t, s, "citations", onFamily) {
		t.Error("citation still citing something was removed")
	}
	if err := s.DeleteEvent(ctx, a, death.ID); err != nil {
		t.Fatal(err)
	}
	if exists(t, s, "citations", onDeath) {
		t.Error("citation of deleted event is left")
	}
	if err := s.DeleteFamily(ctx, a, fam.ID); err != nil {
		t.Fatal(err)
	}
	if exists(t, s, "citations", onFamily) {
		t.Error("citation of deleted family is left")
	}

	// A citation of an alternate name goes when the name is removed.
	in := PersonInput{GivenNames: "Anna", Surname: "Weber", AlternateNames: []AlternateNameInput{{Type: "birth", Surname: "Schulz"}}}
	p, err := s.UpdatePerson(ctx, a, anna.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	onName := cite(LinkInput{EntityType: "name", EntityID: p.AlternateNames[0].ID})
	in.AlternateNames = nil
	if _, err := s.UpdatePerson(ctx, a, anna.ID, in); err != nil {
		t.Fatal(err)
	}
	if exists(t, s, "citations", onName) {
		t.Error("citation of removed name is left")
	}
}

// A descendant who married another descendant keeps their own branch in
// descendant views.
func TestDescendantsThroughMarriedInDescendant(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	// Root → X → Y, Root → Z → W → V; Y marries V, V also has Kim with Quinn.
	root := mustPerson(t, s, a, "Root", "Weber")
	x := newRelative(t, s, a, root.ID, RelationChild, "X")
	y := newRelative(t, s, a, x.Person.ID, RelationChild, "Y")
	z := newRelative(t, s, a, root.ID, RelationChild, "Z")
	w := newRelative(t, s, a, z.Person.ID, RelationChild, "W")
	// The couple's family comes first, so V is met as a partner before
	// as a child.
	v := newRelative(t, s, a, y.Person.ID, RelationPartner, "V")
	if _, err := s.AddRelative(ctx, a, w.Person.ID, RelativeInput{Relation: RelationChild, PersonID: &v.Person.ID}); err != nil {
		t.Fatal(err)
	}
	quinn := newRelative(t, s, a, v.Person.ID, RelationPartner, "Quinn")
	kim := newRelative(t, s, a, v.Person.ID, RelationChild, "Kim", func(in *RelativeInput) { in.FamilyID = &quinn.Family.ID })

	g, err := s.Tree(ctx, a, root.ID, TreeOptions{Down: 5})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := g.Persons[kim.Person.ID]; !ok {
		t.Errorf("tree misses Kim: %v", ids(g))
	}
	desc, err := s.descendantsWithPartners(ctx, a, root.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !desc[kim.Person.ID] || !desc[quinn.Person.ID] {
		t.Errorf("descendants miss Kim or Quinn: %v", desc)
	}
}

func TestRetaggedFaceLeavesOldPortrait(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	anna := mustPerson(t, s, a, "Anna", "Müller")
	hans := mustPerson(t, s, a, "Hans", "Müller")
	m, _, err := s.CreateMedia(ctx, a, newMedia(0), &MediaLinkInput{EntityType: "person", EntityID: anna.ID})
	if err != nil {
		t.Fatal(err)
	}
	region := m.Regions[0].ID
	if _, _, err := s.UpdateRegion(ctx, a, region, RegionInput{PersonID: &anna.ID, X: 0.1, Y: 0.1, W: 0.2, H: 0.2}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetPortrait(ctx, a, anna.ID, PortraitInput{MediaID: &m.ID, RegionID: &region}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.UpdateRegion(ctx, a, region, RegionInput{PersonID: &hans.ID, X: 0.1, Y: 0.1, W: 0.2, H: 0.2}); err != nil {
		t.Fatal(err)
	}
	p, err := s.GetPerson(ctx, a, anna.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p.Portrait == nil || p.Portrait.MediaID != m.ID || p.Portrait.RegionID != nil {
		t.Errorf("Anna's portrait: %+v", p.Portrait)
	}
}

func TestPlaceCycleBeyondDepthLimit(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	top, err := s.CreatePlace(ctx, a, PlaceInput{Name: "Top"})
	if err != nil {
		t.Fatal(err)
	}
	parent := top.ID
	for i := range 40 {
		p, err := s.CreatePlace(ctx, a, PlaceInput{Name: "Level " + string(rune('A'+i)), ParentID: &parent})
		if err != nil {
			t.Fatal(err)
		}
		parent = p.ID
	}
	_, err = s.UpdatePlace(ctx, a, top.ID, PlaceInput{Name: "Top", ParentID: &parent})
	validationField(t, err, "parentId")
}
