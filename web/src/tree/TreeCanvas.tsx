import {
  Background,
  Controls,
  MiniMap,
  Panel,
  ReactFlow,
  ReactFlowProvider,
  useReactFlow,
  type Edge,
  type Node,
} from '@xyflow/react'
import '@xyflow/react/dist/style.css'
import { useEffect, useId, useMemo, useRef, useState, type KeyboardEvent } from 'react'
import { useTranslation } from 'react-i18next'
import type { TFunction } from 'i18next'
import { fullName } from '../lib/people'
import { useDark } from '../lib/theme'
import { kinWords } from './kin'
import type { LayoutNode, TreeLayout } from './layout'
import { earliestYear, lineageChart, roman } from './lineage'
import type { FrameData, GenerationData, LineageEdgeData, LineagePersonData } from './lineageNodes'
import type { TreeIndex } from './model'
import { edgeTypes, nodeTypes } from './nodeTypes'
import type { JunctionNodeData, PersonNodeData, RepeatNodeData, RouteEdgeData } from './nodes'
import { connectedLines, roundedPath, routeEdges } from './routes'
import { TreeSearch } from './TreeSearch'

interface Props {
  layout: TreeLayout
  index: TreeIndex
  selectedId: number | null
  onSelect: (id: number) => void
  onCenter: (id: number) => void
  /** Draws the printed generational lineage instead of the classic chart. */
  lineageStyle?: boolean
  /** Shown in the lineage style's frame; defaults to "The family tree". */
  title?: string
}

export function TreeCanvas(props: Props) {
  return (
    <ReactFlowProvider>
      <Canvas {...props} />
    </ReactFlowProvider>
  )
}

const center = (n: LayoutNode) => ({ x: n.x + n.w / 2, y: n.y + n.h / 2 })

/** The nearest person card in an arrow key's direction, preferring the same column or row. */
function neighbour(nodes: LayoutNode[], from: LayoutNode, key: string): LayoutNode | undefined {
  const c = center(from)
  let best: LayoutNode | undefined
  let bestScore = Infinity
  for (const n of nodes) {
    if (n.kind !== 'person' || n.id === from.id) continue
    const d = center(n)
    const dx = d.x - c.x
    const dy = d.y - c.y
    let ok: boolean
    let score: number
    switch (key) {
      case 'ArrowUp':
        ok = dy < -1
        score = -dy * 1000 + Math.abs(dx)
        break
      case 'ArrowDown':
        ok = dy > 1
        score = dy * 1000 + Math.abs(dx)
        break
      case 'ArrowLeft':
        ok = Math.abs(dy) < 1 && dx < 0
        score = -dx
        break
      default:
        ok = Math.abs(dy) < 1 && dx > 0
        score = dx
    }
    if (ok && score < bestScore) {
      best = n
      bestScore = score
    }
  }
  return best
}

/** The chart's background colour per style, light and dark. Classic follows the theme; Lineage keeps its parchment. */
const grounds = {
  classic: ['var(--gt-n-50)', 'var(--gt-n-950)'],
  lineage: ['#FAF6EC', '#16140e'],
}

const capitalize = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)

/** "Grandparents", "Paul's generation", "Children", … for a row relative to the root. */
function rowName(t: TFunction, row: number, name: string): string {
  if (row === 0) return t('tree.lineage.rows.self', { name })
  const n = Math.abs(row)
  const dir = row < 0 ? 'up' : 'down'
  return n <= 4 ? t(`tree.lineage.rows.${dir}${n as 1 | 2 | 3 | 4}`) : t(`tree.lineage.rows.${dir}N`, { count: n - 2 })
}

function Canvas({ layout, index, selectedId, onSelect, onCenter, lineageStyle = false, title }: Props) {
  const { t } = useTranslation()
  const flow = useReactFlow()
  const dark = useDark()
  const helpId = useId()
  const rootId = index.rootId
  const [focusId, setFocusId] = useState<number>(rootId)
  const [hot, setHot] = useState<string | null>(null)
  const [prevRoot, setPrevRoot] = useState(rootId)
  // A new root moves the single tab stop back to it.
  if (prevRoot !== rootId) {
    setPrevRoot(rootId)
    setFocusId(rootId)
  }

  const byPerson = useMemo(
    () => new Map(layout.nodes.filter((n) => n.kind === 'person').map((n) => [n.personId!, n])),
    [layout],
  )

  const shown = useMemo(
    () => [...byPerson.keys()].flatMap((id) => index.persons.get(id) ?? []),
    [byPerson, index],
  )

  const card = (id: number) => document.querySelector<HTMLElement>(`[data-tree-person="${id}"]`)

  const cancelFocus = useRef(() => {})
  useEffect(() => () => cancelFocus.current(), [])

  const reveal = (id: number, focus: boolean, duration = 250) => {
    const n = byPerson.get(id)
    if (!n) return
    const c = center(n)
    void flow.setCenter(c.x, c.y, { zoom: Math.max(flow.getZoom(), 0.8), duration })
    setFocusId(id)
    if (!focus) return
    cancelFocus.current()
    // The focus lands a frame or a pan later; if the user has put it somewhere
    // else by then, such as the search box, it stays there. Body means the
    // card that had it scrolled out of a large tree.
    const from = document.activeElement
    const moved = () => document.activeElement !== from && document.activeElement !== document.body
    let timer: ReturnType<typeof setTimeout> | undefined
    const frame = requestAnimationFrame(() => {
      if (moved()) return
      const el = card(id)
      // Large trees only render the cards in view; this one appears once the pan ends.
      if (el) el.focus()
      else timer = setTimeout(() => moved() || card(id)?.focus(), duration + 50)
    })
    cancelFocus.current = () => {
      cancelAnimationFrame(frame)
      clearTimeout(timer)
    }
  }

  const leaveSearch = () => {
    const current = card(focusId)
    // Large trees only render the cards in view, so the tab stop may need panning to.
    if (current) current.focus({ preventScroll: true })
    else reveal(focusId, true)
  }

  const onKey = (id: number, e: KeyboardEvent<HTMLButtonElement>) => {
    if (!e.key.startsWith('Arrow')) return
    const from = byPerson.get(id)
    const to = from && neighbour(layout.nodes, from, e.key)
    e.preventDefault()
    if (to) reveal(to.personId!, true)
  }

  const onJunctionKey = (id: string, e: KeyboardEvent<Element>) => {
    if (!e.key.startsWith('Arrow')) return
    const from = layout.nodes.find((n) => n.id === id)
    const to = from && neighbour(layout.nodes, from, e.key)
    e.preventDefault()
    if (to) reveal(to.personId!, true)
  }

  // Each person's families: those they are a partner in and the one they are a child of.
  const junctionsOf = useMemo(() => {
    const kinds = new Map(layout.nodes.map((n) => [n.id, n]))
    const out = new Map<number, Set<string>>()
    for (const e of layout.edges) {
      for (const [a, b] of [
        [e.source, e.target],
        [e.target, e.source],
      ] as const) {
        const p = kinds.get(a)
        if (p?.kind === 'person' && kinds.get(b)?.kind === 'junction') {
          out.set(p.personId!, (out.get(p.personId!) ?? new Set()).add(b))
        }
      }
    }
    return out
  }, [layout])

  const lineage = useMemo(() => (lineageStyle ? lineageChart(layout) : null), [layout, lineageStyle])
  const routes = useMemo(
    () => lineage?.edges ?? routeEdges(layout.nodes, layout.edges, layout.sizes),
    [layout, lineage],
  )
  const hotLines = useMemo(() => (hot ? connectedLines(routes, hot) : null), [routes, hot])
  const hotFamilies = useMemo(
    () => new Set(hotLines ? routes.filter((r) => hotLines.has(r.id)).map((r) => r.family) : []),
    [routes, hotLines],
  )

  const familyLabels = useMemo(() => {
    const name = (id: number | null) => {
      const p = id === null ? undefined : index.persons.get(id)
      return p ? (fullName(p) ?? t('person.unknown')) : null
    }
    return new Map(
      [...index.families.values()].map((f) => {
        const [a, b] = [name(f.partner1Id), name(f.partner2Id)].sort((x, y) => (x === null ? 1 : 0) - (y === null ? 1 : 0))
        const label = !a ? '' : b ? t('tree.family', { a, b }) : t('tree.familyOfOne', { name: a })
        return [`f${f.id}`, label]
      }),
    )
  }, [index, t])
  const kin = useMemo(() => (lineageStyle ? kinWords(index, t) : null), [index, lineageStyle, t])

  const nodes: Node[] = useMemo(
    () => {
      const cards = (lineage?.nodes ?? layout.nodes).map((n): Node => {
        const type = lineage ? `lineage-${n.kind}` : n.kind
        const base = { id: n.id, position: { x: n.x, y: n.y }, width: n.w, height: n.h, type }
        if (n.kind === 'person') {
          const data: PersonNodeData | LineagePersonData = {
            person: index.persons.get(n.personId!)!,
            root: n.personId === rootId,
            selected: n.personId === selectedId,
            tabbable: n.personId === focusId,
            onSelect: (id) => {
              setFocusId(id)
              onSelect(id)
            },
            onCenter,
            onKey,
            onHot: setHot,
            kin: capitalize(n.personId === rootId ? t('tree.rootPerson') : (kin?.get(n.personId!) ?? '')),
          }
          return { ...base, data }
        }
        if (n.kind === 'repeat') {
          const data: RepeatNodeData = {
            person: index.persons.get(n.personId!)!,
            onJump: (id) => reveal(id, true),
          }
          return { ...base, data }
        }
        if (n.kind === 'junction') {
          const data: JunctionNodeData = {
            label: familyLabels.get(n.id) ?? '',
            hot: hotFamilies.has(n.id),
            tabbable: !!junctionsOf.get(focusId)?.has(n.id),
            onHot: setHot,
            onKey: onJunctionKey,
          }
          return { ...base, data }
        }
        return { ...base, data: {} }
      })
      // React Flow keeps the order of the nodes in the page, so with the
      // junctions last, Tab goes from the card in focus on to its families.
      cards.sort((a, b) => Number(a.type?.endsWith('junction')) - Number(b.type?.endsWith('junction')))
      if (!lineage) return cards
      const { frame, rows } = lineage
      const root = index.persons.get(rootId)
      const rootName = (root && fullName(root)) ?? t('person.unknown')
      const est = earliestYear(index.persons.values())
      const frameData: FrameData = {
        title: title || t('tree.lineage.title'),
        subtitle: t('tree.lineage.subtitle'),
        est: est && t('tree.lineage.est', { year: est }),
      }
      const labels = rows.map((r, i): Node => {
        const data: GenerationData = {
          text: t('tree.lineage.generation', { numeral: roman(i + 1), name: rowName(t, r.row, rootName) }),
        }
        const position = { x: r.x, y: r.y }
        return { id: `lineage-gen-${r.row}`, type: 'lineage-generation', position, width: r.w, height: r.h, data }
      })
      const framed: Node = {
        id: 'lineage-frame',
        type: 'lineage-frame',
        position: { x: frame.x, y: frame.y },
        width: frame.w,
        height: frame.h,
        // Below the connectors, which React Flow draws under nodes of zIndex 0.
        zIndex: -1,
        data: frameData,
      }
      return [framed, ...labels, ...cards]
    },
    // onKey and reveal only read layout-derived values that are deps here.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [layout, lineage, kin, index, selectedId, focusId, rootId, onSelect, onCenter, title, t, familyLabels, hotFamilies, junctionsOf],
  )
  const edges: Edge[] = useMemo(() => {
    const state = (id: string) => ({ hot: !!hotLines?.has(id), dim: !!hotLines && hotLines.size > 0 && !hotLines.has(id) })
    // Emphasised lines come last so they are drawn over the ones they cross.
    const order = (a: Edge, b: Edge) => Number(!!a.data?.hot) - Number(!!b.data?.hot)
    if (lineage) {
      return lineage.edges
        .map((e): Edge => {
          const data: LineageEdgeData = { path: e.path, dot: e.dot, ...state(e.id) }
          return { id: e.id, source: e.source, target: e.target, type: 'lineage', focusable: false, data }
        })
        .sort(order)
    }
    return routes
      .map((r): Edge => {
        const data: RouteEdgeData = { path: roundedPath(r.points), ...state(r.id) }
        return { id: r.id, source: r.source, target: r.target, type: 'route', focusable: false, data }
      })
      .sort(order)
  }, [routes, lineage, hotLines])
  const ground = grounds[lineage ? 'lineage' : 'classic'][dark ? 1 : 0]

  // Re-frame the chart whenever a different tree is shown.
  useEffect(() => {
    const id = requestAnimationFrame(() => void flow.fitView({ padding: 0.15, maxZoom: 1, duration: 200 }))
    return () => cancelAnimationFrame(id)
  }, [layout, flow])

  return (
    <div role="group" aria-label={t('tree.chartLabel')} aria-describedby={helpId} className="size-full">
      <p id={helpId} className="sr-only">
        {t('tree.chartHelp')}
      </p>
      <ReactFlow
        nodes={nodes}
        edges={edges}
        nodeTypes={nodeTypes}
        edgeTypes={edgeTypes}
        nodesDraggable={false}
        nodesConnectable={false}
        nodesFocusable={false}
        edgesFocusable={false}
        elementsSelectable={false}
        minZoom={0.1}
        maxZoom={2}
        fitView
        onlyRenderVisibleElements={layout.nodes.length > 300}
        colorMode={dark ? 'dark' : 'light'}
        disableKeyboardA11y
      >
        <Background
          bgColor={ground}
          gap={20}
          size={1.5}
          color={lineage ? ground : dark ? 'var(--gt-n-800)' : 'var(--gt-n-300)'}
        />
        <Panel position="top-left" className="!m-2 w-[min(20rem,calc(100%-1rem))]">
          <TreeSearch
            shown={shown}
            onPickShown={(id) => {
              reveal(id, true, 400)
              onSelect(id)
            }}
            onPickOther={onCenter}
            onLeave={leaveSearch}
          />
        </Panel>
        <Controls showInteractive={false} position="bottom-left" />
        <MiniMap
          className="!hidden md:!block"
          pannable
          zoomable
          ariaLabel={t('tree.minimap')}
          nodeBorderRadius={8}
          nodeColor={(n) =>
            n.type === 'person' ? (dark ? 'var(--gt-n-600)' : 'var(--gt-n-300)') : n.type === 'lineage-person' ? (dark ? '#7a6431' : '#DDBF72') : 'transparent'
          }
          maskColor={
            dark
              ? 'color-mix(in srgb, var(--gt-n-950) 60%, transparent)'
              : 'color-mix(in srgb, var(--gt-n-100) 60%, transparent)'
          }
        />
      </ReactFlow>
    </div>
  )
}
