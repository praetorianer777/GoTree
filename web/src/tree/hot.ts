/** Pointer and focus handlers that highlight a card's lines. */
export const hotHandlers = (id: string, onHot: (id: string | null) => void) => ({
  onMouseEnter: () => onHot(id),
  onMouseLeave: () => onHot(null),
  onFocus: () => onHot(id),
  onBlur: () => onHot(null),
})
