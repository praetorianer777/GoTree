import { describe, expect, it } from 'vitest'
import type { PersonRef, Sex, TreeFamily, TreeGraph } from '../api/types'
import { layoutTree, type LayoutNode, type TreeLayout, type TreeView } from './layout'
import { LINEAGE_SIZES, lineageChart } from './lineage'
import { indexGraph } from './model'
import { connectedLines, roundedPath, routeEdges, sharpPath, type Route } from './routes'

const person = (id: number, sex: Sex): PersonRef => ({
  id,
  givenNames: `P${id}`,
  surname: '',
  sex,
  birthDate: '',
  deathDate: '',
  living: false,
  portrait: null,
})
const fam = (id: number, p1: number | null, p2: number | null, children: number[]): TreeFamily => ({
  id,
  partner1Id: p1,
  partner2Id: p2,
  unionType: 'married',
  children: children.map((personId) => ({ personId, relationPartner1: 'birth', relationPartner2: 'birth' })),
})
const graph = (rootId: number, persons: [number, Sex][], families: TreeFamily[]): TreeGraph => ({
  rootId,
  persons: Object.fromEntries(persons.map(([id, sex]) => [String(id), person(id, sex)])),
  families,
  truncated: false,
})

// The case from issue #84: A (1) has a family with B (2) and child C (3),
// and a second family with no known partner and children D (4) and E (5).
// C has a partner F (6) and children G (7) and H (8). A's parents are 9 and 10.
const A = 1,
  B = 2,
  C = 3,
  D = 4,
  E = 5,
  F = 6,
  G = 7,
  H = 8
const issue = graph(
  A,
  [
    [A, 'M'],
    [B, 'F'],
    [C, 'M'],
    [D, 'F'],
    [E, 'M'],
    [F, 'F'],
    [G, 'M'],
    [H, 'F'],
    [9, 'M'],
    [10, 'F'],
  ],
  [fam(20, A, B, [C]), fam(21, A, null, [D, E]), fam(22, C, F, [G, H]), fam(23, 9, 10, [A])],
)

// Someone with three partners and a family of their own with no partner.
const many = graph(
  1,
  [
    [1, 'F'],
    [2, 'M'],
    [3, 'M'],
    [4, 'M'],
    [5, 'U'],
    [6, 'U'],
    [7, 'U'],
    [8, 'U'],
  ],
  [fam(30, 1, 2, [5]), fam(31, 3, 1, [6]), fam(32, 1, 4, [7]), fam(33, 1, null, [8])],
)

const views: TreeView[] = ['pedigree', 'descendants', 'hourglass', 'family']
const lay = (g: TreeGraph, view: TreeView, bloodOnly = false, lineage = false) =>
  layoutTree(indexGraph(g), { view, generations: 3, bloodOnly, sizes: lineage ? LINEAGE_SIZES : undefined })
const byId = (nodes: LayoutNode[]) => new Map(nodes.map((n) => [n.id, n]))
const cx = (n: LayoutNode) => n.x + n.w / 2
const cy = (n: LayoutNode) => n.y + n.h / 2
const routesOf = (l: TreeLayout) => routeEdges(l.nodes, l.edges, l.sizes)

interface Segment {
  family: string
  /** The fixed coordinate: y of a horizontal, x of a vertical segment. */
  at: number
  lo: number
  hi: number
}

function segments(routes: Route[]) {
  const h: Segment[] = []
  const v: Segment[] = []
  for (const r of routes) {
    for (let i = 1; i < r.points.length; i++) {
      const a = r.points[i - 1]!
      const b = r.points[i]!
      if (a.y === b.y && a.x !== b.x)
        h.push({ family: r.family, at: a.y, lo: Math.min(a.x, b.x), hi: Math.max(a.x, b.x) })
      if (a.x === b.x && a.y !== b.y)
        v.push({ family: r.family, at: a.x, lo: Math.min(a.y, b.y), hi: Math.max(a.y, b.y) })
    }
  }
  return { h, v }
}

/** No line of one family runs along a line of another. */
function expectNoSharedLines(routes: Route[]) {
  const { h, v } = segments(routes)
  for (const list of [h, v]) {
    for (let i = 0; i < list.length; i++) {
      for (let j = i + 1; j < list.length; j++) {
        const a = list[i]!
        const b = list[j]!
        if (a.family === b.family || Math.abs(a.at - b.at) > 0.5) continue
        const overlap = Math.min(a.hi, b.hi) - Math.max(a.lo, b.lo)
        expect(overlap, `${a.family} and ${b.family} share a line at ${a.at}`).toBeLessThanOrEqual(0)
      }
    }
  }
}

/** Each family's bar runs at its own height wherever it would overlap another family's. */
function expectSeparateBars(routes: Route[]) {
  const bars = new Map<string, { y: number; lo: number; hi: number }>()
  for (const r of routes.filter((x) => x.kind === 'child')) {
    const y = r.points[1]!.y
    const xs = [r.points[1]!.x, r.points[2]!.x]
    const bar = bars.get(r.family) ?? { y, lo: Infinity, hi: -Infinity }
    expect(bar.y, `${r.family} has one bar`).toBe(y)
    bars.set(r.family, { y, lo: Math.min(bar.lo, ...xs), hi: Math.max(bar.hi, ...xs) })
  }
  const list = [...bars]
  for (let i = 0; i < list.length; i++) {
    for (let j = i + 1; j < list.length; j++) {
      const [fa, a] = list[i]!
      const [fb, b] = list[j]!
      if (a.y !== b.y) continue
      expect(a.hi < b.lo || b.hi < a.lo, `${fa} and ${fb} share a bar`).toBe(true)
    }
  }
}

describe('family lines (#84)', () => {
  it('puts a couple’s junction between exactly its two partners', () => {
    const l = lay(issue, 'hourglass')
    const n = byId(l.nodes)
    const [a, b, j] = [n.get(`p${A}`)!, n.get(`p${B}`)!, n.get('f20')!]
    expect(cx(j)).toBeGreaterThan(a.x + a.w)
    expect(cx(j)).toBeLessThan(b.x)
    expect(cy(j)).toBe(cy(a))
    const partners = l.edges.filter((e) => e.target === 'f20').map((e) => e.source)
    expect(partners.sort()).toEqual([`p${A}`, `p${B}`])
  })

  it('hangs a family without a known partner below its one parent, away from the other couple', () => {
    const l = lay(issue, 'hourglass')
    const n = byId(l.nodes)
    const [a, b, j] = [n.get(`p${A}`)!, n.get(`p${B}`)!, n.get('f21')!]
    expect(cx(j)).toBeGreaterThan(a.x)
    expect(cx(j)).toBeLessThan(a.x + a.w)
    expect(j.y).toBeGreaterThan(a.y + a.h)
    expect(cx(j)).toBeLessThan(b.x)
    expect(l.edges.filter((e) => e.target === 'f21').map((e) => e.source)).toEqual([`p${A}`])
    const stem = routesOf(l).find((r) => r.id === `p${A}-f21`)!
    expect(stem.points).toEqual([
      { x: cx(j), y: a.y + a.h },
      { x: cx(j), y: cy(j) },
    ])
  })

  it('keeps the child lines of A’s two families apart and the children grouped', () => {
    const l = lay(issue, 'hourglass')
    const routes = routesOf(l)
    expectSeparateBars(routes)
    expectNoSharedLines(routes)
    const n = byId(l.nodes)
    const row = [C, D, E].map((id) => n.get(`p${id}`)!).sort((a, b) => a.x - b.x)
    const order = row.map((x) => x.personId)
    expect([
      [D, E, C],
      [C, D, E],
    ]).toContainEqual(order)
    // Neither family's bar reaches over a child of the other.
    const bar = (f: string) => {
      const xs = routes.filter((r) => r.family === f && r.kind === 'child').flatMap((r) => [r.points[1]!.x, r.points[2]!.x])
      return [Math.min(...xs), Math.max(...xs)] as const
    }
    const inside = (x: number, [lo, hi]: readonly [number, number]) => x >= lo && x <= hi
    expect(inside(cx(n.get(`p${C}`)!), bar('f21'))).toBe(false)
    for (const id of [D, E]) expect(inside(cx(n.get(`p${id}`)!), bar('f20'))).toBe(false)
  })

  it('joins a descendant’s partner side by side, not through the parent’s bar', () => {
    const l = lay(issue, 'hourglass')
    const n = byId(l.nodes)
    const routes = routesOf(l)
    const [c, f, j] = [n.get(`p${C}`)!, n.get(`p${F}`)!, n.get('f22')!]
    expect(f.y).toBe(c.y)
    expect(cx(j)).toBeGreaterThan(Math.min(c.x + c.w, f.x + f.w))
    expect(cx(j)).toBeLessThan(Math.max(c.x, f.x))
    expect(cy(j)).toBe(cy(c))
    expect(routes.filter((r) => r.target === `p${F}`)).toEqual([])
    const couple = routes.find((r) => r.source === `p${F}`)!
    expect(couple.kind).toBe('partner')
    expect(new Set(couple.points.map((p) => p.y))).toEqual(new Set([cy(f)]))
    // Only C hangs from A and B's family.
    expect(routes.filter((r) => r.family === 'f20' && r.kind === 'child').map((r) => r.target)).toEqual([`p${C}`])
  })

  it('separates the lines of every family in every view and style', () => {
    for (const g of [issue, many]) {
      for (const view of views) {
        for (const bloodOnly of [false, true]) {
          const classic = lay(g, view, bloodOnly)
          expectSeparateBars(routesOf(classic))
          expectNoSharedLines(routesOf(classic))
          const lineage = lineageChart(lay(g, view, bloodOnly, true))
          expectSeparateBars(lineage.edges)
          expectNoSharedLines(lineage.edges)
        }
      }
    }
  })

  it('reaches a partner who is not next to the person below the cards in between', () => {
    const l = lay(many, 'descendants')
    const n = byId(l.nodes)
    const routes = routesOf(l)
    const [me, near, far] = [n.get('p1')!, n.get('p2')!, n.get('p4')!]
    expect(near.x).toBeGreaterThan(me.x)
    expect(n.get('p3')!.x).toBeLessThan(me.x)
    expect(far.x).toBeGreaterThan(near.x)
    const j = n.get('f32')!
    expect(cx(j)).toBeGreaterThan(near.x + near.w)
    expect(cx(j)).toBeLessThan(far.x)
    expect(j.y).toBeGreaterThan(me.y + me.h)
    for (const id of ['p1', 'p4']) {
      const r = routes.find((x) => x.id === `${id}-f32`)!
      expect(r.points[0]!.y).toBe(me.y + me.h)
    }
    // The lone family hangs straight below the person.
    const lone = n.get('f33')!
    expect(cx(lone)).toBeGreaterThan(me.x)
    expect(cx(lone)).toBeLessThan(me.x + me.w)
  })

  it('hangs every family below the person when partners are hidden', () => {
    const l = lay(issue, 'descendants', true)
    const n = byId(l.nodes)
    const a = n.get(`p${A}`)!
    const [j1, j2] = [n.get('f20')!, n.get('f21')!]
    for (const j of [j1, j2]) {
      expect(j.y).toBeGreaterThan(a.y + a.h)
      expect(cx(j)).toBeGreaterThan(a.x)
      expect(cx(j)).toBeLessThan(a.x + a.w)
    }
    expect(cx(j1)).not.toBe(cx(j2))
  })

  it('highlights a person’s parents, partners and children, and a family’s lines', () => {
    const routes = routesOf(lay(issue, 'hourglass'))
    expect([...connectedLines(routes, `p${A}`)].sort()).toEqual(
      [
        `f20-p${C}`,
        `f21-p${D}`,
        `f21-p${E}`,
        `f23-p${A}`,
        `p${A}-f20`,
        `p${A}-f21`,
        `p${B}-f20`,
        'p10-f23',
        'p9-f23',
      ].sort(),
    )
    // A sibling's line from the same parents is not A's.
    expect([...connectedLines(routes, `p${D}`)].sort()).toEqual([`f21-p${D}`, `p${A}-f21`].sort())
    expect([...connectedLines(routes, 'f22')].sort()).toEqual(
      [`f22-p${G}`, `f22-p${H}`, `p${C}-f22`, `p${F}-f22`].sort(),
    )
  })
})

describe('connector paths', () => {
  const pts = [
    { x: 0, y: 0 },
    { x: 0, y: 20 },
    { x: 40, y: 20 },
    { x: 40, y: 50 },
  ]
  it('writes right angles', () => {
    expect(sharpPath(pts)).toBe('M 0 0 V 20 H 40 V 50')
  })
  it('rounds corners without overshooting short segments', () => {
    expect(roundedPath(pts, 10)).toBe('M 0 0 L 0 10 Q 0 20 10 20 L 30 20 Q 40 20 40 30 L 40 50')
    expect(
      roundedPath([
        { x: 5, y: 0 },
        { x: 5, y: 10 },
        { x: 5, y: 10 },
        { x: 5, y: 30 },
      ]),
    ).toBe('M 5 0 L 5 5 Q 5 10 5 15 L 5 30')
  })
})
