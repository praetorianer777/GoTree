package store

import (
	"bytes"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/praetorianer777/gotree/internal/gedcom"
)

func exportText(t *testing.T, s *Store, a Actor, opt ExportOptions) string {
	t.Helper()
	ex, err := s.ExportGEDCOM(ctx, a, opt)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := gedcom.Write(&buf, ex.Records, gedcom.WriteOptions{Version7: opt.Version7}); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// summary is what must survive a round trip.
type summary struct {
	counts map[string]int
	names  []string
}

func summarize(t *testing.T, s *Store, a Actor) summary {
	t.Helper()
	sm := summary{counts: map[string]int{}}
	for table, q := range map[string]string{
		"persons":      `SELECT count(*) FROM persons WHERE tree_id = ?`,
		"families":     `SELECT count(*) FROM families WHERE tree_id = ?`,
		"events":       `SELECT count(*) FROM events WHERE tree_id = ?`,
		"sources":      `SELECT count(*) FROM sources WHERE tree_id = ?`,
		"repositories": `SELECT count(*) FROM repositories WHERE tree_id = ?`,
		"citations":    `SELECT count(*) FROM citations WHERE tree_id = ?`,
		"places":       `SELECT count(*) FROM places WHERE tree_id = ?`,
		"children":     `SELECT count(*) FROM family_children c JOIN families f ON f.id = c.family_id WHERE f.tree_id = ?`,
		"names":        `SELECT count(*) FROM person_names n JOIN persons p ON p.id = n.person_id WHERE p.tree_id = ?`,
		"participants": `SELECT count(*) FROM event_participants x JOIN events e ON e.id = x.event_id WHERE e.tree_id = ?`,
	} {
		var n int
		if err := s.DB.QueryRow(q, a.TreeID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		sm.counts[table] = n
	}
	rows, err := s.DB.Query(`SELECT given_names || ' ' || surname || ' ' || sex FROM persons WHERE tree_id = ?`, a.TreeID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var n string
		_ = rows.Scan(&n)
		sm.names = append(sm.names, n)
	}
	sort.Strings(sm.names)
	return sm
}

func reimport(t *testing.T, text string) (*Store, Actor) {
	t.Helper()
	doc, err := gedcom.Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	s := newStore(t)
	a := setup(t, s)
	if _, err := s.ImportGEDCOM(ctx, a, doc, ImportIntoEmpty); err != nil {
		t.Fatal(err)
	}
	return s, a
}

func TestExportRoundTrip(t *testing.T) {
	for _, fixture := range []string{"ancestry-551.ged", "gedcom7.ged"} {
		for _, v7 := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s v7=%v", fixture, v7), func(t *testing.T) {
				s := newStore(t)
				a := setup(t, s)
				if _, err := s.ImportGEDCOM(ctx, a, parseFixture(t, fixture), ImportIntoEmpty); err != nil {
					t.Fatal(err)
				}
				before := summarize(t, s, a)
				text := exportText(t, s, a, ExportOptions{Version7: v7, AppVersion: "1.2.3"})

				s2, a2 := reimport(t, text)
				after := summarize(t, s2, a2)
				for k, v := range before.counts {
					// GEDCOM 5.5.1 has no sex X; it comes back as U.
					if after.counts[k] != v {
						t.Errorf("v7=%v %s: %d before, %d after", v7, k, v, after.counts[k])
					}
				}
				if !v7 {
					for i := range before.names {
						before.names[i] = strings.Replace(before.names[i], " X", " U", 1)
					}
				}
				if strings.Join(before.names, "|") != strings.Join(after.names, "|") {
					t.Errorf("names changed:\n%v\n%v", before.names, after.names)
				}
			})
		}
	}
}

func TestExportContent(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	if _, err := s.ImportGEDCOM(ctx, a, parseFixture(t, "ancestry-551.ged"), ImportIntoEmpty); err != nil {
		t.Fatal(err)
	}
	v5 := exportText(t, s, a, ExportOptions{AppVersion: "1.2.3"})
	for _, want := range []string{
		"2 VERS 5.5.1", "1 CHAR UTF-8", "2 VERS 1.2.3", "0 @U1@ SUBM",
		"1 NAME Johann /Weber/", "2 DATE 3 FEB 1855", "2 PLAC Leipzig, Sachsen, Deutschland", "4 LATI N51.3397",
		"3 PAGE S. 12, Nr. 34", "3 QUAY 3", "4 TEXT Johann, Sohn des Karl Weber",
		"2 DATE (12 Dezember 1920)",       // unreadable date kept as a phrase
		"1 _UID 6B5C0D1E2F3A4B5C",         // kept verbatim
		"2 _FREL Natural", "2 _MREL Step", // relations that differ per parent
		"2 PEDI adopted", // the same for both parents
		"1 OCCU Weber", "1 EVEN\n2 TYPE Auswanderungsversuch",
		"1 WWW https://www.leipzig.de/stadtarchiv",
	} {
		if !strings.Contains(v5, want+"\n") {
			t.Errorf("5.5.1 export lacks %q", want)
		}
	}
	if strings.Contains(v5, "CHAN") {
		t.Error("dropped tags must not come back")
	}

	v7 := exportText(t, s, a, ExportOptions{Version7: true})
	for _, want := range []string{"2 VERS 7.0", "1 SCHMA", "2 TAG _FREL " + extensionDocs + "_frel", "2 DATE\n3 PHRASE 12 Dezember 1920"} {
		if !strings.Contains(v7, want) {
			t.Errorf("7.0 export lacks %q", want)
		}
	}
	if strings.Contains(v7, "CHAR") || strings.Contains(v7, "CONC") {
		t.Error("GEDCOM 7 has neither CHAR nor CONC")
	}

	s7 := newStore(t)
	a7 := setup(t, s7)
	if _, err := s7.ImportGEDCOM(ctx, a7, parseFixture(t, "gedcom7.ged"), ImportIntoEmpty); err != nil {
		t.Fatal(err)
	}
	out7 := exportText(t, s7, a7, ExportOptions{Version7: true})
	for _, want := range []string{"2 DATE JULIAN 4 OCT 1582", "2 ASSO @I", "3 ROLE GODP", "1 SEX X", "1 _HAIR brown"} {
		if !strings.Contains(out7, want) {
			t.Errorf("7.0 export of the 7.0 fixture lacks %q", want)
		}
	}
	out5 := exportText(t, s7, a7, ExportOptions{})
	if !strings.Contains(out5, "2 DATE @#DJULIAN@ 4 OCT 1582") || !strings.Contains(out5, "1 ASSO @I") || !strings.Contains(out5, "1 SEX U") {
		t.Errorf("5.5.1 export of the 7.0 fixture:\n%s", out5)
	}
}

func TestExportPrivacy(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	old := mustPerson(t, s, a, "Old", "Weber")
	if _, err := s.CreateEvent(ctx, a, EventInput{PersonID: &old.ID, Type: "BIRT", Date: "1850"}); err != nil {
		t.Fatal(err)
	}
	young, err := s.AddRelative(ctx, a, old.ID, RelativeInput{Relation: RelationChild, Person: &PersonInput{GivenNames: "Young", Surname: "Weber", Notes: "private note"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateEvent(ctx, a, EventInput{PersonID: &young.Person.ID, Type: "BIRT", Date: "1990", Description: "secret"}); err != nil {
		t.Fatal(err)
	}

	all := exportText(t, s, a, ExportOptions{Privacy: PrivacyAll})
	if !strings.Contains(all, "Young /Weber/") || !strings.Contains(all, "private note") {
		t.Error("full export must contain everyone")
	}

	excluded := exportText(t, s, a, ExportOptions{Privacy: PrivacyExcludeLiving})
	if strings.Contains(excluded, "Young") || strings.Contains(excluded, "CHIL") {
		t.Errorf("living person leaked:\n%s", excluded)
	}

	nameOnly := exportText(t, s, a, ExportOptions{Privacy: PrivacyLivingNameOnly})
	if !strings.Contains(nameOnly, "Young /Weber/") || strings.Contains(nameOnly, "private note") || strings.Contains(nameOnly, "1990") {
		t.Errorf("name-only export:\n%s", nameOnly)
	}
	if !strings.Contains(nameOnly, "1 CHIL @I") {
		t.Error("name-only keeps the family link")
	}

	if _, err := s.ExportGEDCOM(ctx, a, ExportOptions{Privacy: "everyone"}); err == nil {
		t.Error("unknown privacy mode accepted")
	}
}

func TestExportMedia(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	p := mustPerson(t, s, a, "Anna", "")
	m, _, err := s.CreateMedia(ctx, a, newMedia(0), &MediaLinkInput{EntityType: "person", EntityID: p.ID})
	if err != nil {
		t.Fatal(err)
	}
	ex, err := s.ExportGEDCOM(ctx, a, ExportOptions{Version7: true, WithMedia: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(ex.Media) != 1 || ex.Media[0].Path != "media/"+m.SHA256+".jpg" {
		t.Fatalf("media files: %+v", ex.Media)
	}
	var buf bytes.Buffer
	_ = gedcom.Write(&buf, ex.Records, gedcom.WriteOptions{Version7: true})
	out := buf.String()
	if !strings.Contains(out, "1 OBJE @O") || !strings.Contains(out, "1 FILE media/"+m.SHA256+".jpg") || !strings.Contains(out, "2 FORM image/jpeg") {
		t.Errorf("media records:\n%s", out)
	}
	if plain := exportText(t, s, a, ExportOptions{}); strings.Contains(plain, "OBJE") {
		t.Error("a plain GEDCOM file has no media records")
	}
}

// A photo linked from Immich has no file to pack: the export keeps its
// record and the asset id, and the archive leaves it out.
func TestExportLinkedMedia(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	p := mustPerson(t, s, a, "Anna", "")
	link := NewMedia{Mime: "image/jpeg", Kind: "image", OriginalName: "beach.heic", Orientation: 1}
	if _, _, err := s.AddImmichMedia(ctx, a, link, "aaaaaaaa-0000-4000-8000-000000000001", p.ID, nil); err != nil {
		t.Fatal(err)
	}
	ex, err := s.ExportGEDCOM(ctx, a, ExportOptions{Version7: true, WithMedia: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(ex.Media) != 0 || ex.Counts["media"] != 1 {
		t.Fatalf("media files %+v, counts %v", ex.Media, ex.Counts)
	}
	var buf bytes.Buffer
	_ = gedcom.Write(&buf, ex.Records, gedcom.WriteOptions{Version7: true})
	out := buf.String()
	if !strings.Contains(out, "1 FILE immich/aaaaaaaa-0000-4000-8000-000000000001.jpg") || !strings.Contains(out, "1 _IMMICH aaaaaaaa-0000-4000-8000-000000000001") {
		t.Errorf("linked media record:\n%s", out)
	}
}

func TestVerifyExport(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	if _, err := s.ImportGEDCOM(ctx, a, parseFixture(t, "ancestry-551.ged"), ImportIntoEmpty); err != nil {
		t.Fatal(err)
	}
	for _, v7 := range []bool{false, true} {
		r, err := s.VerifyExport(ctx, a, v7, "test")
		if err != nil {
			t.Fatal(err)
		}
		if !r.OK {
			t.Errorf("v7=%v not lossless: %+v dropped %+v", v7, r.Rows, r.Dropped)
		}
	}
}

// Issue #150: a long note full of umlauts is cut into CONC lines; the check
// compares names and places as text, so an export whose encoding garbles
// them is reported even when every count matches.
func TestVerifyExportComparesText(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	p, err := s.CreatePerson(ctx, a, PersonInput{GivenNames: "Jürgen", Surname: "Müller", Notes: strings.Repeat("ü ", 300)})
	if err != nil {
		t.Fatal(err)
	}
	place, err := s.CreatePlace(ctx, a, PlaceInput{Name: "Österreich"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateEvent(ctx, a, EventInput{PersonID: &p.ID, Type: "BIRT", Date: "1850", PlaceID: &place.ID}); err != nil {
		t.Fatal(err)
	}
	r, err := s.VerifyExport(ctx, a, false, "test")
	if err != nil {
		t.Fatal(err)
	}
	if !r.OK {
		t.Errorf("not lossless: %+v", r.Rows)
	}
	kinds := map[string]VerifyRow{}
	for _, row := range r.Rows {
		kinds[row.Kind] = row
	}
	if kinds["name texts"].Tree != 1 || kinds["place texts"].Tree != 1 {
		t.Errorf("text rows: %+v", r.Rows)
	}
}

// Issue #142: an export that leaves living people out, or keeps only their
// names, also leaves out their photos.
func TestExportLeavesOutLivingPeoplesMedia(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	old := mustPerson(t, s, a, "Old", "Weber")
	if _, err := s.CreateEvent(ctx, a, EventInput{PersonID: &old.ID, Type: "DEAT", Date: "1920"}); err != nil {
		t.Fatal(err)
	}
	young, err := s.CreatePerson(ctx, a, PersonInput{GivenNames: "Young", Surname: "Weber", IsLiving: ptr(true)})
	if err != nil {
		t.Fatal(err)
	}
	oldPhoto, _, err := s.CreateMedia(ctx, a, newMedia(0), &MediaLinkInput{EntityType: "person", EntityID: old.ID})
	if err != nil {
		t.Fatal(err)
	}
	youngPhoto, _, err := s.CreateMedia(ctx, a, newMedia(1), &MediaLinkInput{EntityType: "person", EntityID: young.ID})
	if err != nil {
		t.Fatal(err)
	}
	for privacy, want := range map[string][]string{
		PrivacyAll:            {oldPhoto.SHA256, youngPhoto.SHA256},
		PrivacyExcludeLiving:  {oldPhoto.SHA256},
		PrivacyLivingNameOnly: {oldPhoto.SHA256},
	} {
		ex, err := s.ExportGEDCOM(ctx, a, ExportOptions{Version7: true, WithMedia: true, Privacy: privacy})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, m := range ex.Media {
			got = append(got, strings.TrimSuffix(strings.TrimPrefix(m.Path, "media/"), ".jpg"))
		}
		sort.Strings(got)
		sort.Strings(want)
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s: media files %v, want %v", privacy, got, want)
		}
		if ex.Counts["media"] != len(want) {
			t.Errorf("%s: %d media records, want %d", privacy, ex.Counts["media"], len(want))
		}
	}
}

// Issue #142: kept extension tags and shared-event participants that point
// at a living person do not name them in an export that leaves them out.
func TestExportPrivacyKeptPointersAndParticipants(t *testing.T) {
	doc, err := gedcom.Parse([]byte(`0 HEAD
1 GEDC
2 VERS 7.0
0 @I1@ INDI
1 NAME Old /Weber/
1 DEAT
2 DATE 1920
1 BAPM
2 DATE 1850
2 ASSO @I2@
3 ROLE GODP
1 _GODP @I2@
0 @I2@ INDI
1 NAME Young /Living/
1 BIRT
2 DATE 1990
0 TRLR
`))
	if err != nil {
		t.Fatal(err)
	}
	s := newStore(t)
	a := setup(t, s)
	if _, err := s.ImportGEDCOM(ctx, a, doc, ImportIntoEmpty); err != nil {
		t.Fatal(err)
	}
	young := personXref(findPerson(t, s, a, "Young").ID)
	for _, v7 := range []bool{false, true} {
		all := exportText(t, s, a, ExportOptions{Version7: v7, Privacy: PrivacyAll})
		if !strings.Contains(all, "1 _GODP @"+young+"@") || !strings.Contains(all, "ASSO @"+young+"@") {
			t.Fatalf("v7=%v: the full export should keep both pointers:\n%s", v7, all)
		}
		if out := exportText(t, s, a, ExportOptions{Version7: v7, Privacy: PrivacyExcludeLiving}); strings.Contains(out, "@"+young+"@") {
			t.Errorf("v7=%v: exclude-living export points at the living person:\n%s", v7, out)
		}
		nameOnly := exportText(t, s, a, ExportOptions{Version7: v7, Privacy: PrivacyLivingNameOnly})
		if !strings.Contains(nameOnly, "1 _GODP @"+young+"@") || !strings.Contains(nameOnly, "ASSO @"+young+"@") {
			t.Errorf("v7=%v: name-only export should keep the pointers to a person it names:\n%s", v7, nameOnly)
		}
	}
}

// Issue #142: the export check counts only what the actor may see.
func TestVerifyExportCountsWhatTheActorSees(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	src, err := s.CreateSource(ctx, a, SourceInput{Title: "Diary"})
	if err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{"p1", "p2"} {
		if _, err := s.CreateStory(ctx, a, StoryInput{Title: title, Text: "x", Privacy: StoryPrivate,
			AddCitations: []NewCitation{{SourceID: src.ID, Page: "1"}}}); err != nil {
			t.Fatal(err)
		}
	}
	viewer := a
	viewer.Role = RoleViewer
	r, err := s.VerifyExport(ctx, viewer, true, "test")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range r.Rows {
		if row.Tree != row.RoundTrip {
			t.Errorf("viewer: %+v", row)
		}
	}
	if !r.OK {
		t.Errorf("viewer: false loss %+v", r)
	}
	token := a
	token.Token = &TokenLimits{ID: 1}
	if _, err := s.VerifyExport(ctx, token, true, "test"); err != ErrNeedsPrivate {
		t.Errorf("token without the private flag: %v", err)
	}
}

// Issue #155: the export reads the tree in one transaction, so an edit
// made while it runs cannot leave a pointer to a record it no longer has.
func TestExportIsASnapshot(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	src, err := s.CreateSource(ctx, a, SourceInput{Title: "Kirchenbuch"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreatePerson(ctx, a, PersonInput{GivenNames: "Anna", Surname: "Müller",
		AddCitations: []NewCitation{{SourceID: src.ID, Page: "p. 3"}}}); err != nil {
		t.Fatal(err)
	}
	exportLoaded = func() {
		if _, err := s.DB.ExecContext(ctx, `DELETE FROM sources WHERE id = ?`, src.ID); err != nil {
			t.Error(err)
		}
	}
	defer func() { exportLoaded = nil }()
	out := exportText(t, s, a, ExportOptions{})
	ref := fmt.Sprintf("SOUR @S%d@", src.ID)
	if strings.Contains(out, ref) && !strings.Contains(out, fmt.Sprintf("0 @S%d@ SOUR", src.ID)) {
		t.Errorf("the export points at a source it does not contain:\n%s", out)
	}
}

// BenchmarkExport551 exports a tree of people with one event each as
// GEDCOM 5.5.1; issue #155 found it quadratic in the number of people.
func BenchmarkExport551(b *testing.B) {
	s := newStore(b)
	a := setup(b, s)
	err := s.tx(ctx, func(tx *sql.Tx) error {
		for i := range 20000 {
			res, err := tx.ExecContext(ctx, `INSERT INTO persons (tree_id, given_names, surname, created_at, updated_at) VALUES (?, 'P', ?, '', '')`,
				a.TreeID, fmt.Sprint(i))
			if err != nil {
				return err
			}
			id, _ := res.LastInsertId()
			if _, err := tx.ExecContext(ctx, `INSERT INTO events (tree_id, person_id, type, date_raw, created_at, updated_at) VALUES (?, ?, 'BIRT', '1850', '', '')`,
				a.TreeID, id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for range b.N {
		if _, err := s.ExportGEDCOM(ctx, a, ExportOptions{}); err != nil {
			b.Fatal(err)
		}
	}
}
