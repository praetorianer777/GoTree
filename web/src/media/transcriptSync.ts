import type { Segment } from '../api/types'

/**
 * The segment being spoken at timeMs, or -1 between segments. Segments are
 * ordered by start; where they overlap the later one wins.
 */
export function activeSegment(segments: Segment[], timeMs: number): number {
  let lo = 0
  let hi = segments.length - 1
  let found = -1
  while (lo <= hi) {
    const mid = (lo + hi) >> 1
    if ((segments[mid]?.startMs ?? Infinity) <= timeMs) {
      found = mid
      lo = mid + 1
    } else {
      hi = mid - 1
    }
  }
  const s = segments[found]
  if (!s) return -1
  // A zero-length segment still counts at its own instant.
  return timeMs < s.endMs || timeMs === s.startMs ? found : -1
}

/** Moves a player to ms and plays from there. */
export function seekTo(el: HTMLMediaElement, ms: number) {
  el.currentTime = ms / 1000
  void el.play()?.catch(() => {})
}
