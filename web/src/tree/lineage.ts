import type { LayoutNode, LayoutSizes, TreeLayout } from './layout'
import { routeEdges, sharpPath, type Point, type Route } from './routes'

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

export type { Point }

export interface Rect {
  x: number
  y: number
  w: number
  h: number
}

export interface LineageEdge extends Route {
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
 * of rings between each couple at the height of their cards, a bare point
 * for a family that hangs below one card, and every connector an
 * orthogonal path from the couple down to a bar above their children.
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

  const nodes = layout.nodes.map((n): LayoutNode => {
    if (n.kind !== 'junction') return n
    const ps = partners.get(n.id) ?? []
    let x = cx(n)
    const y = cy(n)
    if (ps.some((p) => y > p.y && y < p.y + p.h)) {
      const left = ps.filter((p) => cx(p) < x)
      const right = ps.filter((p) => cx(p) > x)
      if (left.length && right.length) {
        const inner = Math.max(...left.map((p) => p.x + p.w))
        const outer = Math.min(...right.map((p) => p.x))
        if (x - RINGS_W / 2 < inner || x + RINGS_W / 2 > outer) x = (inner + outer) / 2
      }
      return { ...n, x: x - RINGS_W / 2, y: y - RINGS_H / 2, w: RINGS_W, h: RINGS_H }
    }
    return { ...n, x: x - 1, y: y - 1, w: 2, h: 2 }
  })

  const edges: LineageEdge[] = routeEdges(nodes, layout.edges, s).map((r) => {
    const last = r.points[r.points.length - 1]!
    return { ...r, path: sharpPath(r.points), dot: r.kind === 'child' ? last : undefined }
  })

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
