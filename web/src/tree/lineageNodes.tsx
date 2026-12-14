import type { Edge, EdgeProps, Node, NodeProps } from '@xyflow/react'
import { useTranslation } from 'react-i18next'
import { fullName, lifespan } from '../lib/people'
import type { Point } from './lineage'
import { hotHandlers, junctionProps } from './hot'
import { Handles, type JunctionNodeData, type PersonNodeData, type RepeatNodeData } from './nodes'

export interface LineagePersonData extends PersonNodeData {
  /** The relationship to the root, e.g. "Aunt". */
  kin: string
}

export interface GenerationData extends Record<string, unknown> {
  text: string
}

export interface FrameData extends Record<string, unknown> {
  title: string
  subtitle: string
  est: string
}

export interface LineageEdgeData extends Record<string, unknown> {
  path: string
  dot?: Point
  hot: boolean
  dim: boolean
}

const interactive = { pointerEvents: 'auto' as const }

function Sprig({ size, className = '' }: { size: number; className?: string }) {
  return (
    <svg
      aria-hidden="true"
      width={size}
      height={size}
      viewBox="0 0 28 28"
      className={`shrink-0 fill-none stroke-[#C9A24A] stroke-[1.5] dark:stroke-[#d6b25c] ${className}`}
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <path d="M6 24 C 12 18, 16 12, 22 4" />
      <path d="M10 19 C 6 18, 4 15, 5 12 C 8 13, 10 16, 10 19 Z" />
      <path d="M14 14 C 18 15, 21 13, 22 10 C 18 9, 15 11, 14 14 Z" />
      <path d="M13 15 C 9 13, 8 10, 9 7 C 12 9, 13 12, 13 15 Z" />
      <path d="M17 9 C 21 9, 23 7, 24 4 C 20 4, 18 6, 17 9 Z" />
    </svg>
  )
}

const card =
  'flex size-full flex-col items-center justify-center gap-1 rounded-xl p-2 text-center shadow-[0_2px_8px_rgb(120_96_40/0.10)] dark:shadow-black/40'

export function LineagePerson({ data }: NodeProps<Node<LineagePersonData>>) {
  const { t } = useTranslation()
  const p = data.person
  const name = fullName(p) ?? t('person.unknown')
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
          'nodrag transition-[box-shadow,translate] duration-150 hover:-translate-y-px',
          card,
          data.root
            ? 'border-[3px] border-[#957528] bg-[#FFFBEF] dark:border-[#d6b25c] dark:bg-[#2a2416]'
            : 'border-2 border-[#A8832F] bg-white dark:border-[#7a6431] dark:bg-[#1f1c14]',
          data.selected ? 'ring-4 ring-brand-500/60' : '',
        ].join(' ')}
      >
        <Sprig size={24} />
        <span className="line-clamp-2 font-lineage text-[22px] leading-6 font-semibold text-[#1E2A38] dark:text-[#f3ead3]">
          {name}
        </span>{' '}
        <span className="truncate text-[13px] leading-[18px] text-[#6B6457] dark:text-[#cfc5ad]">
          {data.kin || lifespan(p)}
          <span className="sr-only">
            {data.kin && lifespan(p) ? `, ${lifespan(p)}` : ''}
            {', '}
            {t(`sex.${p.sex}`)}
          </span>
        </span>
      </button>
    </>
  )
}

/** The pair of rings between a couple; a bare point for a family with one known parent. */
export function LineageRings({ id, width, data }: NodeProps<Node<JunctionNodeData>>) {
  return (
    <>
      <Handles />
      {width && width > 2 ? (
        <svg
          width="34"
          height="20"
          viewBox="0 0 34 20"
          {...junctionProps(id, data)}
          className={`overflow-visible stroke-2 ${data.hot ? hotStroke : 'stroke-[#C9A24A] dark:stroke-[#d6b25c]'}`}
        >
          <title>{data.label}</title>
          <circle cx="11" cy="10" r="8" className="fill-[#FAF6EC] dark:fill-[#16140e]" />
          <circle cx="23" cy="10" r="8" fill="none" />
        </svg>
      ) : (
        // A bare point has nothing to draw, but stays reachable by keyboard and shows where it is when focused.
        <span
          title={data.label}
          {...junctionProps(id, data)}
          className="absolute top-1/2 left-1/2 size-3 -translate-1/2 rounded-full focus-visible:bg-[#C9A24A]"
        />
      )}
    </>
  )
}

export function LineageUnknown() {
  const { t } = useTranslation()
  return (
    <>
      <Handles />
      <div
        className={`${card} border-2 border-dashed border-[#DDBF72] bg-[#FFFCF4]/80 text-sm text-[#6B6457] italic dark:border-[#7a6431] dark:bg-[#1b1912]/80 dark:text-[#cfc5ad]`}
      >
        {t('person.unknownParent')}
      </div>
    </>
  )
}

export function LineageRepeat({ data }: NodeProps<Node<RepeatNodeData>>) {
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
        className={`nodrag ${card} border-2 border-dashed border-[#A8832F] bg-[#FFFCF4] text-xs text-[#3A4350] dark:border-[#d6b25c] dark:bg-[#1b1912] dark:text-[#e4dccb]`}
      >
        <span className="line-clamp-3">
          <span aria-hidden="true">↺ </span>
          {t('tree.repeat', { name })}
        </span>
      </button>
    </>
  )
}

export function GenerationLabel({ data }: NodeProps<Node<GenerationData>>) {
  return (
    <div className="flex size-full items-center rounded-lg border border-[#E2CF9E] bg-[#FFFCF4] px-3 text-xs leading-[18px] tracking-[0.06em] text-[#3A4350] uppercase dark:border-[#5e4f2a] dark:bg-[#1b1912] dark:text-[#e4dccb]">
      <span className="line-clamp-2">{data.text}</span>
    </div>
  )
}

/** The double hairline around the chart, with its title. */
export function LineageFrame({ data }: NodeProps<Node<FrameData>>) {
  return (
    <div className="relative size-full rounded border border-[#E2CF9E] dark:border-[#5e4f2a]">
      <div
        aria-hidden="true"
        className="absolute inset-[9px] rounded-sm border border-[#EFE2BF] dark:border-[#3f3520]"
      />
      {data.est && (
        <p className="absolute top-12 right-10 text-[13px] leading-5 tracking-[0.12em] text-[#6B6457] uppercase dark:text-[#cfc5ad]">
          {data.est}
        </p>
      )}
      <div className="absolute inset-x-0 top-8 flex flex-col items-center">
        <div className="flex items-center gap-4">
          <Sprig size={44} className="-scale-x-100" />
          <p className="max-w-[520px] truncate text-center font-lineage text-[44px] leading-[62px] font-semibold tracking-[0.04em] text-[#1E2A38] uppercase dark:text-[#f3ead3]">
            {data.title}
          </p>
          <Sprig size={44} />
        </div>
        <p className="mt-1 text-sm leading-5 tracking-[0.18em] text-[#6B6457] uppercase dark:text-[#cfc5ad]">
          {data.subtitle}
        </p>
      </div>
    </div>
  )
}

const hotStroke = 'stroke-[#7a5a14] dark:stroke-[#f3d78a]'

/** Gold right-angled connector; the geometry comes from lineageChart. Decoration only. */
export function LineageEdge({ data }: EdgeProps<Edge<LineageEdgeData>>) {
  if (!data) return null
  return (
    <g
      data-hot={data.hot || undefined}
      className={[
        'motion-safe:transition-opacity motion-safe:duration-150',
        data.hot ? `${hotStroke} fill-[#7a5a14] dark:fill-[#f3d78a]` : 'fill-[#C9A24A] stroke-[#C9A24A] dark:fill-[#d6b25c] dark:stroke-[#d6b25c]',
        data.dim ? 'opacity-35' : '',
      ].join(' ')}
    >
      <path d={data.path} fill="none" strokeWidth={data.hot ? 3.5 : 2} strokeLinecap="round" />
      {data.dot && <circle cx={data.dot.x} cy={data.dot.y} r={5} stroke="none" />}
    </g>
  )
}
