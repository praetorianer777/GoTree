package store

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/praetorianer777/gotree/internal/db"
	"github.com/praetorianer777/gotree/internal/gedcom"
)

// VerifyRow compares one kind of record before and after a round trip.
type VerifyRow struct {
	Kind      string `json:"kind"`
	Tree      int    `json:"tree"`
	RoundTrip int    `json:"roundTrip"`
}

// VerifyReport is the result of exporting and reading the export back.
type VerifyReport struct {
	Version  string           `json:"version"`
	OK       bool             `json:"ok"`
	Rows     []VerifyRow      `json:"rows"`
	Warnings []gedcom.Warning `json:"warnings"`
	// Dropped lists tags the re-import did not take over.
	Dropped []TagStat `json:"dropped"`
}

var countQueries = []struct{ kind, query string }{
	{"persons", `SELECT count(*) FROM persons WHERE tree_id = ?`},
	{"names", `SELECT count(*) FROM person_names n JOIN persons p ON p.id = n.person_id WHERE p.tree_id = ?`},
	{"families", `SELECT count(*) FROM families WHERE tree_id = ?`},
	{"children", `SELECT count(*) FROM family_children c JOIN families f ON f.id = c.family_id WHERE f.tree_id = ?`},
	{"events", `SELECT count(*) FROM events WHERE tree_id = ?`},
	{"participants", `SELECT count(*) FROM event_participants x JOIN events e ON e.id = x.event_id WHERE e.tree_id = ?`},
	{"places", `SELECT count(*) FROM places WHERE tree_id = ?`},
	{"sources", `SELECT count(*) FROM sources WHERE tree_id = ?`},
	{"repositories", `SELECT count(*) FROM repositories WHERE tree_id = ?`},
	{"citations", `SELECT count(*) FROM citations c WHERE tree_id = ?` + notOnlyPrivate},
	{"heirlooms", `SELECT count(*) FROM heirlooms WHERE tree_id = ?`},
	{"custody", `SELECT count(*) FROM heirloom_custody c JOIN heirlooms h ON h.id = c.heirloom_id WHERE h.tree_id = ?`},
	{"stories", `SELECT count(*) FROM stories s WHERE tree_id = ?` + notPrivate},
	{"story links", `SELECT count(*) FROM story_links l JOIN stories s ON s.id = l.story_id WHERE s.tree_id = ?` + notPrivate},
}

// textQueries read text the round trip must keep character for character;
// counts alone miss an export whose encoding garbles every umlaut.
var textQueries = []struct{ kind, query string }{
	{"name texts", `SELECT given_names || ' /' || surname || '/' FROM persons WHERE tree_id = ?`},
	{"place texts", `SELECT name FROM places WHERE tree_id = ?`},
	{"source texts", `SELECT title FROM sources WHERE tree_id = ?`},
}

// treeTexts returns, per text kind, how often each value occurs.
func (s *Store) treeTexts(ctx context.Context, treeID int64) (map[string]map[string]int, error) {
	out := map[string]map[string]int{}
	for _, q := range textQueries {
		seen := map[string]int{}
		rows, err := s.DB.QueryContext(ctx, q.query, treeID)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				rows.Close()
				return nil, err
			}
			seen[v]++
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
		out[q.kind] = seen
	}
	return out, nil
}

// The markers below stand in the count queries for what an export leaves
// out for those who may not see private stories; treeCounts fills them in.
const (
	notPrivate     = "/*notPrivate*/"
	notOnlyPrivate = "/*notOnlyPrivate*/"
)

// treeCounts counts the records of a tree; with seesPrivate false, as the
// export of someone who may not see private stories has them: without
// private stories, their links, and citations that support only them.
func (s *Store) treeCounts(ctx context.Context, treeID int64, seesPrivate bool) (map[string]int, error) {
	out := map[string]int{}
	cond := strings.NewReplacer(notPrivate, "", notOnlyPrivate, "")
	if !seesPrivate {
		cond = strings.NewReplacer(notPrivate, ` AND s.privacy <> 'private'`, notOnlyPrivate, ` AND (
			NOT EXISTS (SELECT 1 FROM citation_links l WHERE l.citation_id = c.id) OR EXISTS (
			SELECT 1 FROM citation_links l LEFT JOIN stories st ON l.entity_type = 'story' AND st.id = l.entity_id
			WHERE l.citation_id = c.id AND (l.entity_type <> 'story' OR st.privacy <> 'private')))`)
	}
	for _, c := range countQueries {
		var n int
		if err := s.DB.QueryRowContext(ctx, cond.Replace(c.query), treeID).Scan(&n); err != nil {
			return nil, err
		}
		out[c.kind] = n
	}
	return out, nil
}

// VerifyExport exports the whole tree, imports the file into a throwaway
// database and compares what arrived with what was there, so a lossy
// export is noticed before the file is relied on. A token without the
// private flag gets ErrNeedsPrivate: its export reduces living people to
// their names, so the counts would show losses that are none, and the
// tree's counts would tell it what it may not see.
func (s *Store) VerifyExport(ctx context.Context, a Actor, version7 bool, appVersion string) (VerifyReport, error) {
	if a.HidesLiving() {
		return VerifyReport{}, ErrNeedsPrivate
	}
	report := VerifyReport{Version: "5.5.1", Warnings: []gedcom.Warning{}, Dropped: []TagStat{}}
	if version7 {
		report.Version = "7.0"
	}
	ex, err := s.ExportGEDCOM(ctx, a, ExportOptions{Version7: version7, Privacy: PrivacyAll, AppVersion: appVersion})
	if err != nil {
		return report, err
	}
	var buf bytes.Buffer
	if err := gedcom.Write(&buf, ex.Records, gedcom.WriteOptions{Version7: version7}); err != nil {
		return report, err
	}
	doc, err := gedcom.Parse(buf.Bytes())
	if err != nil {
		return report, err
	}
	report.Warnings = append(report.Warnings, doc.Warnings...)

	dir, err := os.MkdirTemp(s.TempDir, "gotree-verify-*")
	if err != nil {
		return report, err
	}
	defer os.RemoveAll(dir)
	conn, err := db.Open(ctx, filepath.Join(dir, "verify.db"))
	if err != nil {
		return report, err
	}
	defer conn.Close()
	tmp := &Store{DB: conn, Now: s.Now}
	u, err := tmp.Setup(ctx, SetupInput{Username: "verify", Password: "verify-only-password"})
	if err != nil {
		return report, err
	}
	var treeID int64
	if err := conn.QueryRowContext(ctx, `SELECT tree_id FROM tree_members WHERE user_id = ?`, u.ID).Scan(&treeID); err != nil {
		return report, err
	}
	imported, err := tmp.ImportGEDCOM(ctx, Actor{UserID: u.ID, TreeID: treeID, Role: RoleOwner}, doc, ImportIntoEmpty)
	if err != nil {
		return report, err
	}
	for _, t := range imported.Tags {
		if t.Outcome != TagDropped || t.Path == "SUBM" {
			continue
		}
		// FAMS, CHAN and RIN are always dropped on import because GoTree
		// derives or replaces them; only other drops are losses.
		last := t.Path[strings.LastIndex(t.Path, ".")+1:]
		if _, expected := droppedTags[last]; expected {
			continue
		}
		report.Dropped = append(report.Dropped, t)
	}

	before, err := s.treeCounts(ctx, a.TreeID, a.SeesPrivate())
	if err != nil {
		return report, err
	}
	after, err := tmp.treeCounts(ctx, treeID, true)
	if err != nil {
		return report, err
	}
	textsBefore, err := s.treeTexts(ctx, a.TreeID)
	if err != nil {
		return report, err
	}
	textsAfter, err := tmp.treeTexts(ctx, treeID)
	if err != nil {
		return report, err
	}
	report.OK = len(report.Dropped) == 0
	for _, c := range countQueries {
		report.Rows = append(report.Rows, VerifyRow{Kind: c.kind, Tree: before[c.kind], RoundTrip: after[c.kind]})
	}
	// A text row counts the values in the tree and how many of them came
	// back unchanged.
	for _, q := range textQueries {
		row := VerifyRow{Kind: q.kind}
		got := textsAfter[q.kind]
		for v, n := range textsBefore[q.kind] {
			row.Tree += n
			row.RoundTrip += min(n, got[v])
		}
		report.Rows = append(report.Rows, row)
	}
	for _, row := range report.Rows {
		if row.Tree != row.RoundTrip {
			report.OK = false
		}
	}
	return report, nil
}
