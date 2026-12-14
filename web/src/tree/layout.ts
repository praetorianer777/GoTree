import {
  buildAncestors,
  buildDescendants,
  primaryParentFamily,
  type AncestorNode,
  type DescendantFamily,
  type DescendantNode,
  type TreeIndex,
} from './model'

export const CARD_W = 180
export const CARD_H = 64
export const REPEAT_W = 132
export const GAP_X = 36
export const ROW_H = 140
export const JUNCTION = 12

/** Card and spacing sizes; the lineage style uses larger cards. */
export interface LayoutSizes {
  cardW: number
  cardH: number
  repeatW: number
  gapX: number
  rowH: number
  junction: number
}

export const DEFAULT_SIZES: LayoutSizes = { cardW: CARD_W, cardH: CARD_H, repeatW: REPEAT_W, gapX: GAP_X, rowH: ROW_H, junction: JUNCTION }

export type NodeKind = 'person' | 'junction' | 'unknown' | 'repeat'

/** A positioned node; x/y is the top-left corner, as React Flow expects. */
export interface LayoutNode {
  id: string
  kind: NodeKind
  x: number
  y: number
  w: number
  h: number
  personId?: number
  familyId?: number
  root?: boolean
}

export interface LayoutEdge {
  id: string
  source: string
  target: string
}

export interface TreeLayout {
  nodes: LayoutNode[]
  edges: LayoutEdge[]
  sizes: LayoutSizes
}

export type TreeView = 'pedigree' | 'descendants' | 'hourglass' | 'family'

export interface LayoutOptions {
  view: TreeView
  generations: number
  /** Hide partners who are not descendants of the root. */
  bloodOnly: boolean
  sizes?: LayoutSizes
}

const personId = (id: number) => `p${id}`
const junctionId = (familyId: number) => `f${familyId}`
/** How far below a card a family hangs that has no partner beside it. */
export const HANG = 6
const hangY = (s: LayoutSizes, row: number) => row * s.rowH + s.cardH + HANG + s.junction / 2
const midY = (s: LayoutSizes, row: number) => row * s.rowH + s.cardH / 2

/**
 * Minimal tidy layout for trees with nodes of different widths: each
 * subtree is as wide as its node or its children side by side, and a node
 * is centered over its children. d3.tree assumes one node size, but a
 * couple is two or three cards wide.
 */
interface Box {
  width: number
  children: Box[]
  /** Called with the node's center x once it is known. */
  place: (centerX: number) => void
}

function span(b: Box, gap: number): number {
  const kids = b.children.reduce((sum, c, i) => sum + span(c, gap) + (i > 0 ? gap : 0), 0)
  return Math.max(b.width, kids)
}

function arrange(b: Box, centerX: number, gap: number) {
  b.place(centerX)
  const total = b.children.reduce((sum, c, i) => sum + span(c, gap) + (i > 0 ? gap : 0), 0)
  let left = centerX - total / 2
  for (const c of b.children) {
    const w = span(c, gap)
    arrange(c, left + w / 2, gap)
    left += w + gap
  }
}

class Builder {
  constructor(readonly s: LayoutSizes) {}

  nodes = new Map<string, LayoutNode>()
  edges = new Map<string, LayoutEdge>()

  node(n: LayoutNode) {
    if (!this.nodes.has(n.id)) this.nodes.set(n.id, n)
    return n.id
  }

  edge(source: string, target: string) {
    const id = `${source}-${target}`
    this.edges.set(id, { id, source, target })
  }

  junction(familyId: number, cx: number, cy: number) {
    const j = this.s.junction
    return this.node({ id: junctionId(familyId), kind: 'junction', familyId, x: cx - j / 2, y: cy - j / 2, w: j, h: j })
  }

  result(): TreeLayout {
    return { nodes: [...this.nodes.values()], edges: [...this.edges.values()], sizes: this.s }
  }
}

function cardNode(s: LayoutSizes, n: AncestorNode | DescendantNode | { kind: 'unknown'; key: string }, cx: number, row: number, rootId: number): LayoutNode {
  const y = row * s.rowH
  switch (n.kind) {
    case 'person':
      return { id: personId(n.personId), kind: 'person', personId: n.personId, x: cx - s.cardW / 2, y, w: s.cardW, h: s.cardH, root: n.personId === rootId }
    case 'repeat':
      return { id: `r-${n.key}`, kind: 'repeat', personId: n.personId, x: cx - s.repeatW / 2, y: y + 8, w: s.repeatW, h: s.cardH - 16 }
    case 'unknown':
      return { id: `u-${n.key}`, kind: 'unknown', x: cx - s.cardW / 2, y: y + 8, w: s.cardW, h: s.cardH - 16 }
  }
}

/** Ancestors above the root: row 0 is the root, row -1 the parents, … */
function layoutAncestors(b: Builder, root: AncestorNode, rootId: number) {
  const s = b.s
  const families: string[] = []
  const toBox = (n: AncestorNode, row: number, childOf?: string): Box => ({
    width: n.kind === 'repeat' ? s.repeatW : s.cardW,
    children: n.kind === 'person' ? n.parents.map((p) => toBox(p, row - 1, n.familyId !== undefined ? junctionId(n.familyId) : undefined)) : [],
    place: (cx) => {
      const id = b.node(cardNode(s, n, cx, row, rootId))
      if (childOf) b.edge(id, childOf)
      if (n.kind === 'person' && n.familyId !== undefined) {
        const j = b.junction(n.familyId, cx, midY(s, row - 1))
        families.push(j)
        b.edge(j, id)
      }
    },
  })
  arrange(toBox(root, 0), 0, s.gapX)
  // The parents are placed after their child, so their junction is moved
  // between them only now: above the child where that is in the gap.
  const partners = new Map<string, LayoutNode[]>()
  for (const e of b.edges.values()) {
    const src = b.nodes.get(e.source)
    if (src && src.kind !== 'junction') partners.set(e.target, [...(partners.get(e.target) ?? []), src])
  }
  for (const id of families) {
    const j = b.nodes.get(id)!
    const [left, right] = (partners.get(id) ?? []).sort((a, c) => a.x - c.x)
    if (!left || !right) continue
    const inner = left.x + left.w + j.w / 2 + 4
    const outer = right.x - j.w / 2 - 4
    const x = inner <= outer ? Math.min(Math.max(j.x + j.w / 2, inner), outer) : (left.x + left.w + right.x) / 2
    j.x = x - j.w / 2
  }
}

/**
 * Descendants below the root. Each partner stands beside the person, the
 * first on the right, the second on the left and so on outwards, with the
 * couple's junction on the line between them. A family without a partner
 * card hangs below the person; so does the family of a partner who is not
 * next to the person, with its own line to each of them. Children follow in
 * the order of their family's junction, left to right.
 */
function layoutDescendants(b: Builder, root: DescendantNode, rootId: number, bloodOnly: boolean) {
  const s = b.s
  const partnerWidth = (f: DescendantFamily) => (bloodOnly || f.partnerId === null ? 0 : f.partnerRepeat ? s.repeatW : s.cardW)
  const sideWidth = (side: DescendantFamily[]) => side.reduce((sum, f) => sum + s.gapX + partnerWidth(f), 0)

  const toBox = (n: DescendantNode, row: number, childOf?: string): Box & { selfX: number } => {
    const fams = n.kind === 'person' ? n.families : []
    const drawn = fams.filter((f) => partnerWidth(f) > 0)
    const right = drawn.filter((_, i) => i % 2 === 0)
    const left = drawn.filter((_, i) => i % 2 === 1)
    const lone = fams.filter((f) => partnerWidth(f) === 0)
    const leftW = sideWidth(left)
    const width = leftW + s.cardW + sideWidth(right)
    const order = [...[...left].reverse(), ...lone, ...right]
    return {
      width,
      selfX: leftW + s.cardW / 2,
      children: order.flatMap((f) => f.children.map((c) => toBox(c, row + 1, junctionId(f.familyId)))),
      place: (cx) => {
        const selfLeft = cx - width / 2 + leftW
        const self = b.node(cardNode(s, n, selfLeft + s.cardW / 2, row, rootId))
        if (childOf) b.edge(childOf, self)
        const side = (fs: DescendantFamily[], dir: 1 | -1) => {
          let edge = dir > 0 ? selfLeft + s.cardW : selfLeft
          fs.forEach((f, i) => {
            const pw = partnerWidth(f)
            const px = dir > 0 ? edge + s.gapX : edge - s.gapX - pw
            const partner = f.partnerRepeat
              ? b.node({ id: `r-${n.key}-${f.familyId}`, kind: 'repeat', personId: f.partnerId!, x: px, y: row * s.rowH + 8, w: pw, h: s.cardH - 16 })
              : b.node({ id: personId(f.partnerId!), kind: 'person', personId: f.partnerId!, x: px, y: row * s.rowH, w: pw, h: s.cardH })
            const j = b.junction(f.familyId, edge + (dir * s.gapX) / 2, i === 0 ? midY(s, row) : hangY(s, row))
            b.edge(self, j)
            b.edge(partner, j)
            edge = dir > 0 ? px + pw : px
          })
        }
        side(right, 1)
        side(left, -1)
        lone.forEach((f, i) => b.edge(self, b.junction(f.familyId, selfLeft + (s.cardW * (i + 1)) / (lone.length + 1), hangY(s, row))))
      },
    }
  }
  const box = toBox(root, 0)
  // Center the root card, not the whole couple, on x = 0 so the ancestor
  // half of an hourglass lines up with it.
  arrange(box, box.width / 2 - box.selfX, s.gapX)
}

export function layoutTree(idx: TreeIndex, opts: LayoutOptions): TreeLayout {
  const b = new Builder(opts.sizes ?? DEFAULT_SIZES)
  const root = idx.rootId
  const gens = opts.view === 'family' ? 1 : opts.generations

  if (opts.view === 'pedigree' || opts.view === 'hourglass' || opts.view === 'family') {
    layoutAncestors(b, buildAncestors(idx, root, gens), root)
  }
  if (opts.view === 'descendants' || opts.view === 'hourglass' || opts.view === 'family') {
    layoutDescendants(b, buildDescendants(idx, root, gens), root, opts.bloodOnly)
  }
  if (opts.view === 'family') addSiblings(b, idx, root)
  clearDrops(b)
  return b.result()
}

/**
 * Cards of equal width put junctions and child cards on one grid, so a
 * family's line down from its junction can fall exactly on the line into
 * another family's child and read as one. Such a junction moves sideways
 * within its gap, or along the card it hangs from.
 */
function clearDrops(b: Builder) {
  const s = b.s
  const nodes = [...b.nodes.values()]
  const cards = nodes.filter((n) => n.kind !== 'junction')
  const rowOf = (y: number) => Math.floor(y / s.rowH)
  const kids = new Map<string, LayoutNode[]>()
  for (const e of b.edges.values()) {
    const child = b.nodes.get(e.target)
    if (b.nodes.get(e.source)?.kind === 'junction' && child && child.kind !== 'junction') kids.set(e.source, [...(kids.get(e.source) ?? []), child])
  }
  for (const j of nodes) {
    if (j.kind !== 'junction' || !kids.has(j.id)) continue
    const x = j.x + j.w / 2
    const row = rowOf(j.y + j.h / 2)
    const others = [...kids]
      .filter(([id]) => id !== j.id)
      .flatMap(([, cs]) => cs)
      .filter((c) => rowOf(c.y + s.cardH / 2) === row + 1)
      .map((c) => c.x + c.w / 2)
    const clear = (cx: number) => others.every((o) => Math.abs(o - cx) >= 8)
    if (clear(x)) continue
    const parents = cards.filter((c) => rowOf(c.y + s.cardH / 2) === row)
    const under = parents.find((c) => x > c.x && x < c.x + c.w)
    const [lo, hi] = under
      ? [under.x + under.w / 4, under.x + (under.w * 3) / 4]
      : [
          Math.max(...parents.filter((c) => c.x + c.w <= x).map((c) => c.x + c.w)) + j.w / 2 + 2,
          Math.min(...parents.filter((c) => c.x >= x).map((c) => c.x)) - j.w / 2 - 2,
        ]
    const to = [10, -10, 14, -14, 18, -18].map((d) => x + d).find((cx) => cx >= lo && cx <= hi && clear(cx))
    if (to !== undefined) j.x = to - j.w / 2
  }
}

/** Siblings stand left of everyone else in the root's row, under the parents' junction. */
function addSiblings(b: Builder, idx: TreeIndex, rootId: number) {
  const s = b.s
  const fam = primaryParentFamily(idx, rootId)
  if (!fam) return
  const siblings = fam.children.map((c) => c.personId).filter((id) => id !== rootId && idx.persons.has(id))
  if (siblings.length === 0) return
  const j = junctionId(fam.id)
  if (!b.nodes.has(j)) {
    b.junction(fam.id, 0, -(s.rowH - s.cardH) / 2)
    b.edge(j, personId(rootId))
  }
  const rowLeft = Math.min(...[...b.nodes.values()].filter((n) => n.kind !== 'junction' && Math.abs(n.y) < s.cardH).map((n) => n.x))
  siblings.forEach((id, i) => {
    const node = b.node({
      id: personId(id),
      kind: 'person',
      personId: id,
      x: rowLeft - (i + 1) * (s.cardW + s.gapX),
      y: 0,
      w: s.cardW,
      h: s.cardH,
    })
    b.edge(j, node)
  })
}
