import type { LayoutEdge, LayoutNode, LayoutSizes, TreeLayout } from './layout'

/** Cards of the lineage style: tall enough for a sprig, a name and a relationship word. */
export const LINEAGE_SIZES: LayoutSizes = { cardW: 168, cardH: 120, repeatW: 140, gapX: 56, rowH: 200, junction: 20 }

export const RINGS_W = 34
export const RINGS_H = 20
/** How far above a row of children the bar across them runs. */
export const DROP = 40
export const LABEL_W = 208
export const LABEL_H = 48
const LABEL_GAP = 48
const FRAME_PAD = 40
const TITLE_H = 150
const MIN_FRAME_W = 720

export interface Point {
  x: number
  y: number
}

export interface Rect {
  x: number
  y: number
  w: number
  h: number
}

export interface LineageEdge extends LayoutEdge {
  /** An SVG path of right angles, in chart coordinates. */
  path: string
  /** Where a line meets a child's card. */
  dot?: Point
}

export interface LineageRow extends Rect {
  /** Generations from the root: -1 parents, 0 the root's own, 1 children. */
  row: number
}

export interface LineageChart {
  nodes: LayoutNode[]
  edges: LineageEdge[]
  rows: LineageRow[]
  frame: Rect
}

const isCard = (n: LayoutNode) => n.kind !== 'junction'
const cx = (n: LayoutNode) => n.x + n.w / 2
const cy = (n: LayoutNode) => n.y + n.h / 2

/**
 * Turns a tree laid out with LINEAGE_SIZES into the lineage style: a pair
 * of rings between each couple at the height of their cards, and every
 * connector an orthogonal path from the couple down to a bar above their
 * children.
 */
export function lineageChart(layout: TreeLayout, s: LayoutSizes = LINEAGE_SIZES): LineageChart {
  const byId = new Map(layout.nodes.map((n) => [n.id, n]))
  const partners = new Map<string, LayoutNode[]>()
  for (const e of layout.edges) {
    const src = byId.get(e.source)
    if (byId.get(e.target)?.kind === 'junction' && src && isCard(src)) {
      partners.set(e.target, [...(partners.get(e.target) ?? []), src])
    }
  }

  const couples = new Set<string>()
  const nodes = layout.nodes.map((n): LayoutNode => {
    if (n.kind !== 'junction') return n
    const ps = partners.get(n.id) ?? []
    let x = cx(n)
    if (ps.length >= 2 && ps.every((p) => Math.abs(cy(p) - cy(ps[0]!)) < 1)) {
      couples.add(n.id)
      const left = ps.filter((p) => cx(p) < x)
      const right = ps.filter((p) => cx(p) > x)
      if (left.length && right.length) {
        const inner = Math.max(...left.map((p) => p.x + p.w))
        const outer = Math.min(...right.map((p) => p.x))
        // An ancestor junction sits over the child, which can be under one of the parents.
        if (x - RINGS_W / 2 < inner || x + RINGS_W / 2 > outer) x = (inner + outer) / 2
      }
      return { ...n, x: x - RINGS_W / 2, y: cy(ps[0]!) - RINGS_H / 2, w: RINGS_W, h: RINGS_H }
    }
    if (ps.length >= 1) {
      const p = ps[0]!
      if (x < p.x || x > p.x + p.w) x = cx(p)
      return { ...n, x: x - 1, y: p.y + p.h + 11, w: 2, h: 2 }
    }
    return { ...n, x: x - 1, y: cy(n) - 1, w: 2, h: 2 }
  })
  const moved = new Map(nodes.map((n) => [n.id, n]))

  const edges: LineageEdge[] = []
  for (const e of layout.edges) {
    const src = moved.get(e.source)
    const dst = moved.get(e.target)
    if (!src || !dst) continue
    if (dst.kind === 'junction' && isCard(src)) {
      edges.push({ ...e, path: partnerPath(src, dst, couples.has(dst.id)) })
    } else if (src.kind === 'junction' && isCard(dst)) {
      const top = Math.round(dst.y / s.rowH) * s.rowH
      edges.push({ ...e, path: childPath(src, dst, top, couples.has(src.id)), dot: { x: cx(dst), y: dst.y } })
    }
  }

  const cards = nodes.filter(isCard)
  const minX = Math.min(...cards.map((n) => n.x))
  const maxX = Math.max(...cards.map((n) => n.x + n.w))
  const minY = Math.min(...cards.map((n) => n.y))
  const maxY = Math.max(...cards.map((n) => n.y + n.h))
  const labelX = minX - LABEL_GAP - LABEL_W
  const rows = [...new Set(cards.map((n) => Math.round(n.y / s.rowH)))]
    .sort((a, b) => a - b)
    .map((row) => ({ row, x: labelX, y: row * s.rowH + s.cardH / 2 - LABEL_H / 2, w: LABEL_W, h: LABEL_H }))

  const left = labelX - FRAME_PAD
  const width = Math.max(maxX + FRAME_PAD - left, MIN_FRAME_W)
  const frame = { x: left, y: minY - TITLE_H, w: width, h: maxY + FRAME_PAD - (minY - TITLE_H) }
  return { nodes, edges, rows, frame }
}

/** From a partner's card to the rings, or straight down when the other partner is unknown. */
export function partnerPath(card: LayoutNode, junction: LayoutNode, couple: boolean): string {
  const jx = cx(junction)
  if (couple) {
    const y = cy(junction)
    return jx > cx(card) ? `M ${card.x + card.w} ${y} H ${junction.x}` : `M ${card.x} ${y} H ${junction.x + junction.w}`
  }
  return `M ${jx} ${card.y + card.h} V ${cy(junction)}`
}

/** From a couple down to the bar above the children's row, along it, and down to the child. */
export function childPath(junction: LayoutNode, child: LayoutNode, rowTop: number, couple: boolean): string {
  const x = cx(junction)
  const start = couple ? junction.y + junction.h : cy(junction)
  const bar = rowTop - DROP
  return `M ${x} ${start} V ${bar} H ${cx(child)} V ${child.y}`
}

const numerals: [number, string][] = [
  [1000, 'M'],
  [900, 'CM'],
  [500, 'D'],
  [400, 'CD'],
  [100, 'C'],
  [90, 'XC'],
  [50, 'L'],
  [40, 'XL'],
  [10, 'X'],
  [9, 'IX'],
  [5, 'V'],
  [4, 'IV'],
  [1, 'I'],
]

export function roman(n: number): string {
  let out = ''
  for (const [value, letters] of numerals) {
    for (; n >= value; n -= value) out += letters
  }
  return out
}

/** The earliest birth year in the tree, for the "Est." line; '' when no one has one. */
export function earliestYear(persons: Iterable<{ birthDate: string }>): string {
  let min = Infinity
  for (const p of persons) {
    const y = Number(p.birthDate.match(/\b(\d{3,4})\b/)?.[1])
    if (y > 0 && y < min) min = y
  }
  return Number.isFinite(min) ? String(min) : ''
}
