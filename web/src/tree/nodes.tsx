import { Handle, Position, type Edge, type EdgeProps, type Node, type NodeProps } from '@xyflow/react'
import { useTranslation } from 'react-i18next'
import type { PersonRef } from '../api/types'
import { fullName, lifespan } from '../lib/people'
import { Avatar } from '../media/Avatar'
import { hotHandlers, junctionProps } from './hot'

export interface PersonNodeData extends Record<string, unknown> {
  person: PersonRef
  root: boolean
  selected: boolean
  tabbable: boolean
  onSelect: (id: number) => void
  onCenter: (id: number) => void
  onKey: (id: number, e: React.KeyboardEvent<HTMLButtonElement>) => void
  /** Highlights the lines of a node id, or none. */
  onHot: (id: string | null) => void
}

export interface JunctionNodeData extends Record<string, unknown> {
  /** "Family of A and B": the tooltip and the accessible name. */
  label: string
  hot: boolean
  /** In the tab order: the family belongs to the person in focus. */
  tabbable: boolean
  onHot: (id: string | null) => void
  onKey: (id: string, e: React.KeyboardEvent<Element>) => void
}

export interface RouteEdgeData extends Record<string, unknown> {
  path: string
  /** Drawn emphasised: it belongs to the person or family under the pointer or in focus. */
  hot: boolean
  /** Drawn faint: another line is emphasised. */
  dim: boolean
}

export interface RepeatNodeData extends Record<string, unknown> {
  person: PersonRef
  onJump: (id: number) => void
}

const hidden = { opacity: 0, pointerEvents: 'none' as const }

// React Flow disables pointer events on nodes it considers inert (we turn
// off its own selection); the cards are buttons and must stay clickable.
const interactive = { pointerEvents: 'auto' as const }

export function Handles() {
  return (
    <>
      <Handle type="target" position={Position.Top} isConnectable={false} style={hidden} />
      <Handle type="source" position={Position.Bottom} isConnectable={false} style={hidden} />
    </>
  )
}

const sexMark: Record<string, string> = { M: '♂', F: '♀', X: '⚧', U: '' }
const accent: Record<string, string> = { M: 'bg-sky-600', F: 'bg-rose-500', X: 'bg-violet-500' }

export function PersonNode({ data }: NodeProps<Node<PersonNodeData>>) {
  const { t } = useTranslation()
  const p = data.person
  const given = p.givenNames.trim()
  const surname = p.surname.trim()
  const years = lifespan(p)
  return (
    <>
      <Handles />
      <button
        type="button"
        data-tree-person={p.id}
        tabIndex={data.tabbable ? 0 : -1}
        aria-pressed={data.selected}
        aria-current={data.root ? 'true' : undefined}
        onClick={() => data.onSelect(p.id)}
        onDoubleClick={() => data.onCenter(p.id)}
        onKeyDown={(e) => data.onKey(p.id, e)}
        {...hotHandlers(`p${p.id}`, data.onHot)}
        style={interactive}
        className={[
          'nodrag relative flex h-16 w-[180px] items-center gap-2 pr-2 text-left transition-[box-shadow,translate] duration-150 hover:-translate-y-px',
          'overflow-hidden rounded-2xl pl-3.5 shadow-md shadow-slate-900/10 hover:shadow-lg dark:shadow-black/40',
          data.root
            ? 'border-2 border-brand-700 bg-linear-to-br from-brand-50 to-white dark:border-brand-100 dark:from-brand-800 dark:to-slate-900'
            : 'border border-slate-500 bg-white dark:border-slate-500 dark:bg-slate-900',
          data.selected ? 'ring-4 ring-brand-500/60' : '',
        ].join(' ')}
      >
        {accent[p.sex] && (
          <span aria-hidden="true" className={`absolute inset-y-0 left-0 w-1.5 ${accent[p.sex]}`} />
        )}
        <span className="rounded-full ring-2 ring-white dark:ring-slate-800">
          <Avatar person={p} size={40} />
        </span>
        <span className="flex min-w-0 flex-col leading-tight">
          <span className="truncate text-[13px] text-slate-800 dark:text-slate-200">
            {sexMark[p.sex] && (
              <span aria-hidden="true" className="mr-1 text-slate-600 dark:text-slate-300">
                {sexMark[p.sex]}
              </span>
            )}
            {given || (!surname && t('person.unknown'))}
          </span>{' '}
          {surname && (
            <span className="truncate text-sm font-bold tracking-wide text-slate-900 dark:text-white">{surname}</span>
          )}
          <span className="truncate text-xs text-slate-600 tabular-nums dark:text-slate-300">
            {years}
            <span className="sr-only">
              {', '}
              {t(`sex.${p.sex}`)}
              {data.root ? `, ${t('tree.rootPerson')}` : ''}
            </span>
          </span>
        </span>
      </button>
    </>
  )
}

export function JunctionNode({ id, data }: NodeProps<Node<JunctionNodeData>>) {
  return (
    <>
      <Handles />
      <div
        title={data.label}
        {...junctionProps(id, data)}
        className={[
          'size-3 rounded-full border-[3px] bg-white outline-offset-4 motion-safe:transition-colors dark:bg-slate-950',
          data.hot ? 'border-brand-600 dark:border-brand-500' : 'border-slate-500 dark:border-slate-400',
        ].join(' ')}
      />
    </>
  )
}

/** A connector of the classic chart; the geometry comes from routeEdges. Decoration only. */
export function RouteEdge({ data }: EdgeProps<Edge<RouteEdgeData>>) {
  if (!data) return null
  return (
    <path
      d={data.path}
      fill="none"
      strokeLinecap="round"
      data-hot={data.hot || undefined}
      className={[
        'motion-safe:transition-[stroke,stroke-width,opacity] motion-safe:duration-150',
        data.hot ? 'stroke-brand-600 stroke-[3.5] dark:stroke-brand-500' : 'stroke-slate-500 stroke-2 dark:stroke-slate-400',
        data.dim ? 'opacity-35' : '',
      ].join(' ')}
    />
  )
}

export function UnknownNode() {
  const { t } = useTranslation()
  return (
    <>
      <Handles />
      <div
        className="flex h-12 w-[180px] items-center justify-center rounded-2xl border-2 border-dashed border-slate-400 bg-slate-50/80 text-sm italic text-slate-600 dark:border-slate-600 dark:bg-slate-900/80 dark:text-slate-300"
      >
        {t('person.unknownParent')}
      </div>
    </>
  )
}

export function RepeatNode({ data }: NodeProps<Node<RepeatNodeData>>) {
  const { t } = useTranslation()
  const name = fullName(data.person) ?? t('person.unknown')
  return (
    <>
      <Handles />
      <button
        type="button"
        tabIndex={-1}
        onClick={() => data.onJump(data.person.id)}
        style={interactive}
        className={`nodrag flex h-12 w-[132px] items-center rounded-2xl px-2 border-2 border-dashed border-brand-500 bg-brand-50 text-left text-xs text-slate-700 shadow-sm dark:bg-slate-900 dark:text-slate-200`}
      >
        <span className="line-clamp-2">
          <span aria-hidden="true">↺ </span>
          {t('tree.repeat', { name })}
        </span>
      </button>
    </>
  )
}
