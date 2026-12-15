package store

import (
	"fmt"
	"slices"
	"testing"
)

func TestChecks(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	mother := mustPerson(t, s, a, "Anna", "Weber")
	if _, err := s.CreateEvent(ctx, a, EventInput{PersonID: &mother.ID, Type: "BIRT", Date: "1800"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateEvent(ctx, a, EventInput{PersonID: &mother.ID, Type: "DEAT", Date: "1790"}); err != nil {
		t.Fatal(err)
	}
	disproven, err := s.CreateEvent(ctx, a, EventInput{PersonID: &mother.ID, Type: "RESI", Date: "1700", Status: StatusDisproven, StatusReason: "other Anna"})
	if err != nil {
		t.Fatal(err)
	}
	child, err := s.AddRelative(ctx, a, mother.ID, RelativeInput{Relation: RelationChild, Person: &PersonInput{GivenNames: "Paul"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateEvent(ctx, a, EventInput{PersonID: &child.Person.ID, Type: "BIRT", Date: "1805"}); err != nil {
		t.Fatal(err)
	}
	other := mustPerson(t, s, a, "Otto", "")
	if _, err := s.CreateEvent(ctx, a, EventInput{PersonID: &other.ID, Type: "OCCU", Date: "sometime"}); err != nil {
		t.Fatal(err)
	}

	rep, err := s.Checks(ctx, a, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int64{}
	for _, f := range rep.Findings {
		got[f.Rule] = f.PersonID
		if f.EventID == disproven.ID {
			t.Error("disproven events are not checked")
		}
	}
	if got["birth_after_death"] != mother.ID || got["parent_too_young"] != child.Person.ID || got["invalid_date"] != other.ID {
		t.Errorf("findings: %+v", rep.Findings)
	}
	if rep.Persons[mother.ID].GivenNames != "Anna" {
		t.Errorf("persons: %+v", rep.Persons)
	}

	mine, err := s.Checks(ctx, a, other.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(mine.Findings) != 1 || mine.Findings[0].Rule != "invalid_date" {
		t.Errorf("filtered: %+v", mine.Findings)
	}
	if _, err := s.Checks(ctx, a, 9999); err != ErrNotFound {
		t.Errorf("unknown person: %v", err)
	}
}

func TestNormalizeDates(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	p := mustPerson(t, s, a, "Anna", "Weber")
	mk := func(date string) Event {
		e, err := s.CreateEvent(ctx, a, EventInput{PersonID: &p.ID, Type: "RESI", Date: date})
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	german := mk("12.3.1850")
	loose := mk("March 12, 1851")
	mk("ABT 1852")
	mk("whenever")
	edited := mk("abt 1853")

	prop, err := s.ProposeDates(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	if len(prop.Items) != 3 || prop.Unreadable != 1 {
		t.Fatalf("proposals: %+v", prop)
	}
	byID := map[int64]DateProposal{}
	for _, it := range prop.Items {
		byID[it.EventID] = it
	}
	if g := byID[german.ID]; g.Proposed != "12 MAR 1850" || !g.WasValid || g.PersonIDs[0] != p.ID {
		t.Errorf("german: %+v", g)
	}
	if l := byID[loose.ID]; l.Proposed != "12 MAR 1851" || l.WasValid {
		t.Errorf("loose: %+v", l)
	}
	if prop.Persons[p.ID].Surname != "Weber" {
		t.Errorf("persons: %+v", prop.Persons)
	}

	if _, err := s.UpdateEvent(ctx, a, edited.ID, EventInput{PersonID: &p.ID, Type: "RESI", Date: "1853"}); err != nil {
		t.Fatal(err)
	}
	res, err := s.ApplyDates(ctx, a, []DateChange{
		{EventID: german.ID, Raw: "12.3.1850", Date: "12 MAR 1850"},
		{EventID: loose.ID, Raw: "March 12, 1851", Date: "12 MAR 1851"},
		{EventID: edited.ID, Raw: "abt 1853", Date: "ABT 1853"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Updated != 2 || res.Skipped != 1 {
		t.Errorf("result: %+v", res)
	}
	e, _ := s.GetEvent(ctx, a, loose.ID)
	if e.Date.Raw != "12 MAR 1851" || !e.Date.Valid || e.Date.SortKey == nil || *e.Date.SortKey != 18510312 {
		t.Errorf("loose after: %+v", e.Date)
	}
	var logged int
	_ = s.DB.QueryRow(`SELECT count(*) FROM change_log WHERE entity_type = 'event' AND action = 'update' AND after_json = '{"date":"12 MAR 1850"}'`).Scan(&logged)
	if logged != 1 {
		t.Error("the change is logged")
	}

	if _, err := s.ApplyDates(ctx, a, []DateChange{{EventID: german.ID, Raw: "12 MAR 1850", Date: "12.3.1850"}}); err == nil {
		t.Error("non-canonical target accepted")
	}
}

func TestRelationship(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	anna := mustPerson(t, s, a, "Anna", "Weber")
	sib, err := s.AddRelative(ctx, a, anna.ID, RelativeInput{Relation: RelationSibling, Person: &PersonInput{GivenNames: "Berta"}})
	if err != nil {
		t.Fatal(err)
	}
	niece, err := s.AddRelative(ctx, a, sib.Person.ID, RelativeInput{Relation: RelationChild, Person: &PersonInput{GivenNames: "Clara"}})
	if err != nil {
		t.Fatal(err)
	}
	// The sibling was added without parents; their placeholder family is
	// the unknown common ancestor, with a negative id in the path.
	rep, err := s.Relationship(ctx, a, anna.ID, niece.Person.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Kind != "blood" || rep.Kinship.Up != 1 || rep.Kinship.Down != 2 || len(rep.Kinship.Path) != 4 || rep.Kinship.Path[1] >= 0 {
		t.Errorf("niece: %+v %+v", rep, rep.Kinship)
	}
	if rep.Persons[niece.Person.ID].GivenNames != "Clara" {
		t.Errorf("persons: %+v", rep.Persons)
	}
	if _, err := s.Relationship(ctx, a, anna.ID, 9999); err != ErrNotFound {
		t.Errorf("unknown person: %v", err)
	}
}

func gapKinds(rep MissingReport, id int64) []string {
	for _, it := range rep.Items {
		if it.PersonID == id {
			var out []string
			for _, g := range it.Gaps {
				out = append(out, g.Kind)
			}
			return out
		}
	}
	return nil
}

func TestMissingInfo(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	event := func(p Person, in EventInput) Event {
		t.Helper()
		in.PersonID = &p.ID
		e, err := s.CreateEvent(ctx, a, in)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	person := func(in PersonInput) Person {
		t.Helper()
		p, err := s.CreatePerson(ctx, a, in)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	place, err := s.CreatePlace(ctx, a, PlaceInput{Name: "Lübeck"})
	if err != nil {
		t.Fatal(err)
	}
	src, err := s.CreateSource(ctx, a, SourceInput{Title: "Kirchenbuch"})
	if err != nil {
		t.Fatal(err)
	}

	// Complete: sex, sourced and placed birth, parents, death, photo.
	full := person(PersonInput{GivenNames: "Anna", Surname: "Zander", Sex: "F"})
	birth := event(full, EventInput{Type: "BIRT", Date: "1850", PlaceID: &place.ID})
	if _, err := s.CreateCitation(ctx, a, CitationInput{SourceID: src.ID, Links: []LinkInput{{EntityType: "event", EntityID: birth.ID}}}); err != nil {
		t.Fatal(err)
	}
	event(full, EventInput{Type: "BURI"})
	if _, err := s.AddRelative(ctx, a, full.ID, RelativeInput{Relation: RelationParent, Person: &PersonInput{GivenNames: "Otto", Surname: "Zander", Sex: "M"}}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.CreateMedia(ctx, a, newMedia(0), &MediaLinkInput{EntityType: "person", EntityID: full.ID}); err != nil {
		t.Fatal(err)
	}

	// Nothing known: living by the heuristic, so no death is asked for.
	empty := person(PersonInput{GivenNames: "Bea", Surname: "Adler"})
	// An undated, unsourced baptism without a place; old enough to be dead
	// only when marked so.
	baptised := person(PersonInput{GivenNames: "Carl", Surname: "Adler", Sex: "M", IsLiving: ptr(false)})
	event(baptised, EventInput{Type: "CHR", PlaceID: nil})
	// A disproven birth does not count; born 1800 by the remaining one, so
	// not living.
	old := person(PersonInput{GivenNames: "Dora", Surname: "Adler", Sex: "F"})
	event(old, EventInput{Type: "BIRT", Date: "1700", PlaceID: &place.ID, Status: StatusDisproven, StatusReason: "other Dora"})
	event(old, EventInput{Type: "BAPM", Date: "1800"})
	// Stated living wins over an old birth.
	stated := person(PersonInput{GivenNames: "Emil", Surname: "Adler", Sex: "M", IsLiving: ptr(true)})
	event(stated, EventInput{Type: "BIRT", Date: "1800"})
	// A family without partners records no parents.
	orphan := person(PersonInput{GivenNames: "Fritz", Surname: "Adler", Sex: "M"})
	fam, err := s.CreateFamily(ctx, a, FamilyInput{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetChild(ctx, a, fam.ID, orphan.ID, ChildInput{}); err != nil {
		t.Fatal(err)
	}
	// A face tag counts as a photo.
	tagged := person(PersonInput{GivenNames: "Greta", Surname: "Adler", Sex: "F"})
	m, _, err := s.CreateMedia(ctx, a, newMedia(1), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddRegion(ctx, a, m.ID, RegionInput{PersonID: &tagged.ID, X: 0.1, Y: 0.1, W: 0.2, H: 0.2}); err != nil {
		t.Fatal(err)
	}
	// A document is not a photo.
	documented := person(PersonInput{GivenNames: "Hans", Surname: "Adler", Sex: "M"})
	doc := newMedia(2)
	doc.Mime, doc.Kind, doc.Regions = "application/pdf", "document", nil
	if _, _, err := s.CreateMedia(ctx, a, doc, &MediaLinkInput{EntityType: "person", EntityID: documented.ID}); err != nil {
		t.Fatal(err)
	}
	other := otherTree(t, s)
	mustPerson(t, s, other, "Ida", "Elsewhere")

	rep, err := s.MissingInfo(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	want := map[int64][]string{
		empty.ID:      {GapSex, GapBirthDate, GapBirthplace, GapParents, GapPhoto},
		baptised.ID:   {GapBirthDate, GapBirthplace, GapParents, GapDeath, GapBirthSource, GapPhoto},
		old.ID:        {GapBirthplace, GapParents, GapDeath, GapBirthSource, GapPhoto},
		stated.ID:     {GapBirthplace, GapParents, GapBirthSource, GapPhoto},
		orphan.ID:     {GapBirthDate, GapBirthplace, GapParents, GapPhoto},
		tagged.ID:     {GapBirthDate, GapBirthplace, GapParents},
		documented.ID: {GapBirthDate, GapBirthplace, GapParents, GapPhoto},
	}
	for id, kinds := range want {
		if got := gapKinds(rep, id); !slices.Equal(got, kinds) {
			t.Errorf("person %d (%s): gaps %v, want %v", id, rep.Persons[id].GivenNames, got, kinds)
		}
	}
	if gapKinds(rep, full.ID) != nil {
		t.Errorf("Anna lacks nothing: %v", gapKinds(rep, full.ID))
	}
	var names []string
	for _, it := range rep.Items {
		names = append(names, rep.Persons[it.PersonID].GivenNames)
	}
	if !slices.Equal(names, []string{"Bea", "Carl", "Dora", "Emil", "Fritz", "Greta", "Hans", "Otto"}) {
		t.Errorf("order: %v", names)
	}
	wantCounts := map[string]int{GapSex: 1, GapBirthDate: 6, GapBirthplace: 8, GapParents: 8, GapDeath: 2, GapBirthSource: 3, GapPhoto: 7}
	for k, n := range wantCounts {
		if rep.Counts[k] != n {
			t.Errorf("count %s = %d, want %d", k, rep.Counts[k], n)
		}
	}
	if len(rep.Counts) != len(GapKinds) {
		t.Errorf("every kind has a count: %v", rep.Counts)
	}

	origins := map[string]string{}
	for _, it := range rep.Items {
		if it.PersonID != baptised.ID {
			continue
		}
		for _, g := range it.Gaps {
			origins[g.Kind] = g.Origin
		}
	}
	id := func(k string) string { return fmt.Sprintf("%s:%d", k, baptised.ID) }
	if origins[GapBirthDate] != id("missing:missing_birth") || origins[GapDeath] != id("missing:missing_death") ||
		origins[GapBirthSource] != id("missing:birth_unsourced") || origins[GapBirthplace] != id("missing:missing_birthplace") ||
		origins[GapParents] != id("missing:missing_parents") || origins[GapPhoto] != "" {
		t.Errorf("origins: %v", origins)
	}

	// A gap made into a task shows the task, and the person page no
	// longer suggests it; the same origin cannot become a second task.
	task, err := s.CreateTask(ctx, a, ResearchTaskInput{Title: "Find the death", Origin: origins[GapDeath]})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateTask(ctx, a, ResearchTaskInput{Title: "Again", Origin: origins[GapDeath]}); err == nil {
		t.Error("a gap became two tasks")
	}
	if _, err := s.CreateTask(ctx, a, ResearchTaskInput{Title: "Parents", Origin: origins[GapParents]}); err != nil {
		t.Errorf("a new gap kind is a valid origin: %v", err)
	}
	rep, err = s.MissingInfo(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	if rep.TaskIDs[origins[GapDeath]] != task.ID {
		t.Errorf("task ids: %v", rep.TaskIDs)
	}
	sugg, err := s.Suggestions(ctx, a, baptised.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, sg := range sugg.Suggestions {
		if sg.Origin == origins[GapDeath] {
			t.Error("the person page still suggests the death")
		}
	}

	// Of another tree, nothing.
	rep, err = s.MissingInfo(ctx, other)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Items) != 1 || rep.Persons[rep.Items[0].PersonID].GivenNames != "Ida" {
		t.Errorf("other tree: %+v", rep)
	}
}

// Photos only private stories show count only for those who may see
// them, as everywhere media are listed.
func TestMissingInfoPrivatePhotos(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	p, err := s.CreatePerson(ctx, a, PersonInput{GivenNames: "Anna", Sex: "F"})
	if err != nil {
		t.Fatal(err)
	}
	st, err := s.CreateStory(ctx, a, StoryInput{Title: "Diary", Privacy: StoryPrivate})
	if err != nil {
		t.Fatal(err)
	}
	m, _, err := s.CreateMedia(ctx, a, newMedia(0), &MediaLinkInput{EntityType: "story", EntityID: st.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddRegion(ctx, a, m.ID, RegionInput{PersonID: &p.ID, X: 0.1, Y: 0.1, W: 0.2, H: 0.2}); err != nil {
		t.Fatal(err)
	}
	hasPhotoGap := func(a Actor) bool {
		t.Helper()
		rep, err := s.MissingInfo(ctx, a)
		if err != nil {
			t.Fatal(err)
		}
		return slices.Contains(gapKinds(rep, p.ID), GapPhoto)
	}
	if hasPhotoGap(a) {
		t.Error("the owner sees the photo of the private story")
	}
	viewer := a
	viewer.Role = RoleViewer
	if !hasPhotoGap(viewer) {
		t.Error("a viewer counts a photo they cannot see")
	}
	token := a
	token.Token = &TokenLimits{ID: 999}
	if !hasPhotoGap(token) {
		t.Error("a token without the private flag counts a photo it cannot see")
	}
	token.Token = &TokenLimits{ID: 999, Private: true}
	if hasPhotoGap(token) {
		t.Error("a token with the private flag sees the photo")
	}
}

// A token without the private flag is refused by the API; should one get
// here, living people come without their dates, as in every PersonRef.
func TestMissingInfoHidesLivingDates(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	p, err := s.CreatePerson(ctx, a, PersonInput{GivenNames: "Anna"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateEvent(ctx, a, EventInput{PersonID: &p.ID, Type: "BIRT", Date: "1990"}); err != nil {
		t.Fatal(err)
	}
	token := a
	token.Token = &TokenLimits{ID: 999}
	rep, err := s.MissingInfo(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	if ref := rep.Persons[p.ID]; ref.GivenNames != "Anna" || ref.BirthDate != "" || !ref.Living {
		t.Errorf("living person for a token: %+v", ref)
	}
	if slices.Contains(gapKinds(rep, p.ID), GapDeath) {
		t.Error("no death is asked of the living")
	}
}
