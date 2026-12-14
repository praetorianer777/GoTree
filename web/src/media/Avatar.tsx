import { useState } from 'react'
import type { PersonRef } from '../api/types'
import { usePortraitSrc } from './portraitSrc'

interface Props {
  person: Pick<PersonRef, 'givenNames' | 'surname' | 'portrait'> & Partial<Pick<PersonRef, 'id' | 'sex'>>
  size: 32 | 40 | 64 | 96
}

const tint: Record<string, string> = {
  F: 'bg-rose-100 text-rose-900 dark:bg-rose-950 dark:text-rose-100',
  M: 'bg-sky-100 text-sky-900 dark:bg-sky-950 dark:text-sky-100',
}

/**
 * The person's portrait, or their initials, also when the portrait cannot be
 * loaded (a photo linked from Immich while Immich is offline, say).
 * Decorative: the name is always next to it.
 */
export function Avatar({ person, size }: Props) {
  const portraitSrc = usePortraitSrc()
  const [failed, setFailed] = useState<string | null>(null)
  const px = { 32: 'size-8', 40: 'size-10', 64: 'size-16', 96: 'size-24' }[size]
  const src = (person.portrait && portraitSrc(person.id, person.portrait, size > 64 ? 256 : 128)) || null
  if (src && src !== failed) {
    return (
      <img
        src={src}
        alt=""
        loading="lazy"
        onError={() => setFailed(src)}
        className={`${px} shrink-0 rounded-full object-cover`}
      />
    )
  }
  const initials = [person.givenNames, person.surname].map((n) => n.trim()[0] ?? '').join('')
  return (
    <span
      aria-hidden="true"
      className={`${px} inline-flex shrink-0 items-center justify-center rounded-full text-sm font-semibold ${tint[person.sex ?? ''] ?? 'bg-slate-200 text-slate-700 dark:bg-slate-700 dark:text-slate-200'}`}
    >
      {initials || '?'}
    </span>
  )
}
