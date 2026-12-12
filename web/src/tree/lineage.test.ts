import { describe, expect, it } from 'vitest'
import type { PersonRef, Sex, TreeFamily, TreeGraph } from '../api/types'
import i18n from '../i18n'
import { kinWords } from './kin'
import { layoutTree, type LayoutNode, type TreeView } from './layout'
import { DROP, earliestYear, LINEAGE_SIZES, lineageChart, RINGS_W, roman } from './lineage'
import { indexGraph } from './model'

const t = i18n.t.bind(i18n)

const person = (id: number, sex: Sex = 'U', birthDate = ''): PersonRef => ({
  id,
  givenNames: `P${id}`,
  surname: '',
  sex,
  birthDate,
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

// 1 is the root. Parents 2 & 3, grandparents 4 & 5 (of 2) and 6 (of 3, other
// parent unknown). Sibling 7, half-sibling 15 (of 2 and 16). Partner 8 with
// children 10 and 11; 10 has partner 13 and child 14.
const sexes: Record<number, Sex> = {
  2: 'M',
  3: 'F',
  4: 'M',
  5: 'F',
  6: 'F',
  7: 'F',
  8: 'F',
  10: 'M',
  11: 'F',
  13: 'F',
  14: 'M',
  15: 'M',
  16: 'F',
}
const graph: TreeGraph = {
  rootId: 1,
  persons: Object.fromEntries(
    [1, 2, 3, 4, 5, 6, 7, 8, 10, 11, 13, 14, 15, 16].map((id) => [
      String(id),
      person(id, sexes[id], id === 4 ? 'ABT 1890' : ''),
    ]),
  ),
  families: [
    fam(100, 2, 3, [1, 7]),
    fam(101, 4, 5, [2]),
    fam(102, 6, null, [3]),
    fam(103, 1, 8, [10, 11]),
    fam(105, 10, 13, [14]),
    fam(106, 2, 16, [15]),
  ],
  truncated: false,
}
const idx = indexGraph(graph)
const chart = (view: TreeView, generations = 3) =>
  lineageChart(layoutTree(idx, { view, generations, bloodOnly: false, sizes: LINEAGE_SIZES }))
const byId = (nodes: LayoutNode[]) => new Map(nodes.map((n) => [n.id, n]))
const cx = (n: LayoutNode) => n.x + n.w / 2
const cy = (n: LayoutNode) => n.y + n.h / 2

describe('lineage chart', () => {
  it('lays out generations as rows of 168 × 120 cards', () => {
    const { nodes } = chart('hourglass')
    const n = byId(nodes)
    expect(n.get('p1')).toMatchObject({ y: 0, w: 168, h: 120 })
    expect(n.get('p2')!.y).toBe(-LINEAGE_SIZES.rowH)
    expect(n.get('p4')!.y).toBe(-2 * LINEAGE_SIZES.rowH)
    expect(n.get('p10')!.y).toBe(LINEAGE_SIZES.rowH)
  })

  it('puts the rings between a couple, at the height of their cards', () => {
    const n = byId(chart('pedigree').nodes)
    const rings = n.get('f100')!
    const [father, mother] = [n.get('p2')!, n.get('p3')!]
    expect(rings.w).toBe(RINGS_W)
    expect(cy(rings)).toBe(cy(father))
    expect(rings.x).toBeGreaterThanOrEqual(father.x + father.w)
    expect(rings.x + rings.w).toBeLessThanOrEqual(mother.x)
  })

  it('joins partners to the rings with horizontal lines', () => {
    const { nodes, edges } = chart('pedigree')
    const n = byId(nodes)
    const rings = n.get('f100')!
    const father = n.get('p2')!
    const y = cy(rings)
    expect(edges.find((e) => e.id === 'p2-f100')!.path).toBe(`M ${father.x + father.w} ${y} H ${rings.x}`)
    expect(edges.find((e) => e.id === 'p3-f100')!.path).toBe(`M ${n.get('p3')!.x} ${y} H ${rings.x + rings.w}`)
  })

  it('drops from the couple to a bar above the children, with a dot on each child', () => {
    const { nodes, edges } = chart('descendants')
    const n = byId(nodes)
    const rings = n.get('f103')!
    const bar = LINEAGE_SIZES.rowH - DROP
    for (const id of ['p10', 'p11']) {
      const child = n.get(id)!
      const e = edges.find((x) => x.id === `f103-${id}`)!
      expect(e.path).toBe(`M ${cx(rings)} ${rings.y + rings.h} V ${bar} H ${cx(child)} V ${child.y}`)
      expect(e.dot).toEqual({ x: cx(child), y: child.y })
    }
  })

  it('runs a single parent straight down', () => {
    const { nodes, edges } = chart('pedigree')
    const n = byId(nodes)
    const j = n.get('f102')!
    // f102 has an "unknown" placeholder, so it is still a couple.
    expect(j.w).toBe(RINGS_W)
    expect(edges.find((e) => e.id === 'p6-f102')!.path).toMatch(/^M [-\d.]+ [-\d.]+ H /)

    const lone = lineageChart(
      layoutTree(indexGraph({ ...graph, families: [fam(200, 1, null, [10])] }), {
        view: 'descendants',
        generations: 1,
        bloodOnly: false,
        sizes: LINEAGE_SIZES,
      }),
    )
    const m = byId(lone.nodes)
    const root = m.get('p1')!
    const point = m.get('f200')!
    expect(point.w).toBe(2)
    expect(lone.edges.find((e) => e.id === 'p1-f200')!.path).toBe(`M ${cx(point)} ${root.y + root.h} V ${cy(point)}`)
  })

  it('every connector is made of right angles', () => {
    for (const view of ['pedigree', 'descendants', 'hourglass', 'family'] as const) {
      for (const e of chart(view).edges) {
        expect(e.path, e.id).toMatch(/^M -?[\d.]+ -?[\d.]+( [HV] -?[\d.]+)+$/)
      }
    }
  })

  it('labels each generation on the left and frames the whole chart', () => {
    const { nodes, rows, frame } = chart('hourglass', 2)
    expect(rows.map((r) => r.row)).toEqual([-2, -1, 0, 1, 2])
    const minX = Math.min(...nodes.filter((n) => n.kind !== 'junction').map((n) => n.x))
    for (const r of rows) {
      expect(r.x + r.w).toBeLessThan(minX)
      expect(r.y + r.h / 2).toBe(r.row * LINEAGE_SIZES.rowH + LINEAGE_SIZES.cardH / 2)
    }
    for (const n of [...nodes, ...rows]) {
      expect(n.x).toBeGreaterThan(frame.x)
      expect(n.x + n.w).toBeLessThan(frame.x + frame.w)
      expect(n.y).toBeGreaterThan(frame.y)
      expect(n.y + n.h).toBeLessThan(frame.y + frame.h)
    }
  })
})

describe('lineage text', () => {
  it('names every relative from the root', () => {
    const words = kinWords(idx, t)
    expect(Object.fromEntries(words)).toEqual({
      2: 'father',
      3: 'mother',
      4: 'grandfather',
      5: 'grandmother',
      6: 'grandmother',
      7: 'sister',
      8: 'wife',
      10: 'son',
      11: 'daughter',
      13: 'daughter-in-law',
      14: 'grandson',
      15: 'half-brother',
      16: 'stepmother',
    })
  })

  it('writes roman numerals and finds the earliest year', () => {
    expect([1, 4, 9, 14, 40].map(roman)).toEqual(['I', 'IV', 'IX', 'XIV', 'XL'])
    expect(earliestYear(Object.values(graph.persons))).toBe('1890')
    expect(earliestYear([{ birthDate: '' }])).toBe('')
  })
})
