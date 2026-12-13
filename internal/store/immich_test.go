package store

import (
	"errors"
	"strings"
	"testing"
)

func TestImmichConfig(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	if _, err := s.ImmichConfig(ctx, a); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unset: %v", err)
	}
	_, err := s.SetImmichConfig(ctx, a, "http://immich:2283", "")
	validationField(t, err, "apiKey")

	c, err := s.SetImmichConfig(ctx, a, "http://immich:2283", "  secret-abcd1234\n")
	if err != nil || c.APIKey != "secret-abcd1234" || c.KeyHint() != "1234" {
		t.Fatalf("set: %+v %v", c, err)
	}
	// Same address, no key: the stored key stays.
	if c, err = s.SetImmichConfig(ctx, a, "http://immich:2283", ""); err != nil || c.APIKey != "secret-abcd1234" {
		t.Errorf("keep key: %+v %v", c, err)
	}
	// A new address needs the key again.
	_, err = s.SetImmichConfig(ctx, a, "http://evil.example", "")
	validationField(t, err, "apiKey")

	var logged string
	if err := s.DB.QueryRow(`SELECT group_concat(coalesce(before_json, '') || coalesce(after_json, '')) FROM change_log WHERE entity_type = 'immich_settings'`).Scan(&logged); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(logged, "secret") || !strings.Contains(logged, `"keyHint":"1234"`) {
		t.Errorf("the change log holds %s", logged)
	}

	b := otherTree(t, s)
	if _, err := s.ImmichConfig(ctx, b); !errors.Is(err, ErrNotFound) {
		t.Errorf("settings leak across trees: %v", err)
	}
	if err := s.DeleteImmichConfig(ctx, a); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ImmichConfig(ctx, a); !errors.Is(err, ErrNotFound) {
		t.Errorf("after delete: %v", err)
	}
}

func TestImmichLinks(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	anna := mustPerson(t, s, a, "Anna", "Müller")
	karl := mustPerson(t, s, a, "Karl", "Müller")

	l, err := s.LinkImmich(ctx, a, anna.ID, "imm-anna", "Anna Müller")
	if err != nil || l.ImmichPersonID != "imm-anna" {
		t.Fatalf("link: %+v %v", l, err)
	}
	if _, err := s.LinkImmich(ctx, a, karl.ID, "imm-anna", "Anna Müller"); !errors.Is(err, ErrImmichTaken) {
		t.Errorf("same Immich person twice: %v", err)
	}
	// Relinking replaces the person's link.
	if l, err = s.LinkImmich(ctx, a, anna.ID, "imm-anna2", "Anna M."); err != nil || l.ImmichName != "Anna M." {
		t.Errorf("relink: %+v %v", l, err)
	}
	if _, err := s.LinkImmich(ctx, a, karl.ID, "imm-anna", "Anna Müller"); err != nil {
		t.Errorf("the old id is free again: %v", err)
	}
	links, _ := s.ImmichLinks(ctx, a)
	if len(links) != 2 || links["imm-anna2"] != anna.ID || links["imm-anna"] != karl.ID {
		t.Errorf("links: %v", links)
	}
	// Another tree may link the same Immich person.
	b := otherTree(t, s)
	other := mustPerson(t, s, b, "Anna", "Müller")
	if _, err := s.LinkImmich(ctx, b, other.ID, "imm-anna", ""); err != nil {
		t.Errorf("other tree: %v", err)
	}
	if _, err := s.LinkImmich(ctx, b, anna.ID, "imm-x", ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("person of another tree: %v", err)
	}
	if err := s.UnlinkImmich(ctx, a, karl.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ImmichLink(ctx, a, karl.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("after unlink: %v", err)
	}
	if err := s.UnlinkImmich(ctx, a, karl.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("unlink twice: %v", err)
	}
	var n int
	_ = s.DB.QueryRow(`SELECT count(*) FROM change_log WHERE entity_type = 'person_immich' AND tree_id = ?`, a.TreeID).Scan(&n)
	if n != 4 {
		t.Errorf("%d change log entries, want 4", n)
	}
	if err := s.DeletePerson(ctx, a, anna.ID); err != nil {
		t.Fatal(err)
	}
	if links, _ := s.ImmichLinks(ctx, a); len(links) != 0 {
		t.Errorf("links of a deleted person: %v", links)
	}
}

func TestImportImmichMedia(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	a.TokenName = "photo script"
	anna := mustPerson(t, s, a, "Anna", "Müller")
	karl := mustPerson(t, s, a, "Karl", "Müller")
	faces := []ImmichFace{
		{PersonID: anna.ID, Name: "Anna Müller", X: 0.1, Y: 0.1, W: 0.2, H: 0.3},
		{PersonID: karl.ID, Name: "Karl Müller", X: 0.5, Y: 0.2, W: 0.2, H: 0.3},
		{Name: "Unlinked", X: 0.8, Y: 0.1, W: 0.1, H: 0.1},
		{PersonID: karl.ID, X: 0.9, Y: 0.9, W: 0.5, H: 0.5},
	}
	m, created, err := s.ImportImmichMedia(ctx, a, newMedia(0), "asset-1", anna.ID, faces)
	if err != nil || !created {
		t.Fatalf("import: %v %v", created, err)
	}
	if len(m.Regions) != 3 {
		t.Fatalf("regions: %+v", m.Regions)
	}
	for _, r := range m.Regions {
		if r.Source != "immich" {
			t.Errorf("region source %q", r.Source)
		}
	}
	if m.Regions[0].Person == nil || m.Regions[0].Person.ID != anna.ID || m.Regions[1].Person == nil || m.Regions[1].Person.ID != karl.ID || m.Regions[2].Person != nil {
		t.Errorf("region people: %+v", m.Regions)
	}
	if len(m.Links) != 2 {
		t.Errorf("both tagged people get the photo: %+v", m.Links)
	}
	imported, _ := s.ImportedImmichAssets(ctx, a, []string{"asset-1", "asset-2"})
	if len(imported) != 1 || imported["asset-1"] != m.ID {
		t.Errorf("imported: %v", imported)
	}

	// Importing again, from Karl's page, reuses the medium without new tags.
	again, created, err := s.ImportImmichMedia(ctx, a, newMedia(0), "asset-1", karl.ID, faces)
	if err != nil || created || again.ID != m.ID || len(again.Regions) != 3 {
		t.Errorf("again: %v %v %+v", created, err, again.Regions)
	}
	// A file uploaded before is found by its hash and gets the faces.
	up, _, err := s.CreateMedia(ctx, a, newMedia(1), nil)
	if err != nil {
		t.Fatal(err)
	}
	same, created, err := s.ImportImmichMedia(ctx, a, newMedia(1), "asset-2", karl.ID, faces[:1])
	if err != nil || created || same.ID != up.ID {
		t.Fatalf("dedup by hash: %v %v", created, err)
	}
	if len(same.Regions) != 2 || same.Regions[1].Source != "immich" && same.Regions[0].Source != "immich" {
		t.Errorf("uploaded file regions: %+v", same.Regions)
	}
	region, err := s.ImmichFaceRegion(ctx, a, m.ID, karl.ID)
	if err != nil || region != m.Regions[1].ID {
		t.Errorf("face region: %d %v", region, err)
	}

	var token string
	if err := s.DB.QueryRow(`SELECT token_name FROM change_log WHERE entity_type = 'media' AND entity_id = ? AND action = 'create'`, m.ID).Scan(&token); err != nil || token != "photo script" {
		t.Errorf("change log token: %q %v", token, err)
	}
	if _, _, err := s.ImportImmichMedia(ctx, a, newMedia(2), "asset-3", 999, nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown person: %v", err)
	}
}

func TestRankImmichPeople(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	anna := mustPerson(t, s, a, "Anna", "Maier")
	if _, err := s.CreateEvent(ctx, a, EventInput{PersonID: &anna.ID, Type: "BIRT", Date: "12 MAR 1950"}); err != nil {
		t.Fatal(err)
	}
	karl := mustPerson(t, s, a, "Karl", "Maier")
	if _, err := s.LinkImmich(ctx, a, karl.ID, "id-karl", "Karl"); err != nil {
		t.Fatal(err)
	}
	got, err := s.RankImmichPeople(ctx, a, anna.ID, []ImmichPerson{
		{ID: "id-none"},
		{ID: "id-karl", Name: "Karl Maier"},
		{ID: "id-other", Name: "Anna Meyer", BirthDate: "1950-03-12"},
		{ID: "id-anna", Name: "Anna Maier", BirthDate: "1950-03-12"},
		{ID: "id-far", Name: "Otto Schulz"},
	})
	if err != nil {
		t.Fatal(err)
	}
	order := []string{}
	for _, c := range got {
		order = append(order, c.ID)
	}
	if strings.Join(order, ",") != "id-anna,id-other,id-karl,id-far,id-none" {
		t.Errorf("order %v (%+v)", order, got)
	}
	if got[0].Score < ImmichSuggestMin || got[1].Score < ImmichSuggestMin || got[3].Score >= ImmichSuggestMin {
		t.Errorf("scores %+v", got)
	}
	if got[2].LinkedTo == nil || got[2].LinkedTo.ID != karl.ID {
		t.Errorf("linked: %+v", got[2])
	}
}
