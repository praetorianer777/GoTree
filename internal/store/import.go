package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/praetorianer777/gotree/internal/gedcom"
	"github.com/praetorianer777/gotree/internal/gendate"
)

// Import modes.
const (
	ImportIntoEmpty = "empty"
	ImportReplace   = "replace"
)

// ErrTreeNotEmpty is returned when importing into a tree that has data
// without asking to replace it.
var ErrTreeNotEmpty = errors.New("the tree already has people, families or sources")

// Tag outcomes in the import report.
const (
	TagMapped  = "mapped"
	TagKept    = "kept"
	TagDropped = "dropped"
)

// TagStat says what happened to one kind of GEDCOM line.
type TagStat struct {
	// Path is the tag with its context, e.g. "INDI.BIRT.DATE".
	Path    string `json:"path"`
	Count   int    `json:"count"`
	Outcome string `json:"outcome"`
	Reason  string `json:"reason,omitempty"`
}

// ImportReport describes what an import did.
type ImportReport struct {
	// Format is "gedcom" or "gramps".
	Format   string `json:"format"`
	Version  string `json:"version"`
	Encoding string `json:"encoding"`
	Source   string `json:"source"`
	// Counts holds the created records by kind.
	Counts   map[string]int   `json:"counts"`
	Tags     []TagStat        `json:"tags"`
	Warnings []gedcom.Warning `json:"warnings"`
	// InvalidDates are dates kept as written because they are not valid
	// GEDCOM; Examples shows a few.
	InvalidDates        int      `json:"invalidDates"`
	InvalidDateExamples []string `json:"invalidDateExamples"`
	BrokenReferences    []string `json:"brokenReferences"`
	// MissingMedia lists media whose files were not in the upload.
	MissingMedia []string `json:"missingMedia"`
	DurationMS   int64    `json:"durationMs"`
}

// keptNode is a GEDCOM line stored verbatim in extra_json, so an export can
// write it back.
type keptNode struct {
	Tag      string     `json:"t"`
	Value    string     `json:"v,omitempty"`
	Pointer  string     `json:"p,omitempty"`
	Children []keptNode `json:"c,omitempty"`
}

func toKept(n *gedcom.Node) keptNode {
	k := keptNode{Tag: n.Tag, Value: n.Value, Pointer: n.Pointer}
	for _, c := range n.Children {
		k.Children = append(k.Children, toKept(c))
	}
	return k
}

func extraJSON(kept []keptNode) string {
	if len(kept) == 0 {
		return "{}"
	}
	b, _ := json.Marshal(map[string][]keptNode{"gedcom": kept})
	return string(b)
}

var (
	personEventTags = map[string]bool{
		"BIRT": true, "CHR": true, "DEAT": true, "BURI": true, "CREM": true, "ADOP": true, "BAPM": true,
		"BARM": true, "BASM": true, "BLES": true, "CHRA": true, "CONF": true, "FCOM": true, "ORDN": true,
		"NATU": true, "EMIG": true, "IMMI": true, "CENS": true, "PROB": true, "WILL": true, "GRAD": true,
		"RETI": true, "EVEN": true, "_MILT": true, "_MIL": true,
	}
	attributeTags = map[string]bool{
		"OCCU": true, "EDUC": true, "RELI": true, "RESI": true, "TITL": true, "NATI": true, "CAST": true,
		"DSCR": true, "IDNO": true, "NCHI": true, "NMR": true, "PROP": true, "SSN": true, "FACT": true,
	}
	familyEventTagsIn = map[string]bool{
		"MARR": true, "DIV": true, "DIVF": true, "ENGA": true, "MARB": true, "MARC": true, "MARL": true,
		"MARS": true, "ANUL": true, "EVEN": true, "CENS": true, "RESI": true,
	}
	// Tags that GoTree replaces with its own data when exporting.
	droppedTags = map[string]string{
		"CHAN": "GoTree keeps its own change history",
		"RIN":  "a record number of the old program",
		"FAMS": "follows from the families",
	}
)

type importer struct {
	s      *Store
	tx     *sql.Tx
	a      Actor
	doc    *gedcom.Document
	now    string
	report *ImportReport
	tags   map[string]*TagStat

	persons  map[string]int64
	families map[string]int64
	sources  map[string]int64
	repos    map[string]int64
	// oldRepos are the archives the tree had before, by lower-case name.
	oldRepos map[string]int64
	notes    map[string]string
	places   map[string]int64
	// media maps OBJE records whose files came with the upload to the
	// media they became; files holds those files by OBJE xref.
	media map[string]int64
	files map[string]NewMedia
	// pedigree[child][family] is the FAMC.PEDI relation of a child.
	pedigree map[string]map[string]string
	deferred []deferredParticipant
	// storyLinks are _STORY pointers on people, families and events,
	// linked once the stories are read.
	storyLinks []deferredStoryLink

	insertPerson, insertEvent, insertName, insertFTS *sql.Stmt
}

type deferredStoryLink struct {
	entityType string
	entityID   int64
	node       *gedcom.Node
}

type deferredParticipant struct {
	eventID          int64
	xref             string
	role, customRole string
	notes            string
	line             int
}

func (im *importer) tag(path, outcome, reason string) {
	key := path + "|" + outcome
	t := im.tags[key]
	if t == nil {
		t = &TagStat{Path: path, Outcome: outcome, Reason: reason}
		im.tags[key] = t
	}
	t.Count++
}

func (im *importer) mapped(path string) { im.tag(path, TagMapped, "") }

func (im *importer) keep(path string, n *gedcom.Node, into *[]keptNode) {
	im.tag(path+"."+n.Tag, TagKept, "")
	*into = append(*into, toKept(n))
}

func (im *importer) broken(n *gedcom.Node, what string) {
	if len(im.report.BrokenReferences) < 50 {
		im.report.BrokenReferences = append(im.report.BrokenReferences,
			fmt.Sprintf("line %d: %s @%s@ does not exist", n.Line, what, n.Pointer))
	}
}

// ImportGEDCOM loads a parsed GEDCOM file into the actor's tree, in one
// transaction: either everything is imported or nothing.
func (s *Store) ImportGEDCOM(ctx context.Context, a Actor, doc *gedcom.Document, mode string) (ImportReport, error) {
	return s.ImportGEDCOMWithMedia(ctx, a, doc, nil, mode)
}

// ImportGEDCOMWithMedia imports a GEDCOM file that came with its media
// files, as in a GEDZIP archive: files holds the stored files by the xref
// of their OBJE record. With files nil, OBJE records are left out as for a
// plain GEDCOM file; otherwise an OBJE record without a file is reported
// as missing.
func (s *Store) ImportGEDCOMWithMedia(ctx context.Context, a Actor, doc *gedcom.Document, files map[string]NewMedia, mode string) (ImportReport, error) {
	started := s.Now()
	report := ImportReport{
		Format: "gedcom", Version: doc.Version, Encoding: doc.Encoding, Source: doc.Source,
		Counts: map[string]int{}, Warnings: doc.Warnings,
		InvalidDateExamples: []string{}, BrokenReferences: []string{}, MissingMedia: []string{},
	}
	if report.Warnings == nil {
		report.Warnings = []gedcom.Warning{}
	}
	err := s.importInto(ctx, a, mode, &report, func(tx *sql.Tx) error {
		im := &importer{
			s: s, tx: tx, a: a, doc: doc, now: s.now(), report: &report, tags: map[string]*TagStat{},
			persons: map[string]int64{}, families: map[string]int64{}, sources: map[string]int64{},
			repos: map[string]int64{}, notes: map[string]string{}, places: map[string]int64{},
			pedigree: map[string]map[string]string{}, media: map[string]int64{}, files: files, oldRepos: map[string]int64{},
		}
		if err := im.prepare(ctx); err != nil {
			return err
		}
		defer im.close()
		return im.run(ctx)
	})
	report.DurationMS = s.Now().Sub(started).Milliseconds()
	return report, err
}

// CheckImportMode fails unless mode is a valid import mode the actor may
// use. A replace deletes the whole tree first, living people and other
// people's stories included, so a token needs the private flag for it and
// must not be limited to its own content.
func CheckImportMode(a Actor, mode string) error {
	if mode != ImportIntoEmpty && mode != ImportReplace {
		return &ValidationError{Fields: map[string]string{"mode": "must be empty or replace"}}
	}
	if mode == ImportReplace && a.Token != nil {
		if a.Token.OwnContentOnly {
			return ErrNotOwnContent
		}
		if !a.Token.Private {
			return ErrNeedsPrivate
		}
	}
	return nil
}

// CheckImport refuses an import the actor may not run or the tree cannot
// take, with the errors the import itself would return. Handlers call it
// before reading an upload, so that an import bound to fail costs nothing;
// the import checks again in its transaction.
func (s *Store) CheckImport(ctx context.Context, a Actor, mode string) error {
	if err := CheckImportMode(a, mode); err != nil {
		return err
	}
	if mode == ImportReplace {
		return nil
	}
	return checkTreeEmpty(ctx, s.DB, a.TreeID)
}

func checkTreeEmpty(ctx context.Context, q queryer, treeID int64) error {
	var n int
	if err := q.QueryRowContext(ctx, `
		SELECT (SELECT count(*) FROM persons WHERE tree_id = ?) + (SELECT count(*) FROM families WHERE tree_id = ?)
			+ (SELECT count(*) FROM sources WHERE tree_id = ?)`, treeID, treeID, treeID).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return ErrTreeNotEmpty
	}
	return nil
}

// importInto runs an import in one transaction: it checks the mode, empties
// the tree for a replace, and records the import in the change log.
func (s *Store) importInto(ctx context.Context, a Actor, mode string, report *ImportReport, run func(tx *sql.Tx) error) error {
	if err := CheckImportMode(a, mode); err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		if mode == ImportReplace {
			if err := clearTree(ctx, tx, a.TreeID); err != nil {
				return err
			}
		} else if err := checkTreeEmpty(ctx, tx, a.TreeID); err != nil {
			return err
		}
		if err := run(tx); err != nil {
			return err
		}
		summary, _ := json.Marshal(map[string]any{"source": report.Source, "version": report.Version, "counts": report.Counts})
		_, err := tx.ExecContext(ctx, `
			INSERT INTO change_log (tree_id, user_id, token_name, entity_type, entity_id, action, after_json, at)
			VALUES (?, ?, ?, 'import', ?, 'create', ?, ?)`, a.TreeID, nullID(a.UserID), a.tokenName(), a.TreeID, string(summary), s.now())
		return err
	})
}

// clearTree removes the genealogy data of a tree. Media stay, without
// their links.
func clearTree(ctx context.Context, tx *sql.Tx, treeID int64) error {
	for _, q := range []string{
		`DELETE FROM persons_fts WHERE rowid IN (SELECT id FROM persons WHERE tree_id = ?)`,
		`DELETE FROM events WHERE tree_id = ?`,
		`DELETE FROM families WHERE tree_id = ?`,
		`UPDATE persons SET portrait_media_id = NULL, portrait_region_id = NULL WHERE tree_id = ?`,
		`DELETE FROM heirlooms WHERE tree_id = ?`,
		`DELETE FROM stories WHERE tree_id = ?`,
		`DELETE FROM persons WHERE tree_id = ?`,
		`DELETE FROM citations WHERE tree_id = ?`,
		`DELETE FROM sources WHERE tree_id = ?`,
		`DELETE FROM repositories WHERE tree_id = ?`,
		// Places reference their parents (ON DELETE RESTRICT), so the links
		// go first.
		`UPDATE places SET parent_id = NULL WHERE tree_id = ?`,
		`DELETE FROM places WHERE tree_id = ?`,
	} {
		if _, err := tx.ExecContext(ctx, q, treeID); err != nil {
			return err
		}
	}
	return nil
}

func (im *importer) prepare(ctx context.Context) error {
	var err error
	if im.insertPerson, err = im.tx.PrepareContext(ctx, `
		INSERT INTO persons (tree_id, given_names, surname, name_prefix, name_suffix, nickname, sex, notes, gedcom_xref,
			extra_json, created_at, updated_at, created_by, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`); err != nil {
		return err
	}
	if im.insertEvent, err = im.tx.PrepareContext(ctx, `
		INSERT INTO events (tree_id, person_id, family_id, type, custom_label, date_raw, date, date_sort, date_sort_end,
			date_qualifier, place_id, description, notes, status, status_reason, sort_order, extra_json,
			created_at, updated_at, created_by, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`); err != nil {
		return err
	}
	if im.insertName, err = im.tx.PrepareContext(ctx, `
		INSERT INTO person_names (person_id, type, given_names, surname, name_prefix, name_suffix, nickname, status, status_reason, sort_order)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`); err != nil {
		return err
	}
	// A tree imported into may hold places and archives already (an
	// "empty" tree has no people, families or sources); the import uses
	// them instead of adding the same ones again.
	rows, err := im.tx.QueryContext(ctx, `SELECT id, coalesce(parent_id, 0), name FROM places WHERE tree_id = ?`, im.a.TreeID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id, parent int64
		var name string
		if err := rows.Scan(&id, &parent, &name); err != nil {
			rows.Close()
			return err
		}
		im.places[placeKey(parent, name)] = id
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	rows, err = im.tx.QueryContext(ctx, `SELECT id, name FROM repositories WHERE tree_id = ? ORDER BY id DESC`, im.a.TreeID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			rows.Close()
			return err
		}
		im.oldRepos[strings.ToLower(name)] = id
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	im.insertFTS, err = im.tx.PrepareContext(ctx, `INSERT INTO persons_fts (rowid, names) VALUES (?, ?)`)
	return err
}

func (im *importer) close() {
	for _, st := range []*sql.Stmt{im.insertPerson, im.insertEvent, im.insertName, im.insertFTS} {
		if st != nil {
			st.Close()
		}
	}
}

func (im *importer) run(ctx context.Context) error {
	byTag := map[string][]*gedcom.Node{}
	for _, r := range im.doc.Records {
		byTag[r.Tag] = append(byTag[r.Tag], r)
	}

	for _, r := range append(byTag["NOTE"], byTag["SNOTE"]...) {
		if r.Xref != "" {
			im.notes[r.Xref] = r.Value
			im.mapped(r.Tag)
		}
	}
	for _, r := range byTag["REPO"] {
		if err := im.repository(ctx, r); err != nil {
			return err
		}
	}
	for _, r := range byTag["OBJE"] {
		if err := im.mediaRecord(ctx, r); err != nil {
			return err
		}
	}
	for _, r := range byTag["SOUR"] {
		if err := im.source(ctx, r); err != nil {
			return err
		}
	}
	// Child relations are written on the child (FAMC.PEDI) but needed when
	// the family is imported.
	for _, r := range byTag["INDI"] {
		for _, famc := range r.All("FAMC") {
			if pedi := famc.Text("PEDI"); pedi != "" && famc.Pointer != "" {
				if im.pedigree[r.Xref] == nil {
					im.pedigree[r.Xref] = map[string]string{}
				}
				im.pedigree[r.Xref][famc.Pointer] = pedi
			}
		}
	}
	for _, r := range byTag["INDI"] {
		if err := im.person(ctx, r); err != nil {
			return err
		}
	}
	for _, r := range byTag["FAM"] {
		if err := im.family(ctx, r); err != nil {
			return err
		}
	}
	for _, r := range byTag["_HEIRLOOM"] {
		if err := im.heirloom(ctx, r); err != nil {
			return err
		}
	}
	stories := map[string]int64{}
	for _, r := range byTag["_STORY"] {
		id, err := im.story(ctx, r)
		if err != nil {
			return err
		}
		stories[r.Xref] = id
	}
	if err := im.linkStories(ctx, stories); err != nil {
		return err
	}
	for _, p := range im.deferred {
		pid, ok := im.persons[p.xref]
		if !ok {
			im.broken(&gedcom.Node{Line: p.line, Pointer: p.xref}, "the associated person")
			continue
		}
		if _, err := im.tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO event_participants (event_id, person_id, role, custom_role, notes) VALUES (?, ?, ?, ?, ?)`,
			p.eventID, pid, p.role, p.customRole, p.notes); err != nil {
			return err
		}
	}
	for tag, recs := range byTag {
		switch tag {
		case "INDI", "FAM", "SOUR", "REPO", "NOTE", "SNOTE", "_HEIRLOOM", "_STORY":
		case "SUBM", "SUBN":
			for range recs {
				im.tag(tag, TagDropped, "GoTree writes its own submitter")
			}
		case "OBJE":
			for _, r := range recs {
				if _, ok := im.media[r.Xref]; !ok {
					im.tag(tag, TagDropped, "media files are not part of a GEDCOM file; upload them in GoTree or import a GEDZIP archive")
				}
			}
		default:
			for range recs {
				im.tag(tag, TagDropped, "unknown record type")
			}
		}
	}

	im.report.Tags = sortedTags(im.tags)
	return nil
}

func sortedTags(tags map[string]*TagStat) []TagStat {
	stats := make([]TagStat, 0, len(tags))
	for _, t := range tags {
		stats = append(stats, *t)
	}
	sort.Slice(stats, func(i, j int) bool {
		if stats[i].Outcome != stats[j].Outcome {
			return stats[i].Outcome > stats[j].Outcome
		}
		return stats[i].Path < stats[j].Path
	})
	return stats
}

func (im *importer) noteText(n *gedcom.Node) string {
	if n.Pointer != "" {
		text, ok := im.notes[n.Pointer]
		if !ok {
			im.broken(n, "the note")
		}
		return text
	}
	return n.Value
}

func joinNotes(notes []string) string {
	var kept []string
	for _, n := range notes {
		if n = strings.TrimSpace(n); n != "" {
			kept = append(kept, n)
		}
	}
	return strings.Join(kept, "\n\n")
}

func (im *importer) repository(ctx context.Context, r *gedcom.Node) error {
	var kept []keptNode
	var notes []string
	name, address, url := "", "", ""
	for _, c := range r.Children {
		switch c.Tag {
		case "NAME":
			name = c.Value
			im.mapped("REPO.NAME")
		case "ADDR":
			address = flattenAddress(c)
			im.mapped("REPO.ADDR")
		case "WWW", "_URL", "URL":
			if url == "" {
				url = c.Value
				im.mapped("REPO." + c.Tag)
			} else {
				im.keep("REPO", c, &kept)
			}
		case "NOTE", "SNOTE":
			notes = append(notes, im.noteText(c))
			im.mapped("REPO." + c.Tag)
		default:
			im.other("REPO", c, &kept)
		}
	}
	if strings.TrimSpace(name) == "" {
		name = "Repository " + r.Xref
	}
	url, note := repositoryURL(url)
	if note != "" {
		notes = append(notes, note)
	}
	if existing, ok := im.oldRepos[strings.ToLower(name)]; ok {
		// The archive was there before the import; what the file adds fills
		// only what it leaves empty.
		if _, err := im.tx.ExecContext(ctx, `
			UPDATE repositories SET address = CASE WHEN address = '' THEN ? ELSE address END,
				url = CASE WHEN url = '' THEN ? ELSE url END, notes = CASE WHEN notes = '' THEN ? ELSE notes END
			WHERE id = ?`, address, url, joinNotes(notes), existing); err != nil {
			return err
		}
		im.repos[r.Xref] = existing
		im.mapped("REPO")
		return nil
	}
	res, err := im.tx.ExecContext(ctx, `
		INSERT INTO repositories (tree_id, name, address, url, notes, gedcom_xref, extra_json, created_at, updated_at, created_by, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		im.a.TreeID, name, address, url, joinNotes(notes), r.Xref, extraJSON(kept), im.now, im.now, nullID(im.a.UserID), nullID(im.a.UserID))
	if err != nil {
		return err
	}
	im.repos[r.Xref], _ = res.LastInsertId()
	im.report.Counts["repositories"]++
	im.mapped("REPO")
	return nil
}

// repositoryURL makes an imported repository address into what the API
// accepts: http(s) as is, a bare host with https:// in front. Anything
// with another scheme, such as javascript:, goes to the notes instead.
func repositoryURL(raw string) (url, note string) {
	url = strings.TrimSpace(raw)
	lower := strings.ToLower(url)
	switch {
	case url == "":
		return "", ""
	case strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://"):
		return url, ""
	}
	if i := strings.IndexAny(url, ":/"); i >= 0 && url[i] == ':' && !strings.Contains(url[:i], ".") {
		return "", "Link: " + url
	}
	return "https://" + url, ""
}

func flattenAddress(n *gedcom.Node) string {
	parts := []string{n.Value}
	for _, tag := range []string{"ADR1", "ADR2", "ADR3", "POST", "CITY", "STAE", "CTRY"} {
		parts = append(parts, n.Text(tag))
	}
	var out []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" && !containsLine(out, p) {
			out = append(out, p)
		}
	}
	return strings.Join(out, "\n")
}

// containsLine reports whether s is already written in lines, as a line
// of its own or as whole words in one ("06108 Halle" has the city Halle;
// "Hallesche Str. 5" does not).
func containsLine(lines []string, s string) bool {
	for _, l := range lines {
		for _, line := range strings.Split(l, "\n") {
			for i := 0; ; {
				j := strings.Index(line[i:], s)
				if j < 0 {
					break
				}
				start, end := i+j, i+j+len(s)
				if wordEdge(line, start) && wordEdge(line, end) {
					return true
				}
				i = start + 1
			}
		}
	}
	return false
}

// wordEdge reports whether byte offset i of s is not inside a word.
func wordEdge(s string, i int) bool {
	before, _ := utf8.DecodeLastRuneInString(s[:i])
	after, _ := utf8.DecodeRuneInString(s[i:])
	isWord := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	return !isWord(before) || !isWord(after)
}

// other files an unmapped line: known noise is dropped, everything else
// kept verbatim.
func (im *importer) other(ctx string, c *gedcom.Node, kept *[]keptNode) {
	if im.isMediaRef(c) {
		return // linked by linkMedia
	}
	if reason, ok := droppedTags[c.Tag]; ok {
		im.tag(ctx+"."+c.Tag, TagDropped, reason)
		return
	}
	im.keep(ctx, c, kept)
}

func (im *importer) source(ctx context.Context, r *gedcom.Node) error {
	var kept []keptNode
	var notes []string
	title, abbr, author, publ, callNumber := "", "", "", "", ""
	var repoID sql.NullInt64
	for _, c := range r.Children {
		switch c.Tag {
		case "TITL":
			title = c.Value
			im.mapped("SOUR.TITL")
		case "ABBR":
			abbr = c.Value
			im.mapped("SOUR.ABBR")
		case "AUTH":
			author = c.Value
			im.mapped("SOUR.AUTH")
		case "PUBL":
			publ = c.Value
			im.mapped("SOUR.PUBL")
		case "TEXT":
			notes = append(notes, c.Value)
			im.mapped("SOUR.TEXT")
		case "NOTE", "SNOTE":
			notes = append(notes, im.noteText(c))
			im.mapped("SOUR." + c.Tag)
		case "REPO":
			if id, ok := im.repos[c.Pointer]; ok && !repoID.Valid {
				repoID = sql.NullInt64{Int64: id, Valid: true}
				callNumber = c.Text("CALN")
				im.mapped("SOUR.REPO")
			} else if c.Pointer == "" && c.Value != "" {
				im.keep("SOUR", c, &kept)
			} else if !ok {
				im.broken(c, "the repository")
			} else {
				im.keep("SOUR", c, &kept)
			}
		default:
			im.other("SOUR", c, &kept)
		}
	}
	if title == "" {
		title = abbr
	}
	if title == "" {
		title = "Source " + r.Xref
	}
	id, err := im.createSource(ctx, title, author, publ, callNumber, joinNotes(notes), repoID, r.Xref, kept)
	if err != nil {
		return err
	}
	im.sources[r.Xref] = id
	im.mapped("SOUR")
	return im.linkMedia(ctx, "SOUR", r, "source", id)
}

func (im *importer) createSource(ctx context.Context, title, author, publ, call, notes string, repo sql.NullInt64, xref string, kept []keptNode) (int64, error) {
	res, err := im.tx.ExecContext(ctx, `
		INSERT INTO sources (tree_id, repository_id, call_number, title, author, publication, notes, gedcom_xref, extra_json,
			created_at, updated_at, created_by, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		im.a.TreeID, repo, call, collapse(title), author, publ, notes, xref, extraJSON(kept), im.now, im.now,
		nullID(im.a.UserID), nullID(im.a.UserID))
	if err != nil {
		return 0, err
	}
	im.report.Counts["sources"]++
	return res.LastInsertId()
}

// citation imports a SOUR line under a person, name, event or family.
func (im *importer) citation(ctx context.Context, ctxPath string, c *gedcom.Node, entityType string, entityID int64) error {
	sourceID, ok := im.sources[c.Pointer]
	var kept []keptNode
	if c.Pointer == "" {
		// GEDCOM 5.5 allowed sources written inline; each becomes a source.
		if strings.TrimSpace(c.Value) == "" {
			return nil
		}
		id, err := im.createSource(ctx, truncate(c.Value, 200), "", "", "", c.Value, sql.NullInt64{}, "", nil)
		if err != nil {
			return err
		}
		sourceID, ok = id, true
	}
	if !ok {
		im.broken(c, "the source")
		return nil
	}
	page, text := "", ""
	var notes []string
	var quality sql.NullInt64
	for _, sub := range c.Children {
		switch sub.Tag {
		case "PAGE":
			page = sub.Value
			im.mapped(ctxPath + ".SOUR.PAGE")
		case "QUAY":
			if q, err := strconv.Atoi(strings.TrimSpace(sub.Value)); err == nil && q >= 0 && q <= 3 {
				quality = sql.NullInt64{Int64: int64(q), Valid: true}
				im.mapped(ctxPath + ".SOUR.QUAY")
			} else {
				im.keep(ctxPath+".SOUR", sub, &kept)
			}
		case "DATA":
			if t := sub.Text("TEXT"); t != "" {
				text = t
				im.mapped(ctxPath + ".SOUR.DATA.TEXT")
			}
			for _, d := range sub.Children {
				if d.Tag != "TEXT" {
					im.keep(ctxPath+".SOUR.DATA", d, &kept)
				}
			}
		case "TEXT":
			text = sub.Value
			im.mapped(ctxPath + ".SOUR.TEXT")
		case "NOTE", "SNOTE":
			notes = append(notes, im.noteText(sub))
			im.mapped(ctxPath + ".SOUR." + sub.Tag)
		default:
			im.other(ctxPath+".SOUR", sub, &kept)
		}
	}
	res, err := im.tx.ExecContext(ctx, `
		INSERT INTO citations (tree_id, source_id, page, quality, text, notes, extra_json, created_at, updated_at, created_by, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		im.a.TreeID, sourceID, page, quality, text, joinNotes(notes), extraJSON(kept), im.now, im.now,
		nullID(im.a.UserID), nullID(im.a.UserID))
	if err != nil {
		return err
	}
	cid, _ := res.LastInsertId()
	if _, err := im.tx.ExecContext(ctx, `
		INSERT OR IGNORE INTO citation_links (citation_id, entity_type, entity_id) VALUES (?, ?, ?)`, cid, entityType, entityID); err != nil {
		return err
	}
	im.report.Counts["citations"]++
	im.mapped(ctxPath + ".SOUR")
	return nil
}

// parsedName splits a GEDCOM name "Given /Surname/ Suffix" and applies the
// GIVN/SURN/… parts, which win over the slashes.
type parsedName struct {
	given, surname, prefix, suffix, nickname, nameType string
	status, statusReason                               string
	// stat is the _STAT line, for a name that has no status of its own.
	stat      *gedcom.Node
	notes     []string
	citations []*gedcom.Node
}

func (im *importer) name(n *gedcom.Node, kept *[]keptNode, ctx string) parsedName {
	var p parsedName
	v := n.Value
	if i := strings.Index(v, "/"); i >= 0 {
		p.given = strings.TrimSpace(v[:i])
		rest := v[i+1:]
		if j := strings.Index(rest, "/"); j >= 0 {
			p.surname = strings.TrimSpace(rest[:j])
			p.suffix = strings.TrimSpace(rest[j+1:])
		} else {
			p.surname = strings.TrimSpace(rest)
		}
	} else {
		p.given = strings.TrimSpace(v)
	}
	spfx := ""
	for _, c := range n.Children {
		switch c.Tag {
		case "GIVN":
			p.given = c.Value
		case "SURN":
			p.surname = c.Value
		case "NPFX":
			p.prefix = c.Value
		case "NSFX":
			p.suffix = c.Value
		case "NICK":
			p.nickname = c.Value
		case "SPFX":
			spfx = c.Value
		case "TYPE":
			p.nameType = c.Value
			// GEDCOM 7 names a type it has no word for, such as religious,
			// in the phrase of OTHER.
			if ph := c.Text("PHRASE"); ph != "" && strings.EqualFold(strings.TrimSpace(c.Value), "OTHER") {
				p.nameType = ph
				im.mapped(ctx + ".NAME.TYPE.PHRASE")
			}
		case "_STAT":
			st, reason, ok := im.factStatus(c)
			if !ok {
				im.other(ctx+".NAME", c, kept)
				continue
			}
			p.status, p.statusReason, p.stat = st, reason, c
			continue // mapped or kept by the caller
		case "NOTE", "SNOTE":
			p.notes = append(p.notes, im.noteText(c))
		case "SOUR":
			p.citations = append(p.citations, c)
			continue // mapped by citation
		default:
			im.other(ctx+".NAME", c, kept)
			continue
		}
		im.mapped(ctx + ".NAME." + c.Tag)
	}
	if spfx != "" && !strings.HasPrefix(p.surname, spfx) {
		p.surname = strings.TrimSpace(spfx + " " + p.surname)
	}
	p.given, p.surname = collapse(p.given), collapse(p.surname)
	return p
}

// factStatus reads a _STAT line: disputed or disproven, with the reason
// in its NOTE.
func (im *importer) factStatus(n *gedcom.Node) (status, reason string, ok bool) {
	st := strings.ToLower(strings.TrimSpace(n.Value))
	if st != StatusDisputed && st != StatusDisproven {
		return "", "", false
	}
	var notes []string
	for _, c := range n.Children {
		if c.Tag == "NOTE" || c.Tag == "SNOTE" {
			notes = append(notes, im.noteText(c))
		}
	}
	return st, joinNotes(notes), true
}

func nameType(gedcomType, tag string) string {
	if tag == "_MARNM" {
		return "married"
	}
	switch strings.ToLower(strings.TrimSpace(gedcomType)) {
	case "birth", "maiden":
		return "birth"
	case "married":
		return "married"
	case "aka", "alias", "also known as", "nickname":
		return "aka"
	case "immigrant":
		return "immigrant"
	case "religious":
		return "religious"
	default:
		return "other"
	}
}

func (im *importer) person(ctx context.Context, r *gedcom.Node) error {
	var kept []keptNode
	var notes []string
	var primary *parsedName
	var others []parsedName
	sex := "U"
	var events, citations, assos []*gedcom.Node

	for _, c := range r.Children {
		switch {
		case c.Tag == "NAME":
			p := im.name(c, &kept, "INDI")
			// Names have no notes of their own in GoTree; they go to the
			// person's, naming the other name they are about.
			for _, n := range p.notes {
				if primary != nil {
					n = fmt.Sprintf("%s: %s", strings.TrimSpace(c.Value), n)
				}
				notes = append(notes, n)
			}
			if primary == nil {
				primary = &p
				// GoTree keeps no status on the main name.
				if p.stat != nil {
					im.keep("INDI.NAME", p.stat, &kept)
				}
			} else {
				p.nameType = nameType(p.nameType, c.Tag)
				others = append(others, p)
			}
			im.mapped("INDI.NAME")
		case c.Tag == "_MARNM":
			// Ancestry's married name: "1 _MARNM Schmidt" or "/Schmidt/".
			p := parsedName{surname: strings.Trim(strings.TrimSpace(c.Value), "/"), nameType: "married"}
			others = append(others, p)
			im.mapped("INDI._MARNM")
		case c.Tag == "SEX":
			switch v := strings.ToUpper(strings.TrimSpace(c.Value)); v {
			case "M", "F", "X", "U":
				sex = v
			}
			im.mapped("INDI.SEX")
		case personEventTags[c.Tag] || attributeTags[c.Tag]:
			events = append(events, c)
		case c.Tag == "NOTE" || c.Tag == "SNOTE":
			notes = append(notes, im.noteText(c))
			im.mapped("INDI." + c.Tag)
		case c.Tag == "SOUR":
			citations = append(citations, c)
		case c.Tag == "ASSO" && sharedEventRela.MatchString(c.Text("RELA")):
			assos = append(assos, c)
		case c.Tag == "_STORY" && c.Pointer != "":
			// Linked once the person exists, by deferStories.
		case c.Tag == "FAMC":
			if _, ok := im.doc.RecordByXref(c.Pointer); !ok && c.Pointer != "VOID" {
				im.broken(c, "the family")
			}
			im.mapped("INDI.FAMC")
		default:
			im.other("INDI", c, &kept)
		}
	}
	if primary == nil {
		primary = &parsedName{}
	}
	res, err := im.insertPerson.ExecContext(ctx, im.a.TreeID, primary.given, primary.surname, primary.prefix, primary.suffix,
		primary.nickname, sex, joinNotes(notes), r.Xref, extraJSON(kept), im.now, im.now, nullID(im.a.UserID), nullID(im.a.UserID))
	if err != nil {
		return err
	}
	pid, _ := res.LastInsertId()
	im.persons[r.Xref] = pid
	im.report.Counts["persons"]++
	im.mapped("INDI")
	im.deferStories("INDI", r, "person", pid)

	allNames := []string{primary.given, primary.surname, primary.nickname}
	for i, n := range others {
		if n.given == "" && n.surname == "" && n.nickname == "" {
			citations = append(citations, n.citations...)
			continue
		}
		status := n.status
		if status == "" {
			status = StatusAccepted
		}
		res, err := im.insertName.ExecContext(ctx, pid, n.nameType, n.given, n.surname, n.prefix, n.suffix, n.nickname,
			status, n.statusReason, i)
		if err != nil {
			return err
		}
		if n.stat != nil {
			im.mapped("INDI.NAME._STAT")
		}
		nid, _ := res.LastInsertId()
		for _, c := range n.citations {
			if err := im.citation(ctx, "INDI.NAME", c, "name", nid); err != nil {
				return err
			}
		}
		allNames = append(allNames, n.given, n.surname, n.nickname)
	}
	if _, err := im.insertFTS.ExecContext(ctx, pid, strings.Join(allNames, " ")); err != nil {
		return err
	}
	for _, c := range primary.citations {
		if err := im.citation(ctx, "INDI.NAME", c, "person", pid); err != nil {
			return err
		}
	}
	for _, c := range citations {
		if err := im.citation(ctx, "INDI", c, "person", pid); err != nil {
			return err
		}
	}
	eventIDs := map[string][]int64{}
	for i, e := range events {
		id, err := im.event(ctx, "INDI", e, sql.NullInt64{Int64: pid, Valid: true}, sql.NullInt64{}, i)
		if err != nil {
			return err
		}
		eventIDs[e.Tag] = append(eventIDs[e.Tag], id)
	}
	if err := im.linkMedia(ctx, "INDI", r, "person", pid); err != nil {
		return err
	}
	return im.sharedParticipants(ctx, "INDI", assos, eventIDs, kept, `UPDATE persons SET extra_json = ? WHERE id = ?`, pid)
}

// sharedParticipants reads the participants of a record's events that
// GoTree writes in 5.5.1 as "ASSO @I2@ / RELA godparent (BAPM)" on the
// person or family; see participations. One whose event is not there is
// kept verbatim, which updates the record's stored lines.
func (im *importer) sharedParticipants(ctx context.Context, path string, assos []*gedcom.Node, eventIDs map[string][]int64,
	kept []keptNode, updateExtra string, id int64) error {
	before := len(kept)
	for _, asso := range assos {
		m := sharedEventRela.FindStringSubmatch(asso.Text("RELA"))
		nth := 1
		if m[4] != "" {
			nth, _ = strconv.Atoi(m[4])
		}
		ids := eventIDs[m[3]]
		if nth < 1 || nth > len(ids) {
			im.keep(path, asso, &kept)
			continue
		}
		var notes []string
		for _, c := range asso.Children {
			if c.Tag == "NOTE" || c.Tag == "SNOTE" {
				notes = append(notes, im.noteText(c))
			}
		}
		im.deferred = append(im.deferred, deferredParticipant{eventID: ids[nth-1], xref: asso.Pointer, role: m[1],
			customRole: m[2], notes: joinNotes(notes), line: asso.Line})
		im.mapped(path + ".ASSO")
	}
	if len(kept) == before {
		return nil
	}
	_, err := im.tx.ExecContext(ctx, updateExtra, extraJSON(kept), id)
	return err
}

var sharedEventRela = regexp.MustCompile(`^(head|spouse|child|parent|sibling|relative|witness|godparent|informant|officiant|clergy|friend|neighbor|other)(?:: (.+?))? \(([A-Z_][A-Z0-9_]*)(?: ([0-9]+))?\)$`)

var assoRoles = map[string]string{
	"CHIL": "child", "CLERGY": "clergy", "FATH": "parent", "FRIEND": "friend", "GODP": "godparent", "HUSB": "spouse",
	"MOTH": "parent", "NGHBR": "neighbor", "OFFICIATOR": "officiant", "PARENT": "parent", "SPOU": "spouse",
	"WIFE": "spouse", "WITN": "witness", "OTHER": "other",
}

// assoRole reads the ROLE of a GEDCOM 7 ASSO. OTHER takes its phrase: one
// of GoTree's roles GEDCOM 7 has no word for, such as informant, or a
// custom role.
func assoRole(a *gedcom.Node) (role, custom string) {
	rn := a.First("ROLE")
	if rn == nil {
		return "other", ""
	}
	if r, ok := assoRoles[strings.ToUpper(strings.TrimSpace(rn.Value))]; ok && r != "other" {
		return r, ""
	}
	ph := strings.TrimSpace(rn.Text("PHRASE"))
	if oneOf(strings.ToLower(ph), participantRoles...) {
		return strings.ToLower(ph), ""
	}
	return "other", ph
}

func (im *importer) event(ctx context.Context, owner string, e *gedcom.Node, personID, familyID sql.NullInt64, order int) (int64, error) {
	path := owner + "." + e.Tag
	var kept []keptNode
	var notes []string
	var citations []*gedcom.Node
	typ := e.Tag
	if typ == "_MIL" {
		typ = "_MILT"
	}
	label, description, dateRaw := "", "", ""
	status, statusReason := StatusAccepted, ""
	var placeID sql.NullInt64
	if attributeTags[e.Tag] || (e.Value != "" && e.Value != "Y") {
		description = e.Value
	}
	var assos []*gedcom.Node
	for _, c := range e.Children {
		switch c.Tag {
		case "DATE":
			dateRaw = c.Value
			if c.Text("PHRASE") != "" {
				dateRaw = dateText(c)
				im.mapped(path + ".DATE.PHRASE")
			}
			im.mapped(path + ".DATE")
		case "_STAT":
			st, reason, ok := im.factStatus(c)
			if !ok {
				im.keep(path, c, &kept)
				continue
			}
			status, statusReason = st, reason
			im.mapped(path + "._STAT")
		case "PLAC":
			id, err := im.place(ctx, c, path, &kept)
			if err != nil {
				return 0, err
			}
			placeID = id
		case "TYPE":
			if typ == "EVEN" || typ == "FACT" {
				label = c.Value
			} else if description == "" {
				description = c.Value
			} else {
				im.keep(path, c, &kept)
				continue
			}
			im.mapped(path + ".TYPE")
		case "CAUS":
			if description == "" {
				description = c.Value
				im.mapped(path + ".CAUS")
			} else {
				im.keep(path, c, &kept)
			}
		case "NOTE", "SNOTE":
			notes = append(notes, im.noteText(c))
			im.mapped(path + "." + c.Tag)
		case "SOUR":
			citations = append(citations, c)
		case "ASSO":
			assos = append(assos, c)
		case "_STORY":
			if c.Pointer == "" {
				im.other(path, c, &kept)
			}
		default:
			im.other(path, c, &kept)
		}
	}
	if (typ == "EVEN" || typ == "FACT") && label == "" {
		label = description
		if label == "" {
			label = "Event"
		}
	}
	date, key, keyEnd, qual := parseDate(dateRaw)
	if dateRaw != "" && date == "" {
		im.report.InvalidDates++
		if len(im.report.InvalidDateExamples) < 10 {
			im.report.InvalidDateExamples = append(im.report.InvalidDateExamples, fmt.Sprintf("line %d: %s", e.Line, dateRaw))
		}
	}
	res, err := im.insertEvent.ExecContext(ctx, im.a.TreeID, personID, familyID, typ, label, dateRaw, date, key, keyEnd, qual,
		placeID, description, joinNotes(notes), status, statusReason, order, extraJSON(kept), im.now, im.now,
		nullID(im.a.UserID), nullID(im.a.UserID))
	if err != nil {
		return 0, err
	}
	eid, _ := res.LastInsertId()
	im.report.Counts["events"]++
	im.mapped(path)
	im.deferStories(path, e, "event", eid)
	for _, c := range citations {
		if err := im.citation(ctx, path, c, "event", eid); err != nil {
			return 0, err
		}
	}
	for _, a := range assos {
		role, custom := assoRole(a)
		var notes []string
		for _, c := range a.Children {
			if c.Tag == "NOTE" || c.Tag == "SNOTE" {
				notes = append(notes, im.noteText(c))
			}
		}
		im.deferred = append(im.deferred, deferredParticipant{eventID: eid, xref: a.Pointer, role: role, customRole: custom,
			notes: joinNotes(notes), line: a.Line})
		im.mapped(path + ".ASSO")
	}
	if err := im.linkMedia(ctx, path, e, "event", eid); err != nil {
		return 0, err
	}
	return eid, nil
}

// place turns "Leipzig, Sachsen, Deutschland" into the place hierarchy,
// reusing places already created, and returns the most specific one.
func (im *importer) place(ctx context.Context, n *gedcom.Node, path string, kept *[]keptNode) (sql.NullInt64, error) {
	var parts []string
	for _, p := range strings.Split(n.Value, ",") {
		if p = collapse(p); p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		return sql.NullInt64{}, nil
	}
	var parent sql.NullInt64
	for i := len(parts) - 1; i >= 0; i-- {
		key := placeKey(parent.Int64, parts[i])
		if id, ok := im.places[key]; ok {
			parent = sql.NullInt64{Int64: id, Valid: true}
			continue
		}
		res, err := im.tx.ExecContext(ctx, `
			INSERT INTO places (tree_id, parent_id, name, created_at, updated_at, created_by, updated_by) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			im.a.TreeID, parent, parts[i], im.now, im.now, nullID(im.a.UserID), nullID(im.a.UserID))
		if err != nil {
			return sql.NullInt64{}, err
		}
		id, _ := res.LastInsertId()
		im.places[key] = id
		im.report.Counts["places"]++
		parent = sql.NullInt64{Int64: id, Valid: true}
	}
	im.mapped(path + ".PLAC")

	for _, c := range n.Children {
		switch c.Tag {
		case "MAP":
			lat, ok1 := coordinate(c.Text("LATI"), 'N', 'S')
			lng, ok2 := coordinate(c.Text("LONG"), 'E', 'W')
			if ok1 && ok2 && lat >= -90 && lat <= 90 && lng >= -180 && lng <= 180 {
				if _, err := im.tx.ExecContext(ctx, `UPDATE places SET lat = ?, lng = ? WHERE id = ? AND lat IS NULL`, lat, lng, parent.Int64); err != nil {
					return sql.NullInt64{}, err
				}
				im.mapped(path + ".PLAC.MAP")
			} else {
				im.keep(path+".PLAC", c, kept)
			}
		case "FORM":
			im.tag(path+".PLAC.FORM", TagDropped, "the place hierarchy describes the levels")
		default:
			im.keep(path+".PLAC", c, kept)
		}
	}
	return parent, nil
}

func placeKey(parent int64, name string) string {
	return fmt.Sprintf("%d|%s", parent, strings.ToLower(name))
}

// coordinate reads "N50.123" / "S12.5" style GEDCOM coordinates.
func coordinate(v string, pos, neg byte) (float64, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, false
	}
	sign := 1.0
	switch v[0] {
	case pos:
		v = v[1:]
	case neg:
		sign, v = -1, v[1:]
	}
	f, err := strconv.ParseFloat(v, 64)
	return sign * f, err == nil
}

var pediRelations = map[string]string{
	"BIRTH": "birth", "ADOPTED": "adopted", "FOSTER": "foster", "SEALING": "sealing", "OTHER": "unknown",
	"NATURAL": "birth", "STEP": "step", "UNKNOWN": "unknown", "GUARDIAN": "foster", "PRIVATE": "unknown",
	"SURROGATE": "surrogate",
}

func relation(v string) string {
	if r, ok := pediRelations[strings.ToUpper(strings.TrimSpace(v))]; ok {
		return r
	}
	return "birth"
}

func (im *importer) family(ctx context.Context, r *gedcom.Node) error {
	var kept []keptNode
	var notes []string
	var p1, p2 sql.NullInt64
	var wife *gedcom.Node
	var children, events, citations, assos []*gedcom.Node
	married := false
	union := ""
	for _, c := range r.Children {
		switch {
		case c.Tag == "HUSB" || c.Tag == "WIFE":
			id, ok := im.persons[c.Pointer]
			if !ok {
				if c.Pointer != "VOID" {
					im.broken(c, "the partner")
				}
				continue
			}
			target := &p1
			if c.Tag == "WIFE" {
				target = &p2
			}
			if target.Valid {
				im.keep("FAM", c, &kept)
				continue
			}
			*target = sql.NullInt64{Int64: id, Valid: true}
			if c.Tag == "WIFE" {
				wife = c
			}
			im.mapped("FAM." + c.Tag)
		case c.Tag == "_UNION" && (c.Value == "married" || c.Value == "partners"):
			union = c.Value
			im.mapped("FAM._UNION")
		case c.Tag == "ASSO" && sharedEventRela.MatchString(c.Text("RELA")):
			assos = append(assos, c)
		case c.Tag == "CHIL":
			children = append(children, c)
		case familyEventTagsIn[c.Tag]:
			if c.Tag == "MARR" {
				married = true
			}
			events = append(events, c)
		case c.Tag == "NOTE" || c.Tag == "SNOTE":
			notes = append(notes, im.noteText(c))
			im.mapped("FAM." + c.Tag)
		case c.Tag == "SOUR":
			citations = append(citations, c)
		case c.Tag == "_STORY" && c.Pointer != "":
		default:
			im.other("FAM", c, &kept)
		}
	}
	// Someone recorded twice in one family (HUSB and WIFE) would violate
	// the schema; the second mention is kept verbatim instead.
	if p1.Valid && p2.Valid && p1.Int64 == p2.Int64 {
		p2 = sql.NullInt64{}
		im.keep("FAM", wife, &kept)
		im.report.BrokenReferences = append(im.report.BrokenReferences,
			fmt.Sprintf("line %d: @%s@ is both partners of family @%s@; the second mention was kept as written", wife.Line, wife.Pointer, r.Xref))
	}
	switch {
	case union != "":
	case married:
		union = "married"
	default:
		union = "unknown"
	}
	res, err := im.tx.ExecContext(ctx, `
		INSERT INTO families (tree_id, partner1_id, partner2_id, union_type, notes, gedcom_xref, extra_json, created_at, updated_at, created_by, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		im.a.TreeID, p1, p2, union, joinNotes(notes), r.Xref, extraJSON(kept), im.now, im.now, nullID(im.a.UserID), nullID(im.a.UserID))
	if err != nil {
		return err
	}
	fid, _ := res.LastInsertId()
	im.families[r.Xref] = fid
	im.report.Counts["families"]++
	im.mapped("FAM")
	im.deferStories("FAM", r, "family", fid)

	for i, c := range children {
		cid, ok := im.persons[c.Pointer]
		if !ok {
			im.broken(c, "the child")
			continue
		}
		if (p1.Valid && cid == p1.Int64) || (p2.Valid && cid == p2.Int64) {
			im.report.BrokenReferences = append(im.report.BrokenReferences,
				fmt.Sprintf("line %d: @%s@ is both a partner and a child of family @%s@; the child link was skipped", c.Line, c.Pointer, r.Xref))
			continue
		}
		rel := "birth"
		if pedi, ok := im.pedigree[c.Pointer][r.Xref]; ok {
			rel = relation(pedi)
		}
		rel1, rel2 := rel, rel
		if v := c.Text("_FREL"); v != "" {
			rel1 = relation(v)
			im.mapped("FAM.CHIL._FREL")
		}
		if v := c.Text("_MREL"); v != "" {
			rel2 = relation(v)
			im.mapped("FAM.CHIL._MREL")
		}
		if _, err := im.tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO family_children (family_id, child_id, relation_partner1, relation_partner2, sort_order)
			VALUES (?, ?, ?, ?, ?)`, fid, cid, rel1, rel2, i); err != nil {
			return err
		}
		im.mapped("FAM.CHIL")
	}
	for _, c := range citations {
		if err := im.citation(ctx, "FAM", c, "family", fid); err != nil {
			return err
		}
	}
	eventIDs := map[string][]int64{}
	for i, e := range events {
		id, err := im.event(ctx, "FAM", e, sql.NullInt64{}, sql.NullInt64{Int64: fid, Valid: true}, i)
		if err != nil {
			return err
		}
		eventIDs[e.Tag] = append(eventIDs[e.Tag], id)
	}
	if err := im.linkMedia(ctx, "FAM", r, "family", fid); err != nil {
		return err
	}
	return im.sharedParticipants(ctx, "FAM", assos, eventIDs, kept, `UPDATE families SET extra_json = ? WHERE id = ?`, fid)
}

// dateText is a DATE line as GoTree stores it. A GEDCOM 7 date may carry
// a PHRASE: alone it is a date phrase; GoTree writes there the 5.5.1 form
// of a date with dual years, which wins when it matches the value; next to
// a plain date it is the interpretation of an INT date.
func dateText(n *gedcom.Node) string {
	v := strings.TrimSpace(n.Value)
	ph := strings.TrimSpace(n.Text("PHRASE"))
	switch {
	case ph == "":
		return canonicalDate(v)
	case v == "":
		return "(" + ph + ")"
	}
	if d, err := gendate.Parse(ph); err == nil {
		if value, _ := d.GEDCOM7(); canonicalDate(value) == canonicalDate(v) {
			return d.String()
		}
	}
	if d, err := gendate.Parse(v); err == nil && d.Qualifier == gendate.QualifierNone {
		return "INT " + d.String() + " (" + strings.Trim(ph, "()") + ")"
	}
	return canonicalDate(v)
}

// heirloom reads a GoTree _HEIRLOOM record (docs/gedcom-extensions.md).
func (im *importer) heirloom(ctx context.Context, r *gedcom.Node) error {
	const path = "_HEIRLOOM"
	in := HeirloomInput{Kind: "other"}
	var place sql.NullInt64
	var notes []string
	var citations []*gedcom.Node
	for _, c := range r.Children {
		switch c.Tag {
		case "NAME":
			in.Name = c.Value
		case "TYPE":
			if oneOf(c.Value, heirloomKinds...) {
				in.Kind = c.Value
			}
		case "_DESC":
			in.Description = c.Value
		case "DATE":
			in.MadeDate = dateText(c)
		case "PLAC":
			// Heirlooms have nowhere to keep unknown lines; place
			// substructures GoTree does not read are lost here.
			var ignored []keptNode
			p, err := im.place(ctx, c, path, &ignored)
			if err != nil {
				return err
			}
			place = p
			continue
		case "_LOC":
			in.CurrentLocation = c.Value
		case "NOTE", "SNOTE":
			notes = append(notes, im.noteText(c))
		case "_CUST":
			cust := CustodyInput{How: "other"}
			if c.Pointer != "" {
				if id, ok := im.persons[c.Pointer]; ok {
					cust.PersonID = &id
				} else {
					im.broken(c, "the holder")
				}
			}
			for _, sub := range c.Children {
				switch sub.Tag {
				case "_FROM":
					cust.FromDate = sub.Value
				case "_TO":
					cust.ToDate = sub.Value
				case "TYPE":
					if oneOf(sub.Value, custodyWays...) {
						cust.How = sub.Value
					}
				case "NOTE":
					cust.Notes = sub.Value
				default:
					im.tag(path+"._CUST."+sub.Tag, TagDropped, "not part of an heirloom's custody in GoTree")
					continue
				}
				im.mapped(path + "._CUST." + sub.Tag)
			}
			if cust.PersonID == nil && cust.Notes == "" {
				cust.Notes = "?"
			}
			in.Custody = append(in.Custody, cust)
		case "SOUR":
			citations = append(citations, c)
			continue
		default:
			if !im.isMediaRef(c) {
				im.tag(path+"."+c.Tag, TagDropped, "not part of an heirloom in GoTree")
			}
			continue
		}
		im.mapped(path + "." + c.Tag)
	}
	in.Notes = joinNotes(notes)
	if place.Valid {
		in.OriginPlaceID = &place.Int64
	}
	if strings.TrimSpace(in.Name) == "" {
		in.Name = "?"
	}
	in.normalize()
	now := im.s.now()
	res, err := im.tx.ExecContext(ctx, `
		INSERT INTO heirlooms (tree_id, name, kind, description, made_date_raw, made_date_sort, origin_place_id, current_location, notes,
			gedcom_xref, created_at, updated_at, created_by, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		im.a.TreeID, truncate(in.Name, 200), in.Kind, in.Description, in.MadeDate, madeSort(in.MadeDate), nullIDPtr(in.OriginPlaceID),
		in.CurrentLocation, in.Notes, r.Xref, now, now, nullID(im.a.UserID), nullID(im.a.UserID))
	if err != nil {
		return err
	}
	id, _ := res.LastInsertId()
	if err := writeCustody(ctx, im.tx, id, in.Custody); err != nil {
		return err
	}
	for _, c := range citations {
		if err := im.citation(ctx, path, c, "heirloom", id); err != nil {
			return err
		}
	}
	if err := im.linkMedia(ctx, path, r, "heirloom", id); err != nil {
		return err
	}
	im.mapped(path)
	im.report.Counts["heirlooms"]++
	return nil
}

func (im *importer) deferStories(path string, n *gedcom.Node, entityType string, id int64) {
	for _, c := range n.Children {
		if c.Tag == "_STORY" && c.Pointer != "" {
			im.storyLinks = append(im.storyLinks, deferredStoryLink{entityType, id, c})
			im.mapped(path + "._STORY")
		}
	}
}

// linkStories adds the deferred story links, in the order of the file.
func (im *importer) linkStories(ctx context.Context, stories map[string]int64) error {
	next := map[int64]int{}
	for _, l := range im.storyLinks {
		sid, ok := stories[l.node.Pointer]
		if !ok {
			im.broken(l.node, "the story")
			continue
		}
		res, err := im.tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO story_links (story_id, entity_type, entity_id, sort_order) VALUES (?, ?, ?, ?)`,
			sid, l.entityType, l.entityID, next[sid])
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			next[sid]++
		}
	}
	return nil
}

// story reads a GoTree _STORY record (docs/gedcom-extensions.md).
func (im *importer) story(ctx context.Context, r *gedcom.Node) (int64, error) {
	const path = "_STORY"
	in := StoryInput{Kind: "other", Privacy: StoryFamily}
	var citations []*gedcom.Node
	var notes []string
	for _, c := range r.Children {
		switch c.Tag {
		case "TITL":
			in.Title = c.Value
		case "TEXT":
			in.Text = c.Value
		case "DATE":
			in.Date = dateText(c)
		case "PLAC":
			var ignored []keptNode
			p, err := im.place(ctx, c, path, &ignored)
			if err != nil {
				return 0, err
			}
			if p.Valid {
				in.PlaceID = &p.Int64
			}
			continue
		case "TYPE":
			if oneOf(c.Value, storyKinds...) {
				in.Kind = c.Value
			}
		case "_MOOD":
			if oneOf(c.Value, storyMoods...) {
				in.Mood = c.Value
			}
		case "_AUTH":
			if id, ok := im.persons[c.Pointer]; ok {
				in.AuthorID = &id
			} else {
				im.broken(c, "the author")
			}
		case "_PRIV":
			if c.Value == StoryPrivate {
				in.Privacy = StoryPrivate
			}
		case "NOTE", "SNOTE":
			notes = append(notes, im.noteText(c))
		case "SOUR":
			citations = append(citations, c)
			continue
		default:
			if !im.isMediaRef(c) {
				im.tag(path+"."+c.Tag, TagDropped, "not part of a story in GoTree")
			}
			continue
		}
		im.mapped(path + "." + c.Tag)
	}
	if len(notes) > 0 {
		in.Text = joinNotes(append([]string{in.Text}, notes...))
	}
	in.normalize()
	if in.Title == "" {
		in.Title = "?"
	}
	in.Title = truncate(in.Title, 200)
	id, err := insertStory(ctx, im.tx, im.a, in, r.Xref, im.now)
	if err != nil {
		return 0, err
	}
	for _, c := range citations {
		if err := im.citation(ctx, path, c, "story", id); err != nil {
			return 0, err
		}
	}
	if err := im.linkMedia(ctx, path, r, "story", id); err != nil {
		return 0, err
	}
	im.mapped(path)
	im.report.Counts["stories"]++
	return id, nil
}

// mediaRecord turns an OBJE record whose file came with the upload into a
// medium of the tree.
func (im *importer) mediaRecord(ctx context.Context, r *gedcom.Node) error {
	if im.files == nil || r.Xref == "" {
		return nil
	}
	f, ok := im.files[r.Xref]
	if !ok {
		line := r.Xref
		if file := r.Text("FILE"); file != "" {
			line += ": " + file
		}
		im.report.MissingMedia = append(im.report.MissingMedia, line)
		return nil
	}
	id, created, err := im.s.insertMedia(ctx, im.tx, im.a, f)
	if err != nil {
		return err
	}
	if created {
		title := ""
		if file := r.First("FILE"); file != nil {
			title = file.Text("TITL")
		}
		if title == "" {
			title = r.Text("TITL")
		}
		if title = collapse(title); title != "" {
			if _, err := im.tx.ExecContext(ctx, `UPDATE media SET title = ? WHERE id = ?`, truncate(title, 200), id); err != nil {
				return err
			}
		}
		im.report.Counts["media"]++
	}
	im.media[r.Xref] = id
	im.mapped("OBJE")
	return nil
}

// isMediaRef reports whether n points at an OBJE record that became a
// medium; linkMedia links it.
func (im *importer) isMediaRef(n *gedcom.Node) bool {
	_, ok := im.media[n.Pointer]
	return n.Tag == "OBJE" && n.Pointer != "" && ok
}

// linkMedia links a record to the media its OBJE lines point at.
func (im *importer) linkMedia(ctx context.Context, path string, n *gedcom.Node, entityType string, id int64) error {
	for _, c := range n.Children {
		if !im.isMediaRef(c) {
			continue
		}
		if err := insertMediaLink(ctx, im.tx, im.media[c.Pointer], MediaLinkInput{EntityType: entityType, EntityID: id}); err != nil {
			return err
		}
		im.mapped(path + ".OBJE")
	}
	return nil
}
