package store

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/praetorianer777/gotree/internal/gramps"
)

func grampsFixture(t *testing.T) *gramps.Database {
	t.Helper()
	f, err := os.Open("../gramps/testdata/family.gramps")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	db, err := gramps.Parse(f, 1<<30)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func queryString(t *testing.T, s *Store, q string, args ...any) string {
	t.Helper()
	var v string
	if err := s.DB.QueryRowContext(ctx, q, args...).Scan(&v); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return v
}

func TestImportGramps(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	photo := NewMedia{SHA256: strings.Repeat("a", 64), Mime: "image/jpeg", Kind: "image", Size: 4, Orientation: 1}
	files := map[string]NewMedia{"_oPhoto": photo}

	rep, err := s.ImportGramps(ctx, a, grampsFixture(t), files, ImportIntoEmpty)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"persons": 4, "families": 1, "places": 4, "sources": 1, "repositories": 1, "citations": 2, "media": 1}
	for k, v := range want {
		if rep.Counts[k] != v {
			t.Errorf("count %s = %d, want %d (%v)", k, rep.Counts[k], v, rep.Counts)
		}
	}
	if len(rep.MissingMedia) != 1 || !strings.HasPrefix(rep.MissingMedia[0], "O0002: gone.jpg") {
		t.Errorf("missing media %v", rep.MissingMedia)
	}
	if rep.InvalidDates != 0 || len(rep.BrokenReferences) != 0 {
		t.Errorf("invalid dates %v, broken %v", rep.InvalidDateExamples, rep.BrokenReferences)
	}

	karl := queryString(t, s, `SELECT given_names || '|' || surname || '|' || name_prefix || '|' || name_suffix || '|' || nickname || '|' || sex
		FROM persons WHERE gedcom_xref = 'I0001'`)
	if karl != "Karl Friedrich|von Weber|Dr.|Sr.|Fritz|M" {
		t.Errorf("Karl = %q", karl)
	}
	if v := queryString(t, s, `SELECT surname FROM persons WHERE gedcom_xref = 'I0003'`); v != "Weber-Schulz" {
		t.Errorf("Paul's surname %q", v)
	}
	if v := queryString(t, s, `SELECT group_concat(n.type || ':' || n.surname, ',') FROM person_names n JOIN persons p ON p.id = n.person_id
		WHERE p.gedcom_xref IN ('I0001', 'I0002')`); v != "aka:Weaver,married:Weber" {
		t.Errorf("other names %q", v)
	}
	if v := queryString(t, s, `SELECT sex FROM persons WHERE gedcom_xref = 'I0004'`); v != "X" {
		t.Errorf("Lena's sex %q", v)
	}

	dates := map[string]string{}
	rows, err := s.DB.QueryContext(ctx, `SELECT type || ':' || custom_label, date_raw FROM events WHERE date_raw <> ''`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			t.Fatal(err)
		}
		dates[k] = v
	}
	rows.Close()
	for k, v := range map[string]string{
		"BAPM:": "@#DJULIAN@ 10 MAR 1850", "MARR:": "BET MAY 1875 AND JUN 1875", "_MILT:": "FROM 1870 TO 1871",
		"EVEN:Emigration": "", "DEAT:": "ABT 1920", "EVEN:Village festival": "BEF 15 AUG 1880", "RESI:": "1880",
	} {
		if k == "EVEN:Emigration" {
			continue
		}
		if dates[k] != v {
			t.Errorf("date %s = %q, want %q (%v)", k, dates[k], v, dates)
		}
	}
	if v := queryString(t, s, `SELECT date_raw FROM events WHERE type = 'EMIG'`); v != "(during the war)" {
		t.Errorf("emigration date %q", v)
	}
	if v := queryString(t, s, `SELECT date_raw FROM events e JOIN persons p ON p.id = e.person_id WHERE e.type = 'BIRT' AND p.gedcom_xref = 'I0002'`); v != "EST 1852" {
		t.Errorf("Anna's birth %q", v)
	}
	if v := queryString(t, s, `SELECT description FROM events WHERE type = 'OCCU'`); v != "Weber" {
		t.Errorf("occupation %q", v)
	}
	if v := queryString(t, s, `SELECT custom_label || '=' || description FROM events WHERE type = 'CAST'`); v != "=Bürger" {
		t.Errorf("caste %q", v)
	}
	if v := queryString(t, s, `SELECT count(*) FROM events WHERE family_id IS NOT NULL AND type = 'MARR'`); v != "1" {
		t.Errorf("family marriages %s", v)
	}
	if v := queryString(t, s, `SELECT notes FROM events WHERE type = 'DEAT'`); v != "Died of influenza." {
		t.Errorf("death notes %q", v)
	}
	if v := queryString(t, s, `SELECT notes FROM persons WHERE gedcom_xref = 'I0001'`); !strings.Contains(v, "Link: https://example.org/karl (Family page)") ||
		!strings.Contains(v, "Karl ran the weaving shop.\nHe had two looms.") {
		t.Errorf("Karl's notes %q", v)
	}

	parts := queryString(t, s, `SELECT group_concat(p.gedcom_xref || '/' || ep.role || '/' || e.type, ',') FROM event_participants ep
		JOIN persons p ON p.id = ep.person_id JOIN events e ON e.id = ep.event_id`)
	if parts != "I0002/godparent/BAPM,I0003/witness/MARR" && parts != "I0003/witness/MARR,I0002/godparent/BAPM" {
		t.Errorf("participants %q", parts)
	}

	if v := queryString(t, s, `SELECT group_concat(p.gedcom_xref || ':' || fc.relation_partner1 || '/' || fc.relation_partner2, ',')
		FROM family_children fc JOIN persons p ON p.id = fc.child_id`); v != "I0003:birth/birth,I0004:step/adopted" {
		t.Errorf("children %q", v)
	}
	if v := queryString(t, s, `SELECT union_type FROM families`); v != "married" {
		t.Errorf("union %q", v)
	}

	if v := queryString(t, s, `SELECT c.name || '<' || s.name || '<' || g.name || ' ' || c.place_type || ' ' || c.lat || ' ' || c.lng
		FROM places c JOIN places s ON s.id = c.parent_id JOIN places g ON g.id = s.parent_id WHERE c.name = 'Leipzig'`); v != "Leipzig<Sachsen<Deutschland City 51.3397 12.3731" {
		t.Errorf("Leipzig %q", v)
	}
	if v := queryString(t, s, `SELECT name || ' ' || lat || ' ' || lng FROM places WHERE name LIKE 'Halle%'`); v != "Halle (Saale) 51.48 11.97" {
		t.Errorf("Halle %q", v)
	}
	if v := queryString(t, s, `SELECT notes FROM places WHERE name = 'Leipzig'`); v != "Also called: Lipsk (pl)\n\nTrade fair city." {
		t.Errorf("Leipzig notes %q", v)
	}

	if v := queryString(t, s, `SELECT group_concat(page || ':' || quality, ',') FROM citations`); v != "S. 12, Nr. 34:3,Nr. 7:1" {
		t.Errorf("citations %q", v)
	}
	if v := queryString(t, s, `SELECT group_concat(l.entity_type, ',') FROM citation_links l JOIN citations c ON c.id = l.citation_id
		WHERE c.page = 'S. 12, Nr. 34' ORDER BY l.entity_type`); v != "event,person" && v != "person,event" {
		t.Errorf("baptism citation links %q", v)
	}
	if v := queryString(t, s, `SELECT notes FROM citations WHERE page = 'S. 12, Nr. 34'`); v != "Entry is hard to read." {
		t.Errorf("citation notes %q", v)
	}
	if v := queryString(t, s, `SELECT s.title || '|' || s.author || '|' || s.call_number || '|' || r.name || '|' || r.url
		FROM sources s JOIN repositories r ON r.id = s.repository_id`); v != "Kirchenbuch St. Thomas|Ev.-luth. Kirchgemeinde|KB 12|Stadtarchiv Leipzig|https://www.leipzig.de/stadtarchiv" {
		t.Errorf("source %q", v)
	}

	if v := queryString(t, s, `SELECT title || '|' || date_raw FROM media`); v != "Karl in 1900|1900" {
		t.Errorf("media %q", v)
	}
	region := queryString(t, s, `SELECT r.name || ' ' || r.x || ' ' || r.y || ' ' || r.w || ' ' || r.h FROM media_regions r
		JOIN persons p ON p.id = r.person_id WHERE p.gedcom_xref = 'I0001'`)
	if region != "Karl Friedrich von Weber 0.1 0.2 0.3 0.5" {
		t.Errorf("region %q", region)
	}
	if v := queryString(t, s, `SELECT count(*) FROM persons WHERE gedcom_xref = 'I0001' AND portrait_media_id IS NOT NULL AND portrait_region_id IS NOT NULL`); v != "1" {
		t.Error("Karl has no portrait")
	}

	dropped := map[string]bool{}
	for _, tg := range rep.Tags {
		if tg.Outcome == TagDropped {
			dropped[tg.Path] = true
		}
	}
	for _, p := range []string{"tag", "person.tagref", "person.personref", "person.private", "person.name.call", "object"} {
		if !dropped[p] {
			t.Errorf("%s not reported as dropped: %v", p, rep.Tags)
		}
	}

	if _, err := s.ImportGramps(ctx, a, grampsFixture(t), files, ImportIntoEmpty); !errors.Is(err, ErrTreeNotEmpty) {
		t.Errorf("second import into a full tree: %v", err)
	}
	rep, err = s.ImportGramps(ctx, a, grampsFixture(t), files, ImportReplace)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Counts["media"] != 0 {
		t.Errorf("replace created the medium again: %v", rep.Counts)
	}
	if v := queryString(t, s, `SELECT count(*) || '/' || (SELECT count(*) FROM media) || '/' || (SELECT count(*) FROM media_links WHERE entity_type = 'person') FROM persons`); v != "4/1/1" {
		t.Errorf("after replace: persons/media/person links %s", v)
	}
}

func TestGrampsDates(t *testing.T) {
	for _, c := range []struct {
		d    gramps.Date
		want string
		ok   bool
	}{
		{gramps.Date{Val: &gramps.DateVal{Val: "1850-03-04"}}, "4 MAR 1850", true},
		{gramps.Date{Val: &gramps.DateVal{Val: "1850-00-04"}}, "1850", true},
		{gramps.Date{Val: &gramps.DateVal{Val: "1850-03", Type: "after"}}, "AFT MAR 1850", true},
		{gramps.Date{Val: &gramps.DateVal{Val: "1850", Quality: "calculated"}}, "CAL 1850", true},
		{gramps.Date{Val: &gramps.DateVal{Val: "5610-01-01", Format: "Hebrew"}}, "(Hebrew 5610-01-01)", false},
		{gramps.Date{Range: &gramps.DateRange{Start: "1850", Stop: "1860", Format: "Julian"}}, "BET @#DJULIAN@ 1850 AND @#DJULIAN@ 1860", true},
		{gramps.Date{Str: &struct {
			Val string `xml:"val,attr"`
		}{Val: "um Ostern"}}, "(um Ostern)", true},
		{gramps.Date{}, "", true},
	} {
		got, ok := grampsDate(c.d)
		if got != c.want || ok != c.ok {
			t.Errorf("grampsDate(%+v) = %q %v, want %q %v", c.d, got, ok, c.want, c.ok)
		}
	}
}

func TestGrampsCoordinate(t *testing.T) {
	for in, want := range map[string]float64{
		"51.3397": 51.3397, "N51.48": 51.48, "S12.5": -12.5, "51,5": 51.5, "12.5S": -12.5,
		`51°20'24"N`: 51.34, `12° 30' 0" S`: -12.5,
	} {
		got, ok := grampsCoordinate(in, 'N', 'S')
		if !ok || got < want-0.0001 || got > want+0.0001 {
			t.Errorf("grampsCoordinate(%q) = %v %v, want %v", in, got, ok, want)
		}
	}
	if _, ok := grampsCoordinate("north", 'N', 'S'); ok {
		t.Error("text accepted")
	}
}
