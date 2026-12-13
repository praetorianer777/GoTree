package store

import (
	"errors"
	"strings"
	"testing"
)

func storyTitles(list []StoryRef) []string {
	out := []string{}
	for _, r := range list {
		out = append(out, r.Title)
	}
	return out
}

func TestStories(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	anna := mustPerson(t, s, a, "Anna", "Weber")
	paul := mustPerson(t, s, a, "Paul", "Weber")
	fam, err := s.CreateFamily(ctx, a, FamilyInput{Partner1ID: &paul.ID, Partner2ID: &anna.ID})
	if err != nil {
		t.Fatal(err)
	}
	birth, err := s.CreateEvent(ctx, a, EventInput{PersonID: &paul.ID, Type: "BIRT", Date: "1950"})
	if err != nil {
		t.Fatal(err)
	}

	_, err = s.CreateStory(ctx, a, StoryInput{Title: " ", Kind: "poem", Mood: "angry", Privacy: "secret",
		Links: []StoryLinkInput{{EntityType: "source", EntityID: 1}}})
	for _, f := range []string{"title", "kind", "mood", "privacy", "links"} {
		validationField(t, err, f)
	}
	_, err = s.CreateStory(ctx, a, StoryInput{Title: "x", Links: []StoryLinkInput{{EntityType: "person", EntityID: anna.ID}, {EntityType: "person", EntityID: anna.ID}}})
	validationField(t, err, "links")

	wedding, err := s.CreateStory(ctx, a, StoryInput{
		Title: "  The   wedding ", Text: "# Rain\n\nIt **rained** all day, and we danced anyway.", Date: "12 jun 1975",
		Kind: "memory", Mood: "positive", AuthorID: &anna.ID,
		Links: []StoryLinkInput{{EntityType: "family", EntityID: fam.ID}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if wedding.Title != "The wedding" || wedding.Date != "12 JUN 1975" || wedding.Privacy != StoryFamily || wedding.Author == nil ||
		len(wedding.Links) != 1 || len(wedding.Links[0].Persons) != 2 {
		t.Fatalf("story: %+v", wedding)
	}
	born, err := s.CreateStory(ctx, a, StoryInput{Title: "Born in a storm", Date: "abt 1950", Kind: "anecdote", Mood: "informative",
		Links: []StoryLinkInput{{EntityType: "event", EntityID: birth.ID}}})
	if err != nil {
		t.Fatal(err)
	}
	if l := born.Links[0]; l.EventType != "BIRT" || l.EventDate != "1950" || len(l.Persons) != 1 || l.Persons[0].ID != paul.ID {
		t.Errorf("event link: %+v", l)
	}
	if _, err := s.CreateStory(ctx, a, StoryInput{Title: "Undated diary", Kind: "diary", Text: "Nothing happened."}); err != nil {
		t.Fatal(err)
	}

	list := func(f StoryFilter) []string {
		t.Helper()
		l, err := s.ListStories(ctx, a, f)
		if err != nil {
			t.Fatal(err)
		}
		return storyTitles(l)
	}
	if got := strings.Join(list(StoryFilter{}), "|"); got != "Born in a storm|The wedding|Undated diary" {
		t.Errorf("by date, undated last: %s", got)
	}
	if got := list(StoryFilter{PersonID: paul.ID}); len(got) != 2 {
		t.Errorf("Paul's stories, through his family and his birth: %v", got)
	}
	if got := list(StoryFilter{PersonID: anna.ID}); len(got) != 1 || got[0] != "The wedding" {
		t.Errorf("Anna's stories: %v", got)
	}
	if got := list(StoryFilter{Query: "danced RAIN"}); len(got) != 1 {
		t.Errorf("every word must match: %v", got)
	}
	if got := list(StoryFilter{Query: "danced storm"}); len(got) != 0 {
		t.Errorf("not every word matches: %v", got)
	}
	if got := list(StoryFilter{Kind: "diary"}); len(got) != 1 || got[0] != "Undated diary" {
		t.Errorf("kind: %v", got)
	}
	if got := list(StoryFilter{Mood: "positive", Year: 1975}); len(got) != 1 {
		t.Errorf("mood and year: %v", got)
	}
	if got := list(StoryFilter{Year: 1976}); len(got) != 0 {
		t.Errorf("year: %v", got)
	}
	l, _ := s.ListStories(ctx, a, StoryFilter{Query: "wedding"})
	if l[0].Excerpt != "Rain It rained all day, and we danced anyway." || l[0].Author == nil {
		t.Errorf("excerpt: %+v", l[0])
	}

	// Deleting the family removes the link but keeps the story.
	if err := s.DeleteFamily(ctx, a, fam.ID); err != nil {
		t.Fatal(err)
	}
	wedding, _ = s.GetStory(ctx, a, wedding.ID)
	if len(wedding.Links) != 0 {
		t.Errorf("links after deleting the family: %+v", wedding.Links)
	}
	if err := s.DeleteStory(ctx, a, wedding.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetStory(ctx, a, wedding.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted: %v", err)
	}
}

func TestPrivateStories(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	viewer := a
	viewer.Role = RoleViewer
	st, err := s.CreateStory(ctx, a, StoryInput{Title: "Secret", Date: "5 MAR 2001", Privacy: StoryPrivate})
	if err != nil {
		t.Fatal(err)
	}
	m, _, err := s.CreateMedia(ctx, a, newMedia(1), &MediaLinkInput{EntityType: "story", EntityID: st.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetStory(ctx, viewer, st.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("a viewer reads a private story: %v", err)
	}
	if l, _ := s.ListStories(ctx, viewer, StoryFilter{}); len(l) != 0 {
		t.Errorf("a viewer lists a private story: %+v", l)
	}
	if _, err := s.GetMedia(ctx, viewer, m.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("a viewer opens the recording of a private story: %v", err)
	}
	if l, _ := s.ListMedia(ctx, viewer, "", 0, 100, 0); len(l) != 0 {
		t.Errorf("a viewer lists the recording of a private story: %+v", l)
	}
	if rep, _ := s.OnThisDay(ctx, viewer, 3, 5); len(rep.Stories) != 0 {
		t.Errorf("On this day shows a viewer a private story: %+v", rep.Stories)
	}
	if rep, _ := s.OnThisDay(ctx, a, 3, 5); len(rep.Stories) != 1 || rep.Stories[0].Year != 2001 {
		t.Errorf("On this day for an editor: %+v", rep.Stories)
	}
	if _, err := s.GetMedia(ctx, a, m.ID); err != nil {
		t.Errorf("an editor opens the recording: %v", err)
	}

	st.Privacy = StoryFamily
	if _, err := s.UpdateStory(ctx, a, st.ID, StoryInput{Title: st.Title, Date: st.Date, Privacy: StoryFamily}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetStory(ctx, viewer, st.ID); err != nil {
		t.Errorf("a viewer reads a family story: %v", err)
	}
	if l, _ := s.ListMedia(ctx, viewer, "story", st.ID, 100, 0); len(l) != 1 {
		t.Errorf("a viewer lists the recording of a family story: %+v", l)
	}
}

func TestShareStories(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	f := shareTree(t, s, a)
	mk := func(title, date, privacy string, persons ...Person) Story {
		t.Helper()
		in := StoryInput{Title: title, Date: date, Privacy: privacy}
		for _, p := range persons {
			in.Links = append(in.Links, StoryLinkInput{EntityType: "person", EntityID: p.ID})
		}
		st, err := s.CreateStory(ctx, a, in)
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	hans := mk("Hans at war", "3 FEB 1915", StoryFamily, f.hans)
	mk("Hans and Lisa", "3 FEB 1995", StoryFamily, f.hans, f.lisa)
	mk("Hans in private", "", StoryPrivate, f.hans)

	sh := shareFor(t, s, a, ShareLinkInput{Label: "x", Scope: ShareScopeTree, Privacy: SharePrivacyDeceased})
	list, err := s.ShareStories(ctx, sh, f.hans.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := storyTitles(list); len(got) != 1 || got[0] != "Hans at war" {
		t.Errorf("a deceased-only link shows only family stories about the deceased: %v", got)
	}
	if l, _ := s.ShareStories(ctx, sh, f.lisa.ID); len(l) != 0 {
		t.Errorf("stories of someone the link hides: %+v", l)
	}
	st, err := s.ShareStory(ctx, sh, hans.ID)
	if err != nil || st.CreatedAt != "" || st.Links[0].Persons[0].Portrait != nil {
		t.Errorf("shared story: %+v %v", st, err)
	}
	rep, _ := s.ShareOnThisDay(ctx, sh, 2, 3)
	if len(rep.Stories) != 1 || rep.Stories[0].ID != hans.ID {
		t.Errorf("share On this day: %+v", rep.Stories)
	}

	names := shareFor(t, s, a, ShareLinkInput{Label: "y", Scope: ShareScopeTree, Privacy: SharePrivacyLivingNames})
	if l, _ := s.ShareStories(ctx, names, f.hans.ID); len(l) != 1 {
		t.Errorf("names-only hides stories about the living: %+v", l)
	}
}

func TestStoryGEDCOMRoundTrip(t *testing.T) {
	for _, v7 := range []bool{false, true} {
		s := newStore(t)
		a := setup(t, s)
		anna := mustPerson(t, s, a, "Anna", "Weber")
		paul := mustPerson(t, s, a, "Paul", "Weber")
		for _, p := range []Person{anna, paul} {
			if _, err := s.CreateEvent(ctx, a, EventInput{PersonID: &p.ID, Type: "DEAT", Date: "1990"}); err != nil {
				t.Fatal(err)
			}
		}
		fam, err := s.CreateFamily(ctx, a, FamilyInput{Partner1ID: &paul.ID, Partner2ID: &anna.ID})
		if err != nil {
			t.Fatal(err)
		}
		marr, err := s.CreateEvent(ctx, a, EventInput{FamilyID: &fam.ID, Type: "MARR", Date: "12 JUN 1950"})
		if err != nil {
			t.Fatal(err)
		}
		place, err := s.CreatePlace(ctx, a, PlaceInput{Name: "Leipzig"})
		if err != nil {
			t.Fatal(err)
		}
		src := mustSource(t, s, a, "Diary of Anna")
		if _, err := s.CreateStory(ctx, a, StoryInput{
			Title: "The wedding", Text: "It rained.\n\nWe danced anyway.", Date: "12 JUN 1950", PlaceID: &place.ID,
			Kind: "diary", Mood: "positive", AuthorID: &anna.ID,
			Links: []StoryLinkInput{{EntityType: "event", EntityID: marr.ID}, {EntityType: "person", EntityID: paul.ID},
				{EntityType: "family", EntityID: fam.ID}},
			AddCitations: []NewCitation{{SourceID: src.ID, Page: "p. 4"}},
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.CreateStory(ctx, a, StoryInput{Title: "Kept to myself", Privacy: StoryPrivate}); err != nil {
			t.Fatal(err)
		}

		text := exportText(t, s, a, ExportOptions{Version7: v7})
		for _, want := range []string{"_STORY\n1 TITL The wedding", "1 TEXT It rained.\n2 CONT\n2 CONT We danced anyway.", "1 TYPE diary",
			"1 _MOOD positive", "1 _AUTH @I", "1 _PRIV private", "1 _STORY @T", "2 _STORY @T"} {
			if !strings.Contains(text, want) {
				t.Errorf("v7=%v: export lacks %q:\n%s", v7, want, text)
			}
		}
		if v7 && !strings.Contains(text, "2 TAG _STORY "+extensionDocs+"_story") {
			t.Error("GEDCOM 7 declares the extension")
		}

		s2, a2 := reimport(t, text)
		list, err := s2.ListStories(ctx, a2, StoryFilter{})
		if err != nil || len(list) != 2 {
			t.Fatalf("v7=%v: reimported: %+v %v", v7, list, err)
		}
		st, _ := s2.GetStory(ctx, a2, list[0].ID)
		if st.Title != "The wedding" || st.Text != "It rained.\n\nWe danced anyway." || st.Date != "12 JUN 1950" || st.Place == nil ||
			st.Kind != "diary" || st.Mood != "positive" || st.Author == nil || st.Author.GivenNames != "Anna" ||
			len(st.Citations) != 1 || st.Privacy != StoryFamily {
			t.Errorf("v7=%v: story: %+v", v7, st)
		}
		types := map[string]bool{}
		for _, l := range st.Links {
			types[l.EntityType] = true
		}
		if len(st.Links) != 3 || !types["event"] || !types["person"] || !types["family"] {
			t.Errorf("v7=%v: links: %+v", v7, st.Links)
		}
		if p, _ := s2.GetStory(ctx, a2, list[1].ID); p.Privacy != StoryPrivate {
			t.Errorf("v7=%v: private story: %+v", v7, p)
		}

		r, err := s.VerifyExport(ctx, a, v7, "test")
		if err != nil {
			t.Fatal(err)
		}
		if !r.OK {
			t.Errorf("v7=%v: verify: %+v %+v", v7, r.Rows, r.Dropped)
		}
	}
}

func TestStoryExportPrivacy(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	lisa := mustPerson(t, s, a, "Lisa", "Weber")
	if _, err := s.CreateStory(ctx, a, StoryInput{Title: "About Lisa", Links: []StoryLinkInput{{EntityType: "person", EntityID: lisa.ID}}}); err != nil {
		t.Fatal(err)
	}
	private, err := s.CreateStory(ctx, a, StoryInput{Title: "Private", Privacy: StoryPrivate})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.CreateMedia(ctx, a, newMedia(2), &MediaLinkInput{EntityType: "story", EntityID: private.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateStory(ctx, a, StoryInput{Title: "Unlinked"}); err != nil {
		t.Fatal(err)
	}

	text := exportText(t, s, a, ExportOptions{Privacy: PrivacyExcludeLiving, WithMedia: true})
	if strings.Contains(text, "About Lisa") || strings.Contains(text, "Private") || strings.Contains(text, "OBJE") ||
		!strings.Contains(text, "Unlinked") {
		t.Errorf("stories about the living and private stories are left out, with their media:\n%s", text)
	}
	viewer := a
	viewer.Role = RoleViewer
	if text := exportText(t, s, viewer, ExportOptions{}); strings.Contains(text, "Private") {
		t.Errorf("a viewer exports a private story:\n%s", text)
	}
}

func TestStoryExternalIDs(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	other := otherTree(t, s)

	for _, bad := range []string{strings.Repeat("x", MaxExternalIDLength+1), " lead", "trail ", "tab\there", "\xff"} {
		_, err := s.CreateStory(ctx, a, StoryInput{Title: "x", ExternalID: ptr(bad)})
		validationField(t, err, "externalId")
		_, _, err = s.PutStoryByExternalID(ctx, a, bad, StoryInput{Title: "x"})
		validationField(t, err, "externalId")
	}
	if _, err := s.CreateStory(ctx, a, StoryInput{Title: "max", ExternalID: ptr(strings.Repeat("ü", MaxExternalIDLength))}); err != nil {
		t.Errorf("an id of %d characters: %v", MaxExternalIDLength, err)
	}
	none, err := s.CreateStory(ctx, a, StoryInput{Title: "No id", ExternalID: ptr("")})
	if err != nil || none.ExternalID != nil {
		t.Fatalf("empty external id: %+v %v", none.ExternalID, err)
	}

	first, created, err := s.PutStoryByExternalID(ctx, a, "diary/2026-12-13 #1", StoryInput{Title: "First", Text: "One"})
	if err != nil || !created || first.ExternalID == nil || *first.ExternalID != "diary/2026-12-13 #1" {
		t.Fatalf("put creates: %+v %v %v", first, created, err)
	}
	again, created, err := s.PutStoryByExternalID(ctx, a, "diary/2026-12-13 #1", StoryInput{Title: "First", Text: "One"})
	if err != nil || created || again.ID != first.ID {
		t.Fatalf("put again: %+v %v %v", again, created, err)
	}
	replaced, created, err := s.PutStoryByExternalID(ctx, a, "diary/2026-12-13 #1", StoryInput{Title: "Replaced", Kind: "diary"})
	if err != nil || created || replaced.ID != first.ID || replaced.Title != "Replaced" || replaced.Text != "" || replaced.Kind != "diary" {
		t.Fatalf("put replaces: %+v %v %v", replaced, created, err)
	}
	_, _, err = s.PutStoryByExternalID(ctx, a, "diary/2026-12-13 #1", StoryInput{Title: "x", ExternalID: ptr("other")})
	validationField(t, err, "externalId")

	_, err = s.CreateStory(ctx, a, StoryInput{Title: "Duplicate", ExternalID: ptr("diary/2026-12-13 #1")})
	var taken *ExternalIDTakenError
	if !errors.As(err, &taken) || taken.StoryID != first.ID {
		t.Fatalf("duplicate create: %v", err)
	}
	_, err = s.UpdateStory(ctx, a, none.ID, StoryInput{Title: "No id", ExternalID: ptr("diary/2026-12-13 #1")})
	if !errors.As(err, &taken) || taken.StoryID != first.ID {
		t.Fatalf("update to a taken id: %v", err)
	}

	kept, err := s.UpdateStory(ctx, a, first.ID, StoryInput{Title: "Edited in the browser"})
	if err != nil || kept.ExternalID == nil || *kept.ExternalID != "diary/2026-12-13 #1" {
		t.Fatalf("an update without externalId keeps it: %+v %v", kept.ExternalID, err)
	}

	elsewhere, created, err := s.PutStoryByExternalID(ctx, other, "diary/2026-12-13 #1", StoryInput{Title: "Other tree"})
	if err != nil || !created || elsewhere.ID == first.ID {
		t.Fatalf("the same id in another tree: %+v %v %v", elsewhere, created, err)
	}
	if got, err := s.GetStoryByExternalID(ctx, a, "diary/2026-12-13 #1"); err != nil || got.ID != first.ID {
		t.Errorf("lookup: %+v %v", got, err)
	}
	if got, err := s.GetStoryByExternalID(ctx, other, "diary/2026-12-13 #1"); err != nil || got.ID != elsewhere.ID {
		t.Errorf("lookup in the other tree: %+v %v", got, err)
	}
	list, err := s.ListStories(ctx, a, StoryFilter{ExternalID: "diary/2026-12-13 #1"})
	if err != nil || len(list) != 1 || list[0].ID != first.ID || list[0].ExternalID == nil {
		t.Errorf("list by external id: %+v %v", list, err)
	}

	cleared, err := s.UpdateStory(ctx, a, first.ID, StoryInput{Title: "Cleared", ExternalID: ptr("")})
	if err != nil || cleared.ExternalID != nil {
		t.Fatalf("clearing: %+v %v", cleared.ExternalID, err)
	}
	if _, err := s.GetStoryByExternalID(ctx, a, "diary/2026-12-13 #1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("lookup after clearing: %v", err)
	}

	private, _, err := s.PutStoryByExternalID(ctx, a, "secret", StoryInput{Title: "Private", Privacy: StoryPrivate})
	if err != nil {
		t.Fatal(err)
	}
	viewer := a
	viewer.Role = RoleViewer
	if _, err := s.GetStoryByExternalID(ctx, viewer, "secret"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a viewer finds a private story by its external id: %v", err)
	}
	if err := s.DeleteStoryByExternalID(ctx, other, "secret"); !errors.Is(err, ErrNotFound) {
		t.Errorf("delete from another tree: %v", err)
	}
	if err := s.DeleteStoryByExternalID(ctx, a, "secret"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetStory(ctx, a, private.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("after delete: %v", err)
	}
	if _, created, err := s.PutStoryByExternalID(ctx, a, "secret", StoryInput{Title: "Sent again"}); err != nil || !created {
		t.Errorf("an id is free again after delete: %v %v", created, err)
	}
}
