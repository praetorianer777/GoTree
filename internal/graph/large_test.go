package graph

import (
	"math/rand/v2"
	"reflect"
	"testing"
)

// inbred builds a tree of gens generations of width people each, where
// every couple is drawn from the generation above at random, so that
// people share many common ancestors through pedigree collapse.
func inbred(seed uint64, gens, width int) (*Graph, []int64) {
	r := rand.New(rand.NewPCG(seed, 0))
	var persons []int64
	var families []Family
	id, famID := int64(1), int64(1)
	var prev []int64
	for range gens {
		cur := make([]int64, width)
		for i := range cur {
			cur[i] = id
			persons = append(persons, id)
			id++
		}
		if prev != nil {
			for i := 0; i < width; {
				p1, p2 := prev[r.IntN(len(prev))], prev[r.IntN(len(prev))]
				if p1 == p2 {
					p2 = 0
				}
				f := Family{ID: famID, Partner1: p1, Partner2: p2}
				famID++
				for n := 1 + r.IntN(4); n > 0 && i < width; n-- {
					f.Children = append(f.Children, Child{PersonID: cur[i], Blood1: r.IntN(10) > 0, Blood2: true})
					i++
				}
				families = append(families, f)
			}
		}
		prev = cur
	}
	return New(persons, families), persons
}

// commonAncestryReference is the straightforward algorithm: one blocked
// search per side and common ancestor.
func (g *Graph) commonAncestryReference(a, b int64, bloodOnly bool) []Kinship {
	upA, upB := g.ancestors(a, bloodOnly, nil, 0), g.ancestors(b, bloodOnly, nil, 0)
	common := map[int64]bool{}
	for id := range upA {
		if _, ok := upB[id]; ok {
			common[id] = true
		}
	}
	return g.kinshipsThrough(common, func(x int64) (map[int64]visit, map[int64]visit) {
		return g.ancestors(a, bloodOnly, common, x), g.ancestors(b, bloodOnly, common, x)
	})
}

func TestCommonAncestryMatchesReference(t *testing.T) {
	for seed := range uint64(20) {
		g, persons := inbred(seed, 8, 30)
		r := rand.New(rand.NewPCG(seed, 1))
		for range 50 {
			a, b := persons[r.IntN(len(persons))], persons[r.IntN(len(persons))]
			for _, blood := range []bool{true, false} {
				got, want := g.commonAncestry(a, b, blood), g.commonAncestryReference(a, b, blood)
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("seed %d, %d→%d blood %v:\n got %+v\nwant %+v", seed, a, b, blood, got, want)
				}
			}
		}
	}
}

func benchmarkRelate(b *testing.B, gens, width int) {
	g, persons := inbred(1, gens, width)
	last := persons[len(persons)-width:]
	b.ResetTimer()
	for i := range b.N {
		g.Relate(last[i%width], last[(i*7+3)%width])
	}
}

func BenchmarkRelate16k(b *testing.B) { benchmarkRelate(b, 16, 1000) }
func BenchmarkRelate40k(b *testing.B) { benchmarkRelate(b, 20, 2000) }
