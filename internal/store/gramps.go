package store

import (
	"context"
	"database/sql"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/praetorianer777/gotree/internal/gedcom"
	"github.com/praetorianer777/gotree/internal/gramps"
)

// ImportGramps imports a Gramps database. files holds the stored file of
// each Gramps media object, by the object's handle; objects without one
// are listed in the report as missing.
func (s *Store) ImportGramps(ctx context.Context, a Actor, db *gramps.Database, files map[string]NewMedia, mode string) (ImportReport, error) {
	started := s.Now()
	report := ImportReport{
		Format: "gramps", Version: db.Header.Created.Version, Encoding: "UTF-8", Source: "Gramps",
		Counts: map[string]int{}, Warnings: []gedcom.Warning{},
		InvalidDateExamples: []string{}, BrokenReferences: []string{}, MissingMedia: []string{},
	}
	err := s.importInto(ctx, a, mode, &report, func(tx *sql.Tx) error {
		gi := &grampsImporter{
			importer: &importer{s: s, tx: tx, a: a, now: s.now(), report: &report, tags: map[string]*TagStat{}},
			db:       db, files: files,
			notes: map[string]string{}, repos: map[string]int64{}, sources: map[string]int64{},
			places: map[string]int64{}, persons: map[string]int64{}, families: map[string]int64{},
			events: map[string]int64{}, citations: map[string]int64{}, cites: map[string]*gramps.Citation{},
			names: map[string]string{}, partners: map[string][2]string{},
		}
		return gi.run(ctx)
	})
	report.DurationMS = s.Now().Sub(started).Milliseconds()
	return report, err
}

type grampsImporter struct {
	*importer
	db    *gramps.Database
	files map[string]NewMedia

	notes                                     map[string]string
	repos, sources, places, persons, families map[string]int64
	events, citations                         map[string]int64
	cites                                     map[string]*gramps.Citation
	// names are display names of people, for the face tags of their photos.
	names map[string]string
	// partners are the father and mother handles of each family.
	partners  map[string][2]string
	mediaRefs []grampsMediaRef
}

type grampsMediaRef struct {
	ref        gramps.ObjRef
	entityType string
	entityID   int64
	person     string
}

func (gi *grampsImporter) run(ctx context.Context) error {
	for _, n := range gi.db.Notes {
		gi.notes[n.Handle] = strings.TrimSpace(n.Text)
		gi.mapped("note")
	}
	for i := range gi.db.Citations {
		gi.cites[gi.db.Citations[i].Handle] = &gi.db.Citations[i]
	}
	for range gi.db.Tags {
		gi.tag("tag", TagDropped, "GoTree has no tags")
	}
	steps := []func(context.Context) error{
		gi.repositories, gi.sourceRecords, gi.placeRecords, gi.people, gi.familyRecords, gi.eventRecords, gi.media,
	}
	for _, step := range steps {
		if err := step(ctx); err != nil {
			return err
		}
	}
	gi.report.Tags = sortedTags(gi.tags)
	return nil
}

func (gi *grampsImporter) by() any { return nullID(gi.a.UserID) }

func (gi *grampsImporter) noteTexts(path string, refs []gramps.Ref) []string {
	var out []string
	for _, r := range refs {
		text, ok := gi.notes[r.Handle]
		if !ok {
			gi.brokenRef(path, "a note")
			continue
		}
		if text != "" {
			out = append(out, text)
		}
		gi.mapped(path + ".note")
	}
	return out
}

func (gi *grampsImporter) brokenRef(owner, what string) {
	gi.report.BrokenReferences = append(gi.report.BrokenReferences, fmt.Sprintf("%s points at %s that is not in the file", owner, what))
}

func (gi *grampsImporter) private(path string, priv bool) {
	if priv {
		gi.tag(path+".private", TagDropped, "GoTree hides people by living status and share scope, not per record")
	}
}

func (gi *grampsImporter) urlNotes(path string, urls []gramps.URL) []string {
	var out []string
	for _, u := range urls {
		if u.Href == "" {
			continue
		}
		line := "Link: " + u.Href
		if u.Description != "" {
			line += " (" + u.Description + ")"
		}
		out = append(out, line)
		gi.mapped(path + ".url")
	}
	return out
}

func (gi *grampsImporter) repositories(ctx context.Context) error {
	for _, r := range gi.db.Repositories {
		name := collapse(r.Name)
		if name == "" {
			name = "Unnamed repository"
		}
		address := ""
		if len(r.Addresses) > 0 {
			address = addressText(r.Addresses[0])
			gi.mapped("repository.address")
			for range r.Addresses[1:] {
				gi.tag("repository.address", TagDropped, "GoTree keeps one address per repository")
			}
		}
		url := ""
		var notes []string
		for i, u := range r.URLs {
			if i == 0 {
				var note string
				if url, note = repositoryURL(u.Href); note != "" {
					notes = append(notes, note)
				}
				gi.mapped("repository.url")
			} else {
				notes = append(notes, gi.urlNotes("repository", []gramps.URL{u})...)
			}
		}
		if r.Type != "" {
			gi.tag("repository.type", TagDropped, "GoTree does not classify repositories")
		}
		notes = append(notes, gi.noteTexts("repository", r.Notes)...)
		res, err := gi.tx.ExecContext(ctx, `
			INSERT INTO repositories (tree_id, name, address, url, notes, gedcom_xref, created_at, updated_at, created_by, updated_by)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			gi.a.TreeID, name, address, url, joinNotes(notes), r.ID, gi.now, gi.now, gi.by(), gi.by())
		if err != nil {
			return err
		}
		gi.repos[r.Handle], _ = res.LastInsertId()
		gi.report.Counts["repositories"]++
		gi.mapped("repository")
	}
	return nil
}

func addressText(a gramps.Address) string {
	var lines []string
	for _, l := range []string{a.Street, a.Locality, strings.TrimSpace(a.Postal + " " + a.City), a.County, a.State, a.Country, a.Phone} {
		if l = collapse(l); l != "" {
			lines = append(lines, l)
		}
	}
	return strings.Join(lines, "\n")
}

func (gi *grampsImporter) sourceRecords(ctx context.Context) error {
	for _, src := range gi.db.Sources {
		title := collapse(src.Title)
		switch {
		case title == "" && src.Abbrev != "":
			title = collapse(src.Abbrev)
			gi.mapped("source.abbrev")
		case title == "":
			title = "Untitled source"
		case src.Abbrev != "":
			gi.tag("source.abbrev", TagDropped, "GoTree shows the full title")
		}
		var repo sql.NullInt64
		call := ""
		for i, rr := range src.Repositories {
			id, ok := gi.repos[rr.Handle]
			if !ok {
				gi.brokenRef("source "+src.ID, "a repository")
				continue
			}
			if i > 0 || repo.Valid {
				gi.tag("source.reporef", TagDropped, "GoTree keeps one repository per source")
				continue
			}
			repo, call = sql.NullInt64{Int64: id, Valid: true}, rr.CallNumber
			gi.mapped("source.reporef")
			if rr.Medium != "" {
				gi.tag("source.reporef.medium", TagDropped, "GoTree does not record the medium")
			}
		}
		gi.private("source", src.Private)
		notes := gi.noteTexts("source", src.Notes)
		id, err := gi.createSource(ctx, title, collapse(src.Author), src.PubInfo, call, joinNotes(notes), repo, src.ID, nil)
		if err != nil {
			return err
		}
		gi.sources[src.Handle] = id
		gi.mapped("source")
		gi.objects("source", src.Objects, "source", id, "")
	}
	return nil
}

// cite links a Gramps citation to a person, name, event or family,
// creating the citation the first time it is used.
func (gi *grampsImporter) cite(ctx context.Context, owner string, refs []gramps.Ref, entityType string, entityID int64) error {
	for _, r := range refs {
		cid, ok := gi.citations[r.Handle]
		if !ok {
			c, found := gi.cites[r.Handle]
			if !found {
				gi.brokenRef(owner, "a citation")
				continue
			}
			sourceID, found := gi.sources[c.Source.Handle]
			if !found {
				gi.brokenRef("citation "+c.ID, "a source")
				continue
			}
			var quality sql.NullInt64
			if c.Confidence != nil {
				// Gramps rates 0 (very low) to 4 (very high), GEDCOM 0 to 3.
				quality = sql.NullInt64{Int64: int64(min(max(*c.Confidence, 0), 3)), Valid: true}
				gi.mapped("citation.confidence")
			}
			notes := gi.noteTexts("citation", c.Notes)
			if raw := gi.date("citation "+c.ID, c.Date); raw != "" {
				notes = append([]string{"Date: " + raw}, notes...)
				gi.mapped("citation.date")
			}
			gi.private("citation", c.Private)
			res, err := gi.tx.ExecContext(ctx, `
				INSERT INTO citations (tree_id, source_id, page, quality, notes, created_at, updated_at, created_by, updated_by)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				gi.a.TreeID, sourceID, collapse(c.Page), quality, joinNotes(notes), gi.now, gi.now, gi.by(), gi.by())
			if err != nil {
				return err
			}
			cid, _ = res.LastInsertId()
			gi.citations[r.Handle] = cid
			gi.report.Counts["citations"]++
			gi.mapped("citation")
			gi.objects("citation", c.Objects, "source", sourceID, "")
		}
		if _, err := gi.tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO citation_links (citation_id, entity_type, entity_id) VALUES (?, ?, ?)`, cid, entityType, entityID); err != nil {
			return err
		}
		gi.mapped(owner + ".citationref")
	}
	return nil
}

func (gi *grampsImporter) placeRecords(ctx context.Context) error {
	for _, p := range gi.db.Places {
		name := ""
		var notes []string
		for i, n := range p.Names {
			v := collapse(n.Value)
			if i == 0 || name == "" {
				name = v
				continue
			}
			if v != "" {
				if n.Lang != "" {
					v += " (" + n.Lang + ")"
				}
				notes = append(notes, "Also called: "+v)
				gi.mapped("place.pname")
			}
		}
		if name == "" {
			name = collapse(p.Title)
		} else if p.Title != "" {
			gi.tag("place.ptitle", TagDropped, "GoTree builds the full name from the hierarchy")
		}
		if name == "" {
			name = "Unnamed place"
		}
		var lat, lng sql.NullFloat64
		if p.Coord != nil {
			la, ok1 := grampsCoordinate(p.Coord.Lat, 'N', 'S')
			lo, ok2 := grampsCoordinate(p.Coord.Long, 'E', 'W')
			if ok1 && ok2 && la >= -90 && la <= 90 && lo >= -180 && lo <= 180 {
				lat, lng = sql.NullFloat64{Float64: la, Valid: true}, sql.NullFloat64{Float64: lo, Valid: true}
				gi.mapped("place.coord")
			} else {
				notes = append(notes, fmt.Sprintf("Coordinates: %s, %s", p.Coord.Lat, p.Coord.Long))
				gi.tag("place.coord", TagKept, "the coordinates could not be read; they are in the notes")
			}
		}
		notes = append(notes, gi.urlNotes("place", p.URLs)...)
		notes = append(notes, gi.noteTexts("place", p.Notes)...)
		if len(p.Cites) > 0 {
			gi.tag("place.citationref", TagDropped, "GoTree cites sources on people, families and events")
		}
		if len(p.Objects) > 0 {
			gi.tag("place.objref", TagDropped, "GoTree links media to people, families, events and sources")
		}
		res, err := gi.tx.ExecContext(ctx, `
			INSERT INTO places (tree_id, name, place_type, lat, lng, notes, created_at, updated_at, created_by, updated_by)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			gi.a.TreeID, name, p.Type, lat, lng, joinNotes(notes), gi.now, gi.now, gi.by(), gi.by())
		if err != nil {
			return err
		}
		gi.places[p.Handle], _ = res.LastInsertId()
		gi.report.Counts["places"]++
		gi.mapped("place")
	}
	parent := map[string]string{}
	for _, p := range gi.db.Places {
		for i, r := range p.Parents {
			if _, ok := gi.places[r.Handle]; !ok {
				gi.brokenRef("place "+p.ID, "an enclosing place")
				continue
			}
			if i > 0 || parent[p.Handle] != "" {
				gi.tag("place.placeref", TagDropped, "GoTree keeps one enclosing place")
				continue
			}
			parent[p.Handle] = r.Handle
		}
	}
	for child, par := range parent {
		// A loop in the hierarchy would make a place its own ancestor.
		cyclic := false
		for at, steps := par, 0; at != ""; at, steps = parent[at], steps+1 {
			if at == child || steps > len(parent) {
				cyclic = true
				break
			}
		}
		if cyclic {
			gi.tag("place.placeref", TagDropped, "the place would enclose itself")
			continue
		}
		if _, err := gi.tx.ExecContext(ctx, `UPDATE places SET parent_id = ? WHERE id = ?`, gi.places[par], gi.places[child]); err != nil {
			return err
		}
		gi.mapped("place.placeref")
	}
	return nil
}

var dmsPattern = regexp.MustCompile(`^([NSEW])?\s*(\d+(?:\.\d+)?)\s*[°d:\s]\s*(?:(\d+(?:\.\d+)?)\s*['′m:\s]\s*)?(?:(\d+(?:\.\d+)?)\s*(?:"|″|''|s)?)?\s*([NSEW])?$`)

// grampsCoordinate reads the forms Gramps accepts: "51.3397", "N51.3397",
// "51.3397N", "51,3397" and degrees, minutes and seconds.
func grampsCoordinate(v string, pos, neg byte) (float64, bool) {
	v = strings.ToUpper(strings.TrimSpace(strings.ReplaceAll(v, ",", ".")))
	if v == "" {
		return 0, false
	}
	sign := 1.0
	if c := v[len(v)-1]; c == pos || c == neg {
		v = strings.TrimSpace(v[:len(v)-1])
		if c == neg {
			sign = -1
		}
	}
	if f, ok := coordinate(v, pos, neg); ok {
		return sign * f, true
	}
	m := dmsPattern.FindStringSubmatch(v)
	if m == nil {
		return 0, false
	}
	deg, _ := strconv.ParseFloat(m[2], 64)
	mins, _ := strconv.ParseFloat(m[3], 64)
	secs, _ := strconv.ParseFloat(m[4], 64)
	if m[1] == string(neg) || m[5] == string(neg) {
		sign = -sign
	}
	return sign * (deg + mins/60 + secs/3600), true
}

var grampsNameTypes = map[string]string{
	"Birth Name": "birth", "Married Name": "married", "Also Known As": "aka", "Unknown": "other",
}

func grampsName(n gramps.Name) parsedName {
	var surname strings.Builder
	for i, sn := range n.Surnames {
		surname.WriteString(collapse(sn.Prefix + " " + sn.Text))
		if i < len(n.Surnames)-1 {
			switch c := strings.TrimSpace(sn.Connector); c {
			case "":
				surname.WriteString(" ")
			case "-":
				surname.WriteString("-")
			default:
				surname.WriteString(" " + c + " ")
			}
		}
	}
	typ, ok := grampsNameTypes[n.Type]
	if !ok {
		typ = "other"
	}
	return parsedName{
		given: collapse(n.First), surname: collapse(surname.String()), prefix: collapse(n.Title),
		suffix: collapse(n.Suffix), nickname: collapse(n.Nick), nameType: typ,
	}
}

var grampsGenders = map[string]string{"M": "M", "F": "F", "X": "X", "U": "U", "male": "M", "female": "F"}

// grampsAttributeTags maps Gramps attribute types to the GEDCOM attributes
// GoTree stores them as.
var grampsAttributeTags = map[string]string{
	"Caste": "CAST", "Description": "DSCR", "Identification Number": "IDNO", "National Origin": "NATI",
	"Number of Children": "NCHI", "Social Security Number": "SSN", "Nobility Title": "TITL", "Occupation": "OCCU",
}

func (gi *grampsImporter) people(ctx context.Context) error {
	for _, p := range gi.db.People {
		var primary *parsedName
		var primaryName gramps.Name
		var others []gramps.Name
		for _, n := range p.Names {
			if primary == nil && !n.Alt {
				pn := grampsName(n)
				primary, primaryName = &pn, n
			} else {
				others = append(others, n)
			}
		}
		if primary == nil && len(others) > 0 {
			pn := grampsName(others[0])
			primary, primaryName, others = &pn, others[0], others[1:]
		}
		if primary == nil {
			primary = &parsedName{}
		}
		sex, ok := grampsGenders[strings.TrimSpace(p.Gender)]
		if !ok {
			sex = "U"
		}
		var facts []gramps.Attribute
		for _, at := range p.Attributes {
			if at.Type == "Nickname" && primary.nickname == "" {
				primary.nickname = collapse(at.Value)
				gi.mapped("person.attribute.Nickname")
				continue
			}
			facts = append(facts, at)
		}
		notes := gi.urlNotes("person", p.URLs)
		notes = append(notes, gi.noteTexts("person", p.Notes)...)
		gi.private("person", p.Private)
		if len(p.Tags) > 0 {
			gi.tag("person.tagref", TagDropped, "GoTree has no tags")
		}
		for range p.Associations {
			gi.tag("person.personref", TagDropped, "GoTree records relations between people through events")
		}
		for range p.LDS {
			gi.tag("person.lds_ord", TagDropped, "GoTree has no LDS ordinances")
		}
		if primaryName.Call != "" {
			gi.tag("person.name.call", TagDropped, "GoTree has no call name; the given names keep it")
		}
		res, err := gi.tx.ExecContext(ctx, `
			INSERT INTO persons (tree_id, given_names, surname, name_prefix, name_suffix, nickname, sex, notes, gedcom_xref,
				created_at, updated_at, created_by, updated_by)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			gi.a.TreeID, primary.given, primary.surname, primary.prefix, primary.suffix, primary.nickname, sex,
			joinNotes(notes), p.ID, gi.now, gi.now, gi.by(), gi.by())
		if err != nil {
			return err
		}
		pid, _ := res.LastInsertId()
		gi.persons[p.Handle] = pid
		gi.names[p.Handle] = collapse(primary.given + " " + primary.surname)
		gi.report.Counts["persons"]++
		gi.mapped("person")
		gi.mapped("person.name")

		allNames := []string{primary.given, primary.surname, primary.nickname}
		for i, n := range others {
			pn := grampsName(n)
			if pn.given == "" && pn.surname == "" && pn.nickname == "" {
				continue
			}
			if _, err := gi.tx.ExecContext(ctx, `
				INSERT INTO person_names (person_id, type, given_names, surname, name_prefix, name_suffix, nickname, sort_order)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, pid, pn.nameType, pn.given, pn.surname, pn.prefix, pn.suffix, pn.nickname, i); err != nil {
				return err
			}
			allNames = append(allNames, pn.given, pn.surname, pn.nickname)
			gi.mapped("person.name")
			if err := gi.cite(ctx, "person.name", n.Cites, "person", pid); err != nil {
				return err
			}
		}
		if _, err := gi.tx.ExecContext(ctx, `INSERT INTO persons_fts (rowid, names) VALUES (?, ?)`, pid, strings.Join(allNames, " ")); err != nil {
			return err
		}
		if err := gi.cite(ctx, "person.name", primaryName.Cites, "person", pid); err != nil {
			return err
		}
		if err := gi.cite(ctx, "person", p.Cites, "person", pid); err != nil {
			return err
		}
		owner := sql.NullInt64{Int64: pid, Valid: true}
		order := len(p.EventRefs)
		for _, at := range facts {
			if err := gi.fact(ctx, "person", at, owner, sql.NullInt64{}, order); err != nil {
				return err
			}
			order++
		}
		for _, ad := range p.Addresses {
			raw := gi.date("person "+p.ID, ad.Date)
			gi.private("person.address", ad.Private)
			if _, err := gi.insertEvent(ctx, "RESI", "", raw, sql.NullInt64{}, addressText(ad), "", owner, sql.NullInt64{}, order); err != nil {
				return err
			}
			gi.mapped("person.address")
			order++
		}
		gi.objects("person", p.Objects, "person", pid, p.Handle)
	}
	return nil
}

// fact stores an attribute as GoTree does: a known GEDCOM attribute with
// its value, or a FACT labelled with the Gramps type.
func (gi *grampsImporter) fact(ctx context.Context, owner string, at gramps.Attribute, person, family sql.NullInt64, order int) error {
	typ, label := grampsAttributeTags[at.Type], ""
	if typ == "" {
		typ, label = "FACT", at.Type
		if label == "" {
			label = "Fact"
		}
	}
	gi.private(owner+".attribute", at.Private)
	notes := gi.noteTexts(owner+".attribute", at.Notes)
	id, err := gi.insertEvent(ctx, typ, label, "", sql.NullInt64{}, collapse(at.Value), joinNotes(notes), person, family, order)
	if err != nil {
		return err
	}
	gi.mapped(owner + ".attribute")
	return gi.cite(ctx, owner+".attribute", at.Cites, "event", id)
}

var grampsFamilyRelations = map[string]string{"Married": "married", "Unmarried": "partners", "Civil Union": "partners"}

var grampsChildRelations = map[string]string{
	"": "birth", "Birth": "birth", "Adopted": "adopted", "Stepchild": "step", "Foster": "foster",
}

func childRelation(v string) string {
	if r, ok := grampsChildRelations[v]; ok {
		return r
	}
	return "unknown"
}

func (gi *grampsImporter) familyRecords(ctx context.Context) error {
	for _, f := range gi.db.Families {
		var p1, p2 sql.NullInt64
		var handles [2]string
		for i, r := range []*gramps.Ref{f.Father, f.Mother} {
			if r == nil {
				continue
			}
			id, ok := gi.persons[r.Handle]
			if !ok {
				gi.brokenRef("family "+f.ID, "a partner")
				continue
			}
			handles[i] = r.Handle
			if i == 0 {
				p1 = sql.NullInt64{Int64: id, Valid: true}
			} else {
				p2 = sql.NullInt64{Int64: id, Valid: true}
			}
			gi.mapped("family.partner")
		}
		if p1.Valid && p2.Valid && p1.Int64 == p2.Int64 {
			p2, handles[1] = sql.NullInt64{}, ""
		}
		union, ok := grampsFamilyRelations[f.Relation.Type]
		if !ok {
			union = "unknown"
		}
		gi.private("family", f.Private)
		if len(f.Tags) > 0 {
			gi.tag("family.tagref", TagDropped, "GoTree has no tags")
		}
		for range f.LDS {
			gi.tag("family.lds_ord", TagDropped, "GoTree has no LDS ordinances")
		}
		notes := gi.noteTexts("family", f.Notes)
		res, err := gi.tx.ExecContext(ctx, `
			INSERT INTO families (tree_id, partner1_id, partner2_id, union_type, notes, gedcom_xref, created_at, updated_at, created_by, updated_by)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			gi.a.TreeID, p1, p2, union, joinNotes(notes), f.ID, gi.now, gi.now, gi.by(), gi.by())
		if err != nil {
			return err
		}
		fid, _ := res.LastInsertId()
		gi.families[f.Handle] = fid
		gi.partners[f.Handle] = handles
		gi.report.Counts["families"]++
		gi.mapped("family")

		for i, c := range f.Children {
			cid, ok := gi.persons[c.Handle]
			if !ok {
				gi.brokenRef("family "+f.ID, "a child")
				continue
			}
			if (p1.Valid && cid == p1.Int64) || (p2.Valid && cid == p2.Int64) {
				gi.report.BrokenReferences = append(gi.report.BrokenReferences,
					fmt.Sprintf("family %s has a partner as its child; the child link was skipped", f.ID))
				continue
			}
			if _, err := gi.tx.ExecContext(ctx, `
				INSERT OR IGNORE INTO family_children (family_id, child_id, relation_partner1, relation_partner2, sort_order)
				VALUES (?, ?, ?, ?, ?)`, fid, cid, childRelation(c.FatherRelation), childRelation(c.MotherRelation), i); err != nil {
				return err
			}
			gi.mapped("family.childref")
			if len(c.Cites) > 0 || len(c.Notes) > 0 {
				gi.tag("family.childref.citationref", TagDropped, "GoTree cites the family, not a child's link to it")
			}
		}
		if err := gi.cite(ctx, "family", f.Cites, "family", fid); err != nil {
			return err
		}
		order := len(f.EventRefs)
		for _, at := range f.Attributes {
			if err := gi.fact(ctx, "family", at, sql.NullInt64{}, sql.NullInt64{Int64: fid, Valid: true}, order); err != nil {
				return err
			}
			order++
		}
		gi.objects("family", f.Objects, "family", fid, "")
	}
	return nil
}

// grampsEventTags maps Gramps event types to GEDCOM tags; other types
// become an EVEN with the type as its label.
var grampsEventTags = map[string]string{
	"Birth": "BIRT", "Death": "DEAT", "Burial": "BURI", "Cremation": "CREM", "Baptism": "BAPM",
	"Christening": "CHR", "Adult Christening": "CHRA", "Adopted": "ADOP", "Bar Mitzvah": "BARM",
	"Bas Mitzvah": "BASM", "Blessing": "BLES", "Confirmation": "CONF", "First Communion": "FCOM",
	"Ordination": "ORDN", "Naturalization": "NATU", "Emigration": "EMIG", "Immigration": "IMMI",
	"Census": "CENS", "Probate": "PROB", "Will": "WILL", "Graduation": "GRAD", "Retirement": "RETI",
	"Military Service": "_MILT", "Occupation": "OCCU", "Education": "EDUC", "Religion": "RELI",
	"Residence": "RESI", "Nobility Title": "TITL", "Number of Marriages": "NMR", "Property": "PROP",
	"Marriage": "MARR", "Divorce": "DIV", "Divorce Filing": "DIVF", "Engagement": "ENGA",
	"Marriage Banns": "MARB", "Marriage Contract": "MARC", "Marriage License": "MARL",
	"Marriage Settlement": "MARS", "Annulment": "ANUL",
}

var grampsRoles = map[string]string{
	"clergy": "clergy", "celebrant": "officiant", "bride": "spouse", "groom": "spouse", "witness": "witness",
	"informant": "informant", "godparent": "godparent", "godfather": "godparent", "godmother": "godparent",
	"pate": "godparent", "patin": "godparent", "pate/patin": "godparent", "father": "parent", "mother": "parent",
	"parent": "parent", "child": "child", "friend": "friend", "neighbor": "neighbor", "neighbour": "neighbor",
}

type grampsEventRef struct {
	ref    gramps.EventRef
	person string
	family string
	order  int
}

func (gi *grampsImporter) eventRecords(ctx context.Context) error {
	refs := map[string][]grampsEventRef{}
	for _, p := range gi.db.People {
		for i, r := range p.EventRefs {
			refs[r.Handle] = append(refs[r.Handle], grampsEventRef{ref: r, person: p.Handle, order: i})
		}
	}
	for _, f := range gi.db.Families {
		for i, r := range f.EventRefs {
			refs[r.Handle] = append(refs[r.Handle], grampsEventRef{ref: r, family: f.Handle, order: i})
		}
	}
	known := map[string]bool{}
	for _, e := range gi.db.Events {
		known[e.Handle] = true
	}
	for handle, rs := range refs {
		if !known[handle] {
			for range rs {
				gi.brokenRef("an event reference", "an event")
			}
		}
	}

	for _, e := range gi.db.Events {
		rs := refs[e.Handle]
		owner := -1
		for i, r := range rs {
			if r.family != "" {
				owner = i
				break
			}
		}
		if owner < 0 {
			for i, r := range rs {
				if r.ref.Role == "Primary" || r.ref.Role == "" {
					owner = i
					break
				}
			}
		}
		if owner < 0 && len(rs) > 0 {
			owner = 0
		}
		if owner < 0 {
			gi.tag("event", TagDropped, "no person or family refers to it")
			continue
		}
		o := rs[owner]
		var person, family sql.NullInt64
		if o.family != "" {
			id, ok := gi.families[o.family]
			if !ok {
				continue
			}
			family = sql.NullInt64{Int64: id, Valid: true}
		} else {
			id, ok := gi.persons[o.person]
			if !ok {
				continue
			}
			person = sql.NullInt64{Int64: id, Valid: true}
		}

		typ, label := grampsEventTags[e.Type], ""
		if typ == "" || (family.Valid && !familyEventTagsIn[typ]) || (person.Valid && familyEventTypes[typ]) {
			typ, label = "EVEN", collapse(e.Type)
			if label == "" {
				label = "Event"
			}
		}
		description := collapse(e.Description)
		var notes []string
		if c := collapse(e.Cause); c != "" {
			if description == "" {
				description = c
			} else {
				notes = append(notes, "Cause: "+c)
			}
			gi.mapped("event.cause")
		}
		for _, at := range append(append([]gramps.Attribute{}, e.Attributes...), o.ref.Attributes...) {
			notes = append(notes, fmt.Sprintf("%s: %s", at.Type, at.Value))
			gi.mapped("event.attribute")
		}
		notes = append(notes, gi.noteTexts("event", e.Notes)...)
		notes = append(notes, gi.noteTexts("event.eventref", o.ref.Notes)...)
		var place sql.NullInt64
		if e.Place != nil {
			if id, ok := gi.places[e.Place.Handle]; ok {
				place = sql.NullInt64{Int64: id, Valid: true}
				gi.mapped("event.place")
			} else {
				gi.brokenRef("event "+e.ID, "a place")
			}
		}
		gi.private("event", e.Private)
		raw := gi.date("event "+e.ID, e.Date)
		eid, err := gi.insertEvent(ctx, typ, label, raw, place, description, joinNotes(notes), person, family, o.order)
		if err != nil {
			return err
		}
		gi.events[e.Handle] = eid
		gi.mapped("event")
		if err := gi.cite(ctx, "event", e.Cites, "event", eid); err != nil {
			return err
		}
		gi.objects("event", e.Objects, "event", eid, "")

		partners := gi.partners[o.family]
		for i, r := range rs {
			if i == owner || r.person == "" {
				continue
			}
			pid, ok := gi.persons[r.person]
			if !ok {
				continue
			}
			role, custom := grampsRole(r.ref.Role)
			if family.Valid && (r.person == partners[0] || r.person == partners[1]) &&
				(role == "spouse" || r.ref.Role == "Primary" || r.ref.Role == "Family" || r.ref.Role == "") {
				gi.mapped("event.eventref")
				continue
			}
			if _, err := gi.tx.ExecContext(ctx, `
				INSERT OR IGNORE INTO event_participants (event_id, person_id, role, custom_role) VALUES (?, ?, ?, ?)`,
				eid, pid, role, custom); err != nil {
				return err
			}
			gi.mapped("event.eventref")
		}
	}
	return nil
}

func grampsRole(role string) (string, string) {
	if r, ok := grampsRoles[strings.ToLower(strings.TrimSpace(role))]; ok {
		return r, ""
	}
	if role == "" || role == "Unknown" {
		return "other", "Unknown"
	}
	return "other", collapse(role)
}

func (gi *grampsImporter) insertEvent(ctx context.Context, typ, label, raw string, place sql.NullInt64, description, notes string, person, family sql.NullInt64, order int) (int64, error) {
	date, key, keyEnd, qual := parseDate(raw)
	res, err := gi.tx.ExecContext(ctx, `
		INSERT INTO events (tree_id, person_id, family_id, type, custom_label, date_raw, date, date_sort, date_sort_end,
			date_qualifier, place_id, description, notes, sort_order, created_at, updated_at, created_by, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		gi.a.TreeID, person, family, typ, label, raw, date, key, keyEnd, qual, place, description, notes, order,
		gi.now, gi.now, gi.by(), gi.by())
	if err != nil {
		return 0, err
	}
	gi.report.Counts["events"]++
	return res.LastInsertId()
}

// date turns a Gramps date into the GEDCOM date GoTree stores, counting
// those it cannot read.
func (gi *grampsImporter) date(owner string, d gramps.Date) string {
	raw, ok := grampsDate(d)
	if raw == "" {
		return ""
	}
	if date, _, _, _ := parseDate(raw); !ok || date == "" {
		gi.report.InvalidDates++
		if len(gi.report.InvalidDateExamples) < 10 {
			gi.report.InvalidDateExamples = append(gi.report.InvalidDateExamples, owner+": "+raw)
		}
	}
	return raw
}

var gedcomMonths = [...]string{"JAN", "FEB", "MAR", "APR", "MAY", "JUN", "JUL", "AUG", "SEP", "OCT", "NOV", "DEC"}

// grampsDay turns "1850-03-04", "1850-03" or "1850" into a GEDCOM date;
// Gramps writes unknown parts as 00 or ??.
func grampsDay(v, calendar string) (string, bool) {
	parts := strings.Split(strings.TrimSpace(v), "-")
	year, err := strconv.Atoi(parts[0])
	if err != nil || year <= 0 {
		return "", false
	}
	out := strconv.Itoa(year)
	if len(parts) > 1 {
		if m, err := strconv.Atoi(parts[1]); err == nil && m >= 1 && m <= 12 {
			out = gedcomMonths[m-1] + " " + out
			if len(parts) > 2 {
				if d, err := strconv.Atoi(parts[2]); err == nil && d >= 1 && d <= 31 {
					out = strconv.Itoa(d) + " " + out
				}
			}
		}
	}
	return calendar + out, true
}

func grampsDate(d gramps.Date) (string, bool) {
	calendar := func(format string) (string, bool) {
		switch format {
		case "", "Gregorian":
			return "", true
		case "Julian":
			return "@#DJULIAN@ ", true
		}
		return "", false
	}
	switch {
	case d.Val != nil:
		cal, ok := calendar(d.Val.Format)
		day, okDay := grampsDay(d.Val.Val, cal)
		if !ok || !okDay {
			return "(" + strings.TrimSpace(d.Val.Format+" "+d.Val.Val) + ")", false
		}
		switch d.Val.Type {
		case "before":
			return "BEF " + day, true
		case "after":
			return "AFT " + day, true
		case "about":
			return "ABT " + day, true
		case "from":
			return "FROM " + day, true
		case "to":
			return "TO " + day, true
		}
		switch d.Val.Quality {
		case "estimated":
			return "EST " + day, true
		case "calculated":
			return "CAL " + day, true
		}
		return day, true
	case d.Range != nil || d.Span != nil:
		r, from, to := d.Range, "BET ", " AND "
		if r == nil {
			r, from, to = d.Span, "FROM ", " TO "
		}
		cal, ok := calendar(r.Format)
		start, ok1 := grampsDay(r.Start, cal)
		stop, ok2 := grampsDay(r.Stop, cal)
		if !ok || !ok1 || !ok2 {
			return "(" + strings.TrimSpace(r.Format+" "+r.Start+" – "+r.Stop) + ")", false
		}
		return from + start + to + stop, true
	case d.Str != nil && strings.TrimSpace(d.Str.Val) != "":
		return "(" + strings.Trim(collapse(d.Str.Val), "()") + ")", true
	}
	return "", true
}

func (gi *grampsImporter) objects(owner string, refs []gramps.ObjRef, entityType string, entityID int64, person string) {
	for _, r := range refs {
		gi.mediaRefs = append(gi.mediaRefs, grampsMediaRef{ref: r, entityType: entityType, entityID: entityID, person: person})
		if r.Region != nil && person == "" {
			gi.tag(owner+".objref.region", TagDropped, "face tags are kept for people only")
		}
	}
}

func (gi *grampsImporter) media(ctx context.Context) error {
	media := map[string]int64{}
	images := map[string]bool{}
	for _, o := range gi.db.Objects {
		f, ok := gi.files[o.Handle]
		if !ok {
			line := o.ID + ": " + o.File.Src
			if o.File.Description != "" {
				line += " (" + o.File.Description + ")"
			}
			gi.report.MissingMedia = append(gi.report.MissingMedia, line)
			gi.tag("object", TagDropped, "the file was not in the upload, or GoTree cannot store its kind")
			continue
		}
		if f.OriginalName == "" {
			f.OriginalName = path.Base(gramps.CleanPath(o.File.Src))
		}
		id, created, err := gi.s.insertMedia(ctx, gi.tx, gi.a, f)
		if err != nil {
			return err
		}
		if created {
			title := collapse(o.File.Description)
			if title == "" {
				title = strings.TrimSuffix(f.OriginalName, extOf(f.OriginalName))
			}
			notes := gi.noteTexts("object", o.Notes)
			if _, err := gi.tx.ExecContext(ctx, `UPDATE media SET title = ?, date_raw = ?, description = ? WHERE id = ?`,
				title, gi.date("object "+o.ID, o.Date), joinNotes(notes), id); err != nil {
				return err
			}
			gi.report.Counts["media"]++
		}
		if len(o.Attributes) > 0 {
			gi.tag("object.attribute", TagDropped, "GoTree reads photo details from the file itself")
		}
		media[o.Handle] = id
		images[o.Handle] = f.Kind == "image"
		gi.mapped("object")
	}
	for _, mr := range gi.mediaRefs {
		id, ok := media[mr.ref.Handle]
		if !ok {
			continue
		}
		if err := insertMediaLink(ctx, gi.tx, id, MediaLinkInput{EntityType: mr.entityType, EntityID: mr.entityID}); err != nil {
			return err
		}
		gi.mapped(mr.entityType + ".objref")
		if mr.person == "" || !images[mr.ref.Handle] {
			continue
		}
		var region sql.NullInt64
		if r := mr.ref.Region; r != nil {
			reg := RegionInput{
				X: float64(r.X1) / 100, Y: float64(r.Y1) / 100,
				W: float64(r.X2-r.X1) / 100, H: float64(r.Y2-r.Y1) / 100,
			}
			if validRegion(reg) {
				res, err := gi.tx.ExecContext(ctx, `
					INSERT INTO media_regions (media_id, person_id, name, x, y, w, h, source) VALUES (?, ?, ?, ?, ?, ?, ?, 'manual')`,
					id, mr.entityID, gi.names[mr.person], reg.X, reg.Y, reg.W, reg.H)
				if err != nil {
					return err
				}
				rid, _ := res.LastInsertId()
				region = sql.NullInt64{Int64: rid, Valid: true}
				gi.mapped("person.objref.region")
			} else {
				gi.tag("person.objref.region", TagDropped, "the region lies outside the photo")
			}
		}
		// Gramps shows a person's first photo as their portrait.
		if _, err := gi.tx.ExecContext(ctx, `
			UPDATE persons SET portrait_media_id = ?, portrait_region_id = ? WHERE id = ? AND portrait_media_id IS NULL`,
			id, region, mr.entityID); err != nil {
			return err
		}
	}
	return nil
}
