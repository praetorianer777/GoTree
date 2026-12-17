package store

import (
	"fmt"
	"testing"
)

// bulk runs fn inside one transaction with a prepared statement for query.
func bulk(t testing.TB, s *Store, query string, n int, args func(i int) []any) []int64 {
	t.Helper()
	tx, err := s.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	stmt, err := tx.Prepare(query)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]int64, n)
	for i := range n {
		res, err := stmt.Exec(args(i)...)
		if err != nil {
			t.Fatal(err)
		}
		ids[i], _ = res.LastInsertId()
	}
	stmt.Close()
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return ids
}

// A source cited for more people than SQLite binds parameters in one
// statement still opens.
func TestGetSourceWithManyCitations(t *testing.T) {
	if testing.Short() {
		t.Skip("large tree")
	}
	s := newStore(t)
	a := setup(t, s)
	src, err := s.CreateSource(ctx, a, SourceInput{Title: "Census"})
	if err != nil {
		t.Fatal(err)
	}
	const n = 33000
	persons := bulk(t, s, `INSERT INTO persons (tree_id, given_names, surname, created_at, updated_at) VALUES (?, ?, 'Big', '', '')`,
		n, func(i int) []any { return []any{a.TreeID, fmt.Sprint("P", i)} })
	cits := bulk(t, s, `INSERT INTO citations (tree_id, source_id, page, created_at, updated_at) VALUES (?, ?, ?, '', '')`,
		n, func(i int) []any { return []any{a.TreeID, src.ID, fmt.Sprint(i)} })
	bulk(t, s, `INSERT INTO citation_links (citation_id, entity_type, entity_id) VALUES (?, 'person', ?)`,
		n, func(i int) []any { return []any{cits[i], persons[i]} })

	d, err := s.GetSource(ctx, a, src.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Citations) != n {
		t.Fatalf("citations: %d", len(d.Citations))
	}
	for _, c := range d.Citations {
		if len(c.Links) != 1 || c.Links[0].Label == "" {
			t.Fatalf("citation %d: %+v", c.ID, c.Links)
		}
	}
}

// placeChain adds n places, each a child of one of the first ten, with
// coordinates on the top places only.
func placeChain(t testing.TB, s *Store, a Actor, n int) []int64 {
	t.Helper()
	top := bulk(t, s, `INSERT INTO places (tree_id, name, lat, lng, created_at, updated_at) VALUES (?, ?, 50, 10, '', '')`,
		10, func(i int) []any { return []any{a.TreeID, fmt.Sprint("Region ", i)} })
	mid := bulk(t, s, `INSERT INTO places (tree_id, parent_id, name, created_at, updated_at) VALUES (?, ?, ?, '', '')`,
		n/10, func(i int) []any { return []any{a.TreeID, top[i%10], fmt.Sprint("Town ", i)} })
	leaves := bulk(t, s, `INSERT INTO places (tree_id, parent_id, name, created_at, updated_at) VALUES (?, ?, ?, '', '')`,
		n, func(i int) []any { return []any{a.TreeID, mid[i%len(mid)], fmt.Sprint("Street ", i)} })
	return leaves
}

func TestPlaceCoordinatesNames(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	leaves := placeChain(t, s, a, 1200)
	coords, err := s.placeCoordinates(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	refs, err := placeRefs(ctx, s.DB, a, append(leaves, leaves[0]))
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != len(leaves) {
		t.Fatalf("refs: %d", len(refs))
	}
	for _, id := range leaves {
		got := coords[id]
		if got.Name != refs[id].FullName || !got.Approximate {
			t.Fatalf("place %d: %+v, ref %+v", id, got, refs[id])
		}
	}
	if want := "Street 13, Town 13, Region 3"; refs[leaves[13]].FullName != want {
		t.Fatalf("full name %q, want %q", refs[leaves[13]].FullName, want)
	}
}

func BenchmarkPlaceCoordinates(b *testing.B) {
	s := newStore(b)
	a := setup(b, s)
	placeChain(b, s, a, 20000)
	b.ResetTimer()
	for range b.N {
		if _, err := s.placeCoordinates(ctx, a); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPlaceRefs(b *testing.B) {
	s := newStore(b)
	a := setup(b, s)
	leaves := placeChain(b, s, a, 20000)
	b.ResetTimer()
	for i := range b.N {
		if _, err := placeRefs(ctx, s.DB, a, leaves[i%100:i%100+3]); err != nil {
			b.Fatal(err)
		}
	}
}
