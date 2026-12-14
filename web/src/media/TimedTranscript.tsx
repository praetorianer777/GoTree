import { useEffect, useRef, useState, type RefObject } from 'react'
import { useTranslation } from 'react-i18next'
import type { Segment } from '../api/types'
import { fullName } from '../lib/people'
import { formatDuration } from './recorder'
import { activeSegment, seekTo } from './transcriptSync'

function prefersReducedMotion() {
  return typeof window !== 'undefined' && !!window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
}

interface Props {
  segments: Segment[]
  player: RefObject<HTMLMediaElement | null>
}

/**
 * The timed transcript next to a player: each sentence seeks the player
 * there, and the one being spoken is marked and kept in view.
 */
export function TimedTranscript({ segments, player }: Props) {
  const { t } = useTranslation()
  const [timeMs, setTimeMs] = useState(0)
  const list = useRef<HTMLOListElement>(null)
  const active = activeSegment(segments, timeMs)

  useEffect(() => {
    const el = player.current
    if (!el) return
    const update = () => setTimeMs(el.currentTime * 1000)
    el.addEventListener('timeupdate', update)
    el.addEventListener('seeked', update)
    return () => {
      el.removeEventListener('timeupdate', update)
      el.removeEventListener('seeked', update)
    }
  }, [player])

  useEffect(() => {
    const box = list.current
    const el = player.current
    if (!box || active < 0 || !el || el.paused) return
    const item = box.children[active] as HTMLElement | undefined
    if (!item) return
    // Scrolls only the transcript box, never the page under the reader.
    const top = item.offsetTop - box.offsetTop
    if (top < box.scrollTop || top + item.offsetHeight > box.scrollTop + box.clientHeight) {
      box.scrollTo?.({
        top: Math.max(0, top - box.clientHeight / 3),
        behavior: prefersReducedMotion() ? 'auto' : 'smooth',
      })
    }
  }, [active, player])

  const seek = (s: Segment) => {
    if (!player.current) return
    seekTo(player.current, s.startMs)
    setTimeMs(s.startMs)
  }

  return (
    <ol
      ref={list}
      aria-label={t('voice.timedTranscript')}
      className="max-h-96 space-y-1 overflow-y-auto rounded-lg border border-slate-200 p-2 dark:border-slate-800"
    >
      {segments.map((s, i) => {
        const speaker = s.speakerPerson ? (fullName(s.speakerPerson) ?? s.speaker) : s.speaker
        const current = i === active
        return (
          <li key={`${s.startMs}-${s.endMs}-${s.text}`}>
            <button
              type="button"
              aria-current={current ? 'true' : undefined}
              onClick={() => seek(s)}
              className={[
                'flex w-full gap-3 rounded-md px-2 py-1 text-left',
                current
                  ? 'bg-amber-100 text-slate-950 ring-2 ring-amber-500 dark:bg-amber-900/60 dark:text-white'
                  : 'hover:bg-slate-100 dark:hover:bg-slate-800',
              ].join(' ')}
            >
              <span className="shrink-0 font-mono text-sm tabular-nums text-slate-600 dark:text-slate-400">
                <span className="sr-only">{t('voice.playFrom')} </span>
                {formatDuration(s.startMs)}
              </span>
              <span className="min-w-0 whitespace-pre-line">
                {speaker && <span className="font-semibold">{speaker}: </span>}
                {s.text}
              </span>
            </button>
          </li>
        )
      })}
    </ol>
  )
}
