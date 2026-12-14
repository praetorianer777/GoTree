import type { KeyboardEvent } from 'react'
import type { JunctionNodeData } from './nodes'

/** Pointer and focus handlers that highlight a card's lines. */
export const hotHandlers = (id: string, onHot: (id: string | null) => void) => ({
  onMouseEnter: () => onHot(id),
  onMouseLeave: () => onHot(null),
  onFocus: () => onHot(id),
  onBlur: () => onHot(null),
})

/** What makes a junction focusable, named and highlighted like a card. */
export const junctionProps = (id: string, data: JunctionNodeData) => ({
  role: 'img',
  'aria-label': data.label,
  'data-tree-junction': id,
  tabIndex: data.tabbable ? 0 : -1,
  onKeyDown: (e: KeyboardEvent<Element>) => data.onKey(id, e),
  ...hotHandlers(id, data.onHot),
  // React Flow turns off pointer events on nodes it treats as inert.
  style: { pointerEvents: 'auto' as const },
})
