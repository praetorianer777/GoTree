import { HANG, type LayoutEdge, type LayoutNode, type LayoutSizes } from './layout'

export interface Point {
  x: number
  y: number
}

/** A connector as a polyline of right angles, in chart coordinates. */
export interface Route extends LayoutEdge {
  /** The junction id of the family the line belongs to. */
  family: string
  /** A partner's line to the junction, or the junction's line to a child. */
  kind: 'partner' | 'child'
  points: Point[]
}

/** Vertical distance between the bars of two families above one row. */
export const LANE_STEP = 14
/** The lowest a bar may run above the children's cards. */
const MIN_DROP = 12
/** Bars closer than this horizontally would read as one line. */
const LANE_CLEARANCE = 10

const cx = (n: LayoutNode) => n.x + n.w / 2
const cy = (n: LayoutNode) => n.y + n.h / 2

/**
 * Routes every connector of a laid-out tree. A partner reaches the junction
 * sideways when it sits on the line between the couple, else from below the
 * card. Each family drops from its junction to a bar of its own above its
 * children: families whose bars would overlap get bars at different heights,
 * so the lines of two families never merge.
 */
export function routeEdges(nodes: LayoutNode[], edges: LayoutEdge[], s: LayoutSizes): Route[] {
  const byId = new Map(nodes.map((n) => [n.id, n]))
  const routes: Route[] = []
  const drops: { e: LayoutEdge; j: LayoutNode; child: LayoutNode; top: number }[] = []
  for (const e of edges) {
    const src = byId.get(e.source)
    const dst = byId.get(e.target)
    if (!src || !dst) continue
    if (dst.kind === 'junction' && src.kind !== 'junction') {
      routes.push({ ...e, family: dst.id, kind: 'partner', points: partnerRoute(src, dst) })
    } else if (src.kind === 'junction' && dst.kind !== 'junction') {
      drops.push({ e, j: src, child: dst, top: Math.round(dst.y / s.rowH) * s.rowH })
    }
  }

  const spans = new Map<number, Map<string, { lo: number; hi: number }>>()
  for (const { j, child, top } of drops) {
    const row = spans.get(top) ?? new Map<string, { lo: number; hi: number }>()
    spans.set(top, row)
    const span = row.get(j.id) ?? { lo: cx(j), hi: cx(j) }
    row.set(j.id, { lo: Math.min(span.lo, cx(child)), hi: Math.max(span.hi, cx(child)) })
  }
  const barY = new Map<string, number>()
  for (const [top, row] of spans) {
    const lanes: { lo: number; hi: number }[][] = []
    const lane = new Map<string, number>()
    for (const [id, span] of [...row].sort((a, b) => a[1].lo - b[1].lo || a[1].hi - b[1].hi)) {
      let k = lanes.findIndex((l) => l.every((o) => span.lo > o.hi + LANE_CLEARANCE || o.lo > span.hi + LANE_CLEARANCE))
      if (k < 0) k = lanes.push([]) - 1
      lanes[k]!.push(span)
      lane.set(id, k)
    }
    const above = top - s.rowH + s.cardH
    const lo = above + HANG + s.junction + 6
    const hi = top - MIN_DROP
    const n = lanes.length
    const step = n > 1 ? Math.min(LANE_STEP, (hi - lo) / (n - 1)) : 0
    const first = Math.min(
      Math.max(top - (s.rowH - s.cardH) / 2 - ((n - 1) * step) / 2, lo),
      Math.max(lo, hi - (n - 1) * step),
    )
    for (const [id, k] of lane) barY.set(`${top}:${id}`, first + k * step)
  }

  for (const { e, j, child, top } of drops) {
    const x = cx(j)
    const y = barY.get(`${top}:${j.id}`)!
    routes.push({
      ...e,
      family: j.id,
      kind: 'child',
      points: [
        { x, y: j.y + j.h },
        { x, y },
        { x: cx(child), y },
        { x: cx(child), y: child.y },
      ],
    })
  }
  return routes
}

function partnerRoute(card: LayoutNode, j: LayoutNode): Point[] {
  const jx = cx(j)
  const jy = cy(j)
  if (jy > card.y && jy < card.y + card.h) {
    return jx > cx(card)
      ? [
          { x: card.x + card.w, y: jy },
          { x: j.x, y: jy },
        ]
      : [
          { x: card.x, y: jy },
          { x: j.x + j.w, y: jy },
        ]
  }
  // A junction away from the card is reached from a point of its own on the
  // card's lower edge, so the lines to two such families do not share a stem.
  const inset = card.w / 4
  const x = Math.min(Math.max(jx, card.x + inset), card.x + card.w - inset)
  const bottom = card.y + card.h
  if (Math.abs(x - jx) < 0.5)
    return [
      { x: jx, y: bottom },
      { x: jx, y: jy },
    ]
  return [
    { x, y: bottom },
    { x, y: jy },
    { x: jx < x ? j.x + j.w : j.x, y: jy },
  ]
}

/** The lines to highlight for a person or a junction: their parents' couple and the line down to them, and all lines of their own families. */
export function connectedLines(routes: Route[], id: string): Set<string> {
  const own = new Set<string>()
  const parents = new Set<string>()
  for (const r of routes) {
    if (r.family === id || (r.kind === 'partner' && r.source === id)) own.add(r.family)
    if (r.kind === 'child' && r.target === id) parents.add(r.family)
  }
  return new Set(
    routes
      .filter((r) => own.has(r.family) || (parents.has(r.family) && (r.kind === 'partner' || r.target === id)))
      .map((r) => r.id),
  )
}

/** The polyline as an SVG path of right angles. */
export function sharpPath(points: Point[]): string {
  const [first, ...rest] = points
  if (!first) return ''
  let prev = first
  const out = [`M ${first.x} ${first.y}`]
  for (const p of rest) {
    out.push(p.x === prev.x ? `V ${p.y}` : p.y === prev.y ? `H ${p.x}` : `L ${p.x} ${p.y}`)
    prev = p
  }
  return out.join(' ')
}

/** The polyline as an SVG path with rounded corners. */
export function roundedPath(points: Point[], radius = 10): string {
  const pts = points.filter((p, i) => i === 0 || p.x !== points[i - 1]!.x || p.y !== points[i - 1]!.y)
  const [first] = pts
  if (!first) return ''
  const out = [`M ${first.x} ${first.y}`]
  for (let i = 1; i < pts.length; i++) {
    const p = pts[i]!
    const next = pts[i + 1]
    if (!next) {
      out.push(`L ${p.x} ${p.y}`)
      break
    }
    const prev = pts[i - 1]!
    const inLen = Math.hypot(p.x - prev.x, p.y - prev.y)
    const outLen = Math.hypot(next.x - p.x, next.y - p.y)
    const r = Math.min(radius, inLen / 2, outLen / 2)
    const a = { x: p.x - ((p.x - prev.x) / inLen) * r, y: p.y - ((p.y - prev.y) / inLen) * r }
    const b = { x: p.x + ((next.x - p.x) / outLen) * r, y: p.y + ((next.y - p.y) / outLen) * r }
    out.push(`L ${a.x} ${a.y}`, `Q ${p.x} ${p.y} ${b.x} ${b.y}`)
  }
  return out.join(' ')
}
