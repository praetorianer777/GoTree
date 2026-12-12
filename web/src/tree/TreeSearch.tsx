import { useQuery } from '@tanstack/react-query'
import { useId, useMemo, useState, type KeyboardEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { listPersons } from '../api/endpoints'
import type { PersonRef } from '../api/types'
import { useDebounced } from '../hooks/useDebounced'
import { fullName, lifespan } from '../lib/people'
import { searchSections } from './search'

interface Props {
  /** The people drawn in the chart. */
  shown: PersonRef[]
  /** A person in the chart was chosen. */
  onPickShown: (id: number) => void
  /** Someone not in the chart was chosen. */
  onPickOther: (id: number) => void
  /** Escape was pressed: focus goes back to the chart. */
  onLeave: () => void
}

/**
 * Finds a person from inside the chart: an ARIA combobox whose list holds
 * the matching people in the chart first, then everyone else in the tree.
 */
export function TreeSearch({ shown, onPickShown, onPickOther, onLeave }: Props) {
  const { t } = useTranslation()
  const id = useId()
  const [query, setQuery] = useState('')
  const [open, setOpen] = useState(false)
  const [active, setActive] = useState(-1)
  const debounced = useDebounced(query.trim())
  const remote = useQuery({
    queryKey: ['persons', 'tree-search', debounced],
    queryFn: async ({ signal }) => (await listPersons(debounced, 20, 0, signal)).items,
    enabled: debounced !== '',
  })

  const sections = useMemo(
    () => searchSections(shown, debounced === '' ? [] : (remote.data ?? []), query),
    [shown, remote.data, debounced, query],
  )
  const options = [
    ...sections.shown.map((p) => ({ p, shown: true })),
    ...sections.others.map((p) => ({ p, shown: false })),
  ]
  const expanded = open && query.trim() !== '' && options.length > 0
  const optionId = (i: number) => `${id}-option-${i}`

  const clear = () => {
    setQuery('')
    setOpen(false)
    setActive(-1)
  }

  const pick = (i: number) => {
    const o = options[i]
    if (!o) return
    clear()
    if (o.shown) onPickShown(o.p.id)
    else onPickOther(o.p.id)
  }

  const onKeyDown = (e: KeyboardEvent<HTMLInputElement>) => {
    switch (e.key) {
      case 'ArrowDown':
      case 'ArrowUp': {
        e.preventDefault()
        if (!options.length) return
        setOpen(true)
        const step = e.key === 'ArrowDown' ? 1 : -1
        setActive((a) => (a < 0 && step < 0 ? options.length - 1 : (a + step + options.length) % options.length))
        break
      }
      case 'Enter':
        if (!expanded) return
        e.preventDefault()
        pick(active >= 0 ? active : 0)
        break
      case 'Escape':
        e.preventDefault()
        clear()
        onLeave()
        break
    }
  }

  let status = ''
  if (query.trim() !== '') {
    if (debounced !== query.trim() || remote.isFetching) status = t('common.searching')
    else status = t('tree.search.found', { shown: sections.shown.length, others: sections.others.length })
  }

  const section = (key: 'shown' | 'others', people: PersonRef[], offset: number) =>
    people.length > 0 && (
      // biome-ignore lint/a11y/useSemanticElements: a listbox may only hold groups of options, not a fieldset
      <div role="group" aria-labelledby={`${id}-${key}`}>
        <div
          id={`${id}-${key}`}
          role="presentation"
          className="sticky top-0 bg-slate-100 px-3 py-1 text-sm font-semibold tracking-wide text-slate-700 uppercase dark:bg-slate-800 dark:text-slate-300"
        >
          {t(`tree.search.${key}`)}
        </div>
        {people.map((p, j) => {
          const i = offset + j
          const name = fullName(p) ?? t('person.unknown')
          return (
            // biome-ignore lint/a11y/useFocusableInteractive: focus stays in the combobox, which points here with aria-activedescendant
            // biome-ignore lint/a11y/useKeyWithClickEvents: the combobox handles the arrow keys and Enter
            // eslint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/interactive-supports-focus -- focus stays in the combobox, which handles the keys and points here with aria-activedescendant
            <div
              key={p.id}
              id={optionId(i)}
              role="option"
              aria-selected={i === active}
              // Keeps focus in the box, so the click still reaches the option.
              onMouseDown={(e) => e.preventDefault()}
              onClick={() => pick(i)}
              onMouseMove={() => setActive(i)}
              className={[
                'flex min-h-control cursor-pointer items-center gap-2 px-3 py-2',
                i === active ? 'bg-brand-100 text-slate-900 dark:bg-slate-700 dark:text-white' : '',
              ].join(' ')}
            >
              <span className="min-w-0 truncate font-medium">{name}</span>
              {lifespan(p) && (
                <span className="ml-auto shrink-0 text-sm text-slate-600 dark:text-slate-300">{lifespan(p)}</span>
              )}
            </div>
          )
        })}
      </div>
    )

  return (
    <div className="rounded-lg bg-white text-slate-900 shadow-md dark:bg-slate-900 dark:text-slate-100">
      <label htmlFor={`${id}-input`} className="sr-only">
        {t('tree.search.label')}
      </label>
      <div className="relative">
        <svg
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          strokeWidth={2}
          strokeLinecap="round"
          aria-hidden="true"
          focusable="false"
          className="pointer-events-none absolute top-1/2 left-3 size-5 -translate-y-1/2 text-slate-600 dark:text-slate-300"
        >
          <circle cx="11" cy="11" r="6.5" />
          <path d="m16 16 4.5 4.5" />
        </svg>
        <input
          id={`${id}-input`}
          data-page-search
          type="text"
          role="combobox"
          autoComplete="off"
          enterKeyHint="search"
          spellCheck={false}
          placeholder={t('tree.search.placeholder')}
          aria-expanded={expanded}
          aria-controls={`${id}-list`}
          aria-autocomplete="list"
          aria-activedescendant={expanded && active >= 0 ? optionId(active) : undefined}
          aria-describedby={`${id}-status`}
          value={query}
          onChange={(e) => {
            setQuery(e.target.value)
            setOpen(true)
            setActive(-1)
          }}
          onFocus={() => setOpen(true)}
          onBlur={() => setOpen(false)}
          onKeyDown={onKeyDown}
          className="block min-h-control w-full rounded-lg border border-slate-500 bg-white pr-3 pl-10 text-base text-slate-900 placeholder:text-slate-600 dark:border-slate-400 dark:bg-slate-900 dark:text-slate-100 dark:placeholder:text-slate-300"
        />
      </div>
      <p id={`${id}-status`} role="status" className="sr-only">
        {status}
      </p>
      <div
        id={`${id}-list`}
        role="listbox"
        aria-label={t('tree.search.results')}
        hidden={!expanded}
        className="nowheel max-h-72 overflow-y-auto overscroll-contain border-t border-slate-200 dark:border-slate-700"
      >
        {section('shown', sections.shown, 0)}
        {section('others', sections.others, sections.shown.length)}
      </div>
    </div>
  )
}
