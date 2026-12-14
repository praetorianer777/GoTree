package store

import (
	"errors"
	"slices"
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

func TestAddImmichMediaCopies(t *testing.T) {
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
	m, created, err := s.AddImmichMedia(ctx, a, newMedia(0), "asset-1", anna.ID, faces)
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
	inTree, _ := s.ImmichAssetsInTree(ctx, a, []string{"asset-1", "asset-2"})
	if len(inTree) != 1 || inTree["asset-1"] != (ImmichAssetMedia{MediaID: m.ID}) || m.Linked() {
		t.Errorf("in tree: %v", inTree)
	}

	// Importing again, from Karl's page, reuses the medium without new tags.
	again, created, err := s.AddImmichMedia(ctx, a, newMedia(0), "asset-1", karl.ID, faces)
	if err != nil || created || again.ID != m.ID || len(again.Regions) != 3 {
		t.Errorf("again: %v %v %+v", created, err, again.Regions)
	}
	// A file uploaded before is found by its hash and gets the faces.
	up, _, err := s.CreateMedia(ctx, a, newMedia(1), nil)
	if err != nil {
		t.Fatal(err)
	}
	same, created, err := s.AddImmichMedia(ctx, a, newMedia(1), "asset-2", karl.ID, faces[:1])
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
	if _, _, err := s.AddImmichMedia(ctx, a, newMedia(2), "asset-3", 999, nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown person: %v", err)
	}
}

func TestLinkImmichMediaWithoutAFile(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	anna := mustPerson(t, s, a, "Anna", "Müller")
	karl := mustPerson(t, s, a, "Karl", "Müller")
	w, h := 400, 300
	link := NewMedia{Mime: "image/jpeg", Kind: "image", Size: 1234, OriginalName: "beach.heic", Width: &w, Height: &h, Orientation: 1, TakenAt: "2001-07-14 12:00:00"}
	faces := []ImmichFace{{PersonID: anna.ID, X: 0.1, Y: 0.1, W: 0.2, H: 0.3}}
	m, created, err := s.AddImmichMedia(ctx, a, link, "asset-1", anna.ID, faces)
	if err != nil || !created || !m.Linked() || m.ImmichAssetID == nil || *m.ImmichAssetID != "asset-1" {
		t.Fatalf("link: %+v %v %v", m, created, err)
	}
	if m.SHA256 != immichLinkKey(a.TreeID, "asset-1") || m.OriginalName != "beach.heic" || m.Title != "beach" || len(m.Regions) != 1 {
		t.Errorf("linked medium: %+v", m)
	}
	list, _ := s.ListMedia(ctx, a, "person", anna.ID, 10, 0)
	if len(list) != 1 || list[0].Storage != StorageImmich {
		t.Errorf("list: %+v", list)
	}
	// Linking again from Karl's page, once he is linked too, finds the same
	// medium and tags only his face.
	withKarl := append([]ImmichFace{{PersonID: karl.ID, X: 0.5, Y: 0.2, W: 0.2, H: 0.3}}, faces...)
	again, created, err := s.AddImmichMedia(ctx, a, link, "asset-1", karl.ID, withKarl)
	if err != nil || created || again.ID != m.ID || len(again.Links) != 2 || len(again.Regions) != 2 {
		t.Errorf("again: %+v %v %v", again, created, err)
	}

	// A face crop kept for the portrait.
	crop := strings.Repeat("c", 64)
	if unused, err := s.SetRegionCrop(ctx, a, m.ID, m.Regions[0].ID, crop); err != nil || len(unused) != 0 {
		t.Fatalf("crop: %v %v", unused, err)
	}
	if r, _ := s.Region(ctx, a, m.ID, m.Regions[0].ID); r.CropSHA256 != crop {
		t.Errorf("region crop: %+v", r)
	}

	// Copying turns the link into a stored file, keeping id, tags and links.
	copied, created, err := s.AddImmichMedia(ctx, a, newMedia(5), "asset-1", anna.ID, faces)
	if err != nil || created || copied.ID != m.ID || copied.Linked() || copied.SHA256 != newMedia(5).SHA256 || len(copied.Regions) != 2 || len(copied.Links) != 2 {
		t.Fatalf("copy: %+v %v %v", copied, created, err)
	}
	if _, _, err := s.CopyLinkedMedia(ctx, a, m.ID, newMedia(6)); err == nil {
		t.Error("a copy was copied again")
	}

	// A second linked photo cannot become a copy of a file the tree has.
	other, _, err := s.AddImmichMedia(ctx, a, link, "asset-2", anna.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.CopyLinkedMedia(ctx, a, other.ID, newMedia(5)); !errors.Is(err, ErrSameFileInTree) {
		t.Errorf("same file: %v", err)
	}
	if _, err := s.SetRegionCrop(ctx, a, other.ID, 0, crop); !errors.Is(err, ErrNotFound) {
		t.Errorf("crop of a missing region: %v", err)
	}
	conv, unused, err := s.CopyLinkedMedia(ctx, a, other.ID, newMedia(7))
	if err != nil || conv.Linked() || !slices.Equal(unused, []string{other.SHA256}) {
		t.Errorf("convert: %+v %q %v", conv, unused, err)
	}
	if r, _ := s.Region(ctx, a, m.ID, m.Regions[0].ID); r.CropSHA256 != "" {
		t.Errorf("a copy keeps the face crop of its link: %+v", r)
	}

	// Deleting a linked photo frees its key (thumbnails) and its face crop.
	third, _, err := s.AddImmichMedia(ctx, a, link, "asset-3", anna.ID, faces)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetRegionCrop(ctx, a, third.ID, third.Regions[0].ID, crop); err != nil {
		t.Fatal(err)
	}
	r := third.Regions[0]
	same := RegionInput{PersonID: &anna.ID, Name: r.Name, X: r.X, Y: r.Y, W: r.W, H: r.H}
	if _, unused, err := s.UpdateRegion(ctx, a, r.ID, same); err != nil || len(unused) != 0 {
		t.Errorf("an unmoved box keeps its crop: %v %v", unused, err)
	}
	unused, err = s.DeleteMedia(ctx, a, third.ID)
	if err != nil || !slices.Equal(unused, []string{third.SHA256, crop}) {
		t.Errorf("delete frees the key and the crop: %v %v", unused, err)
	}

	fourth, _, err := s.AddImmichMedia(ctx, a, link, "asset-4", anna.ID, faces)
	if err != nil {
		t.Fatal(err)
	}
	r = fourth.Regions[0]
	if _, err := s.SetRegionCrop(ctx, a, fourth.ID, r.ID, crop); err != nil {
		t.Fatal(err)
	}
	moved := RegionInput{PersonID: &anna.ID, X: r.X / 2, Y: r.Y, W: r.W, H: r.H}
	if _, unused, err := s.UpdateRegion(ctx, a, r.ID, moved); err != nil || !slices.Equal(unused, []string{crop}) {
		t.Errorf("a moved box frees its crop: %v %v", unused, err)
	}
	if got, _ := s.Region(ctx, a, fourth.ID, r.ID); got.CropSHA256 != "" {
		t.Errorf("moved region keeps its crop: %+v", got)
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
