import { describe, expect, it } from 'vitest'
import { resources } from '../i18n'

type Tree = { [key: string]: string | Tree }

function flatten(tree: Tree, prefix = ''): Map<string, string> {
  const out = new Map<string, string>()
  for (const [k, v] of Object.entries(tree)) {
    const key = prefix ? `${prefix}.${k}` : k
    if (typeof v === 'string') out.set(key, v)
    else for (const [kk, vv] of flatten(v, key)) out.set(kk, vv)
  }
  return out
}

const placeholders = (s: string) => [...s.matchAll(/\{\{\s*(\w+)/g)].map((m) => m[1]).sort()
const tags = (s: string) => [...s.matchAll(/<(\w+)>/g)].map((m) => m[1]).sort()

// Values the code passes that English has no use for.
const extraVariables: Record<string, string[]> = {
  'relationship.greatTimesUncle': ['urs'],
}

const english = flatten(resources.en.translation as unknown as Tree)
const others = Object.entries(resources).filter(([lng]) => lng !== 'en')

describe.each(others)('the %s translation', (_lng, { translation }) => {
  const other = flatten(translation as unknown as Tree)

  it('has exactly the keys of English', () => {
    expect([...other.keys()].filter((k) => !english.has(k))).toEqual([])
    expect([...english.keys()].filter((k) => !other.has(k))).toEqual([])
  })

  it('has no empty values', () => {
    expect([...other].filter(([, v]) => v.trim() === '').map(([k]) => k)).toEqual([])
  })

  it('keeps the markup tags of English', () => {
    const differ = [...english].filter(([k, v]) => other.has(k) && tags(v).join() !== tags(other.get(k)!).join())
    expect(differ.map(([k]) => k)).toEqual([])
  })

  it('uses only placeholders English provides', () => {
    // A translation may leave a placeholder out ("3 Treffer" needs no plural
    // noun), but one English does not pass in would show up as raw braces.
    const unknown = [...other].filter(([k, v]) => {
      const known = new Set([...placeholders(english.get(k) ?? ''), ...(extraVariables[k] ?? [])])
      return placeholders(v).some((p) => !known.has(p))
    })
    expect(unknown.map(([k]) => k)).toEqual([])
  })
})
