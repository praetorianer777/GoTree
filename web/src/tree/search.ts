import type { PersonRef } from '../api/types'

/** Lower case without accents, so "muller" finds "Müller". */
export function fold(s: string): string {
  return s.normalize('NFD').replace(/\p{M}/gu, '').toLocaleLowerCase()
}

const words = (s: string) =>
  fold(s)
    .split(/[\s\-',.]+/)
    .filter(Boolean)

/**
 * The people whose name contains every word of the query. Names where each
 * query word starts a name part come first, then alphabetically.
 */
export function matchShown(people: Iterable<PersonRef>, query: string, limit = 10): PersonRef[] {
  const terms = words(query)
  if (!terms.length) return []
  const ranked: { p: PersonRef; prefix: boolean; key: string }[] = []
  for (const p of people) {
    const name = `${p.givenNames} ${p.surname}`
    const folded = fold(name)
    if (!terms.every((t) => folded.includes(t))) continue
    const parts = words(name)
    const prefix = terms.every((t) => parts.some((w) => w.startsWith(t)))
    ranked.push({ p, prefix, key: `${fold(p.surname)} ${fold(p.givenNames)}` })
  }
  ranked.sort((a, b) => Number(b.prefix) - Number(a.prefix) || a.key.localeCompare(b.key) || a.p.id - b.p.id)
  return ranked.slice(0, limit).map((r) => r.p)
}

export interface SearchSections {
  shown: PersonRef[]
  others: PersonRef[]
}

/** Splits the results into people drawn in the chart and everyone else, each person once. */
export function searchSections(
  shownPeople: Iterable<PersonRef>,
  remote: PersonRef[],
  query: string,
  limit = 10,
): SearchSections {
  const all = [...shownPeople]
  const ids = new Set(all.map((p) => p.id))
  return {
    shown: matchShown(all, query, limit),
    others: remote.filter((p) => !ids.has(p.id)).slice(0, limit),
  }
}
