package store

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/praetorianer777/gotree/internal/gedcom"
)

// roundTrip exports the actor's tree, reads the file back and imports it
// into a new store.
func roundTrip(t *testing.T, s *Store, a Actor, v7 bool) (*Store, Actor) {
	t.Helper()
	ex, err := s.ExportGEDCOM(ctx, a, ExportOptions{Version7: v7})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := gedcom.Write(&buf, ex.Records, gedcom.WriteOptions{Version7: v7}); err != nil {
		t.Fatal(err)
	}
	doc, err := gedcom.Parse(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	s2 := newStore(t)
	a2 := setup(t, s2)
	report, err := s2.ImportGEDCOM(ctx, a2, doc, ImportIntoEmpty)
	if err != nil {
		t.Fatal(err)
	}
	for _, tag := range report.Tags {
		if tag.Outcome == TagKept && (strings.Contains(tag.Path, "_STAT") || strings.Contains(tag.Path, "ASSO") || strings.HasSuffix(tag.Path, "_UNION")) {
			t.Errorf("v7=%v: %s kept verbatim instead of read:\n%s", v7, tag.Path, buf.String())
		}
	}
	return s2, a2
}

func queryStrings(t *testing.T, s *Store, query string, args ...any) []string {
	t.Helper()
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			t.Fatal(err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return out
}

// Issue #151: dates GEDCOM cannot express as such, participants, statuses,
// sources of other names and the kind of union survive an export and an
// import in both versions.
func TestGEDCOMRoundTrip(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	src, err := s.CreateSource(ctx, a, SourceInput{Title: "Kirchenbuch"})
	if err != nil {
		t.Fatal(err)
	}
	anna, err := s.CreatePerson(ctx, a, PersonInput{GivenNames: "Anna", Surname: "Müller", Sex: "F",
		AlternateNames: []AlternateNameInput{
			{Type: "religious", GivenNames: "Maria", Surname: "Schwester", Status: StatusDisputed, StatusReason: "only one source"},
			{Type: "married", GivenNames: "Anna", Surname: "Weber"},
		}})
	if err != nil {
		t.Fatal(err)
	}
	var religiousName int64
	if err := s.DB.QueryRowContext(ctx, `SELECT id FROM person_names WHERE person_id = ? AND type = 'religious'`, anna.ID).Scan(&religiousName); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateCitation(ctx, a, CitationInput{SourceID: src.ID, Page: "p. 3",
		Links: []LinkInput{{EntityType: "name", EntityID: religiousName}}}); err != nil {
		t.Fatal(err)
	}
	karl := mustPerson(t, s, a, "Karl", "Weber")
	otto := mustPerson(t, s, a, "Otto", "Zeuge")
	frieda := mustPerson(t, s, a, "Frieda", "Meldet")
	grete := mustPerson(t, s, a, "Grete", "Hebamme")
	events := []EventInput{
		{PersonID: &anna.ID, Type: "BIRT", Date: "Sommer 1850", Participants: []ParticipantInput{
			{PersonID: grete.ID, Role: "other", CustomRole: "midwife", Notes: "came from Halle"}}},
		{PersonID: &anna.ID, Type: "CHR", Date: "ABT 1750/51"},
		{PersonID: &anna.ID, Type: "RESI", Date: "1870", Participants: []ParticipantInput{{PersonID: otto.ID, Role: "witness"}}},
		{PersonID: &anna.ID, Type: "RESI", Date: "1880", Participants: []ParticipantInput{{PersonID: frieda.ID, Role: "informant"}}},
		{PersonID: &anna.ID, Type: "DEAT", Date: "INT 1900 (after the war)", Status: StatusDisproven, StatusReason: "wrong Anna"},
	}
	for i, in := range events {
		in.SortOrder = i
		if _, err := s.CreateEvent(ctx, a, in); err != nil {
			t.Fatal(err)
		}
	}
	partners, err := s.CreateFamily(ctx, a, FamilyInput{Partner1ID: &karl.ID, Partner2ID: &anna.ID, UnionType: "partners"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateEvent(ctx, a, EventInput{FamilyID: &partners.ID, Type: "ENGA", Date: "1869",
		Participants: []ParticipantInput{{PersonID: otto.ID, Role: "witness"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateFamily(ctx, a, FamilyInput{Partner1ID: &karl.ID, Partner2ID: &frieda.ID, UnionType: "married"}); err != nil {
		t.Fatal(err)
	}

	for _, v7 := range []bool{false, true} {
		t.Run(fmt.Sprintf("v7=%v", v7), func(t *testing.T) {
			s2, a2 := roundTrip(t, s, a, v7)
			check := func(what, query string, want ...string) {
				t.Helper()
				got := queryStrings(t, s2, query, a2.TreeID)
				sort.Strings(want)
				if strings.Join(got, "\n") != strings.Join(want, "\n") {
					t.Errorf("%s:\n got %q\nwant %q", what, got, want)
				}
			}
			check("dates", `SELECT type || ' ' || date_raw FROM events WHERE tree_id = ?`,
				"BIRT (Sommer 1850)", "CHR ABT 1750/51", "RESI 1870", "RESI 1880", "DEAT INT 1900 (after the war)", "ENGA 1869")
			check("statuses", `SELECT type || ' ' || status || ' ' || status_reason FROM events WHERE tree_id = ? AND status <> 'accepted'`,
				"DEAT disproven wrong Anna")
			check("participants", `
				SELECT e.type || ' ' || coalesce(e.date_raw, '') || ' ' || p.given_names || ' ' || x.role || ' ' || x.custom_role || ' ' || x.notes
				FROM event_participants x JOIN events e ON e.id = x.event_id JOIN persons p ON p.id = x.person_id WHERE e.tree_id = ?`,
				"BIRT (Sommer 1850) Grete other midwife came from Halle", "RESI 1870 Otto witness  ", "RESI 1880 Frieda informant  ",
				"ENGA 1869 Otto witness  ")
			check("names", `
				SELECT n.type || ' ' || n.given_names || ' ' || n.surname || ' ' || n.status || ' ' || n.status_reason
				FROM person_names n JOIN persons p ON p.id = n.person_id WHERE p.tree_id = ?`,
				"religious Maria Schwester disputed only one source", "married Anna Weber accepted ")
			check("name citations", `
				SELECT n.given_names || ' ' || c.page FROM citation_links l JOIN citations c ON c.id = l.citation_id
				JOIN person_names n ON n.id = l.entity_id WHERE l.entity_type = 'name' AND c.tree_id = ?`, "Maria p. 3")
			check("unions", `
				SELECT p.given_names || ' ' || f.union_type FROM families f JOIN persons p ON p.id = f.partner2_id WHERE f.tree_id = ?`,
				"Anna partners", "Frieda married")
			check("kept lines", `SELECT extra_json FROM persons WHERE tree_id = ?1 AND extra_json <> '{}'
				UNION ALL SELECT extra_json FROM events WHERE tree_id = ?1 AND extra_json <> '{}'`)

			// A second trip writes each status once.
			out := exportText(t, s2, a2, ExportOptions{Version7: v7})
			if n := strings.Count(out, "_STAT"); n != 2+boolInt(v7) {
				t.Errorf("%d _STAT lines after a second trip:\n%s", n, out)
			}
		})
	}
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Issue #151: a GoTree import before 0.6.0 kept _STAT verbatim; the
// export writes the status once.
func TestExportDoesNotDoubleKeptStatus(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	p := mustPerson(t, s, a, "Anna", "Müller")
	e, err := s.CreateEvent(ctx, a, EventInput{PersonID: &p.ID, Type: "BIRT", Date: "1850", Status: StatusDisputed, StatusReason: "two dates"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE events SET extra_json = ? WHERE id = ?`,
		extraJSON([]keptNode{{Tag: "_STAT", Value: "disputed"}}), e.ID); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(exportText(t, s, a, ExportOptions{}), "_STAT"); n != 1 {
		t.Errorf("%d _STAT lines", n)
	}
}

// Issue #151: notes on names, and sources on a name GoTree does not keep,
// are not lost without a word.
func TestImportNameNotesAndSources(t *testing.T) {
	doc, err := gedcom.Parse([]byte(`0 HEAD
1 GEDC
2 VERS 5.5.1
0 @I1@ INDI
1 NAME Anna /Müller/
2 NOTE Spelled Möller in the church book.
1 NAME Maria /Schwester/
2 TYPE religious
2 NOTE Name in the convent.
2 SOUR @S1@
3 PAGE p. 3
1 NAME //
2 SOUR @S1@
3 PAGE p. 9
0 @S1@ SOUR
1 TITL Kirchenbuch
0 TRLR
`))
	if err != nil {
		t.Fatal(err)
	}
	s := newStore(t)
	a := setup(t, s)
	report, err := s.ImportGEDCOM(ctx, a, doc, ImportIntoEmpty)
	if err != nil {
		t.Fatal(err)
	}
	p := findPerson(t, s, a, "Anna")
	if !strings.Contains(p.Notes, "Spelled Möller") || !strings.Contains(p.Notes, "Maria /Schwester/: Name in the convent.") {
		t.Errorf("notes %q", p.Notes)
	}
	got := queryStrings(t, s, `SELECT l.entity_type || ' ' || c.page FROM citation_links l JOIN citations c ON c.id = l.citation_id WHERE c.tree_id = ?`, a.TreeID)
	if strings.Join(got, ",") != "name p. 3,person p. 9" {
		t.Errorf("citations %v", got)
	}
	for _, tag := range report.Tags {
		if tag.Outcome != TagMapped && strings.HasPrefix(tag.Path, "INDI.NAME") {
			t.Errorf("tag %+v", tag)
		}
	}
}

// Issue #151: someone recorded as both partners of a family is reported,
// and the second mention is kept for the next export.
func TestImportSamePersonTwiceInFamily(t *testing.T) {
	doc, err := gedcom.Parse([]byte(`0 HEAD
1 GEDC
2 VERS 5.5.1
0 @I1@ INDI
1 NAME Anna /Müller/
0 @F1@ FAM
1 HUSB @I1@
1 WIFE @I1@
0 TRLR
`))
	if err != nil {
		t.Fatal(err)
	}
	s := newStore(t)
	a := setup(t, s)
	report, err := s.ImportGEDCOM(ctx, a, doc, ImportIntoEmpty)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.BrokenReferences) != 1 || !strings.Contains(report.BrokenReferences[0], "both partners") {
		t.Errorf("report %v", report.BrokenReferences)
	}
	if out := exportText(t, s, a, ExportOptions{}); !strings.Contains(out, "1 WIFE @I") {
		t.Errorf("export lost the second mention:\n%s", out)
	}
}

// Issue #151: an import into a tree without people, families or sources
// uses the places and archives it already has.
func TestImportIntoEmptyReusesPlacesAndRepositories(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	sachsen, err := s.CreatePlace(ctx, a, PlaceInput{Name: "Sachsen"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreatePlace(ctx, a, PlaceInput{Name: "Leipzig", ParentID: &sachsen.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateRepository(ctx, a, RepositoryInput{Name: "Stadtarchiv Leipzig"}); err != nil {
		t.Fatal(err)
	}
	doc, err := gedcom.Parse([]byte(`0 HEAD
1 GEDC
2 VERS 5.5.1
0 @I1@ INDI
1 NAME Anna /Müller/
1 BIRT
2 PLAC Leipzig, Sachsen
0 @R1@ REPO
1 NAME Stadtarchiv Leipzig
1 ADDR Burgstr. 1
0 @S1@ SOUR
1 TITL Kirchenbuch
1 REPO @R1@
0 TRLR
`))
	if err != nil {
		t.Fatal(err)
	}
	report, err := s.ImportGEDCOM(ctx, a, doc, ImportIntoEmpty)
	if err != nil {
		t.Fatal(err)
	}
	if got := queryStrings(t, s, `SELECT name FROM places WHERE tree_id = ?`, a.TreeID); strings.Join(got, ",") != "Leipzig,Sachsen" {
		t.Errorf("places %v", got)
	}
	if got := queryStrings(t, s, `SELECT name || '|' || address FROM repositories WHERE tree_id = ?`, a.TreeID); strings.Join(got, ",") != "Stadtarchiv Leipzig|Burgstr. 1" {
		t.Errorf("repositories %v", got)
	}
	if got := queryStrings(t, s, `SELECT r.name FROM sources s JOIN repositories r ON r.id = s.repository_id WHERE s.tree_id = ?`, a.TreeID); len(got) != 1 {
		t.Errorf("source repository %v", got)
	}
	if report.Counts["places"] != 0 || report.Counts["repositories"] != 0 {
		t.Errorf("counts %v", report.Counts)
	}
}

// Issue #151: a city is not dropped because an earlier line contains it as
// part of a word.
func TestFlattenAddress(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{"0 ADDR Hallesche Str. 5\n1 CITY Halle", "Hallesche Str. 5\nHalle"},
		{"0 ADDR Burgstr. 1\n1 CONT 06108 Halle\n1 CITY Halle\n1 POST 06108", "Burgstr. 1\n06108 Halle"},
		{"0 ADDR\n1 ADR1 Burgstr. 1\n1 CITY Halle", "Burgstr. 1\nHalle"},
	} {
		doc, err := gedcom.Parse([]byte(tt.in + "\n"))
		if err != nil {
			t.Fatal(err)
		}
		if got := flattenAddress(doc.Records[0]); got != tt.want {
			t.Errorf("%q: got %q, want %q", tt.in, got, tt.want)
		}
	}
}

// Issue #151: OBJE records whose files came with the upload become media,
// linked where they were.
func TestImportGEDCOMWithMedia(t *testing.T) {
	doc, err := gedcom.Parse([]byte(`0 HEAD
1 GEDC
2 VERS 7.0
0 @I1@ INDI
1 NAME Anna /Müller/
1 OBJE @O1@
1 BIRT
2 OBJE @O1@
0 @O1@ OBJE
1 FILE media/a.jpg
2 FORM image/jpeg
2 TITL Taufe
0 @O2@ OBJE
1 FILE media/missing.jpg
2 FORM image/jpeg
0 TRLR
`))
	if err != nil {
		t.Fatal(err)
	}
	s := newStore(t)
	a := setup(t, s)
	report, err := s.ImportGEDCOMWithMedia(ctx, a, doc, map[string]NewMedia{"O1": newMedia(0)}, ImportIntoEmpty)
	if err != nil {
		t.Fatal(err)
	}
	if report.Counts["media"] != 1 || len(report.MissingMedia) != 1 || !strings.Contains(report.MissingMedia[0], "missing.jpg") {
		t.Errorf("report %v %v", report.Counts, report.MissingMedia)
	}
	got := queryStrings(t, s, `SELECT l.entity_type || ' ' || m.title FROM media_links l JOIN media m ON m.id = l.media_id WHERE m.tree_id = ?`, a.TreeID)
	if strings.Join(got, ",") != "event Taufe,person Taufe" {
		t.Errorf("links %v", got)
	}
	if got := queryStrings(t, s, `SELECT extra_json FROM persons WHERE tree_id = ? UNION ALL SELECT extra_json FROM events WHERE tree_id = ?`,
		a.TreeID, a.TreeID); strings.Join(got, ",") != "{},{}" {
		t.Errorf("the pointers were also kept verbatim: %v", got)
	}
}
