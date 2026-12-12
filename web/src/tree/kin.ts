import type { TFunction } from 'i18next'
import type { Kinship, RelationshipReport, TreeChild, TreeFamily } from '../api/types'
import { relationshipName } from '../relationship/name'
import type { TreeIndex } from './model'

type Kin = Pick<Kinship, 'up' | 'down' | 'half' | 'adoptive'>

const byBirth = (f: TreeFamily, parentId: number, c: TreeChild) =>
  (f.partner1Id === parentId ? c.relationPartner1 : c.relationPartner2) === 'birth'

const closer = (a: Kin, b: Kin | undefined) =>
  !b ||
  a.up + a.down < b.up + b.down ||
  (a.up + a.down === b.up + b.down && (b.half || b.adoptive) && !a.half && !a.adoptive)

/**
 * How everyone in the loaded tree is related to the root by blood: up
 * through the ancestors, then down. Works only on the families the tree
 * loaded, so it is cheaper than asking the server for each card.
 */
export function bloodKinship(idx: TreeIndex): Map<number, Kin> {
  const ancestors = new Map<number, { up: number; adoptive: boolean }>([[idx.rootId, { up: 0, adoptive: false }]])
  const lineFamilies = new Set<number>()
  let level = [idx.rootId]
  for (let up = 1; level.length > 0; up++) {
    const next: number[] = []
    for (const id of level) {
      const from = ancestors.get(id)!
      for (const f of idx.parentFamilies.get(id) ?? []) {
        lineFamilies.add(f.id)
        const child = f.children.find((c) => c.personId === id)!
        for (const pid of [f.partner1Id, f.partner2Id]) {
          if (pid === null || ancestors.has(pid)) continue
          ancestors.set(pid, { up, adoptive: from.adoptive || !byBirth(f, pid, child) })
          next.push(pid)
        }
      }
    }
    level = next
  }

  const kin = new Map<number, Kin>()
  const visit = (id: number, k: Kin) => {
    if (!closer(k, kin.get(id))) return
    kin.set(id, k)
    for (const f of idx.partnerFamilies.get(id) ?? []) {
      // A child of an ancestor by a partner outside the root's line is a half-relative.
      const half = k.half || (k.down === 0 && k.up > 0 && !lineFamilies.has(f.id))
      for (const c of f.children) {
        visit(c.personId, { up: k.up, down: k.down + 1, half, adoptive: k.adoptive || !byBirth(f, id, c) })
      }
    }
  }
  for (const [id, a] of ancestors) visit(id, { up: a.up, down: 0, half: false, adoptive: a.adoptive })
  return kin
}

/** The relationship word for each person in the tree, e.g. "father" or "sister-in-law". */
export function kinWords(idx: TreeIndex, t: TFunction): Map<number, string> {
  const blood = bloodKinship(idx)
  const words = new Map<number, string>()
  const persons = Object.fromEntries(idx.persons)
  const name = (b: number, kind: RelationshipReport['kind'], k?: Kin, via?: number) =>
    relationshipName(t, {
      a: idx.rootId,
      b,
      kind,
      kinship: k && { ...k, ancestors: [], path: [] },
      via,
      others: [],
      persons,
    })

  for (const id of idx.persons.keys()) {
    if (id === idx.rootId) continue
    const k = blood.get(id)
    if (k) {
      const word = name(id, 'blood', k)
      if (word) words.set(id, word)
      continue
    }
    for (const f of idx.partnerFamilies.get(id) ?? []) {
      const other = f.partner1Id === id ? f.partner2Id : f.partner1Id
      if (other === null) continue
      const word =
        other === idx.rootId
          ? name(id, 'spouse')
          : blood.has(other)
            ? name(id, 'spouse_of_relative', blood.get(other), other)
            : null
      if (word) {
        words.set(id, word)
        break
      }
    }
  }
  return words
}
