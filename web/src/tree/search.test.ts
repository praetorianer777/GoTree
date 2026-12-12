import { describe, expect, it } from 'vitest'
import type { PersonRef } from '../api/types'
import { fold, matchShown, searchSections } from './search'

const person = (id: number, givenNames: string, surname: string): PersonRef => ({
  id,
  givenNames,
  surname,
  sex: 'U',
  birthDate: '',
  deathDate: '',
  living: false,
  portrait: null,
})

const shown = [
  person(1, 'Paul', 'Weber'),
  person(2, 'Anna Maria', 'Müller'),
  person(3, 'Hans', 'Weber'),
  person(4, 'Johann', 'Schmidt'),
]

describe('tree search', () => {
  it('folds case and accents', () => {
    expect(fold('Müller ÉVA')).toBe('muller eva')
  })

  it('matches every word of the query anywhere in the name', () => {
    expect(matchShown(shown, 'weber').map((p) => p.id)).toEqual([3, 1])
    expect(matchShown(shown, 'maria mull').map((p) => p.id)).toEqual([2])
    expect(matchShown(shown, 'MULLER').map((p) => p.id)).toEqual([2])
    expect(matchShown(shown, 'paul schmidt')).toEqual([])
    expect(matchShown(shown, '   ')).toEqual([])
  })

  it('ranks names where the query starts a word first', () => {
    // "han" starts "Hans" but sits inside "Johann".
    expect(matchShown(shown, 'han').map((p) => p.id)).toEqual([3, 4])
  })

  it('limits the number of matches', () => {
    expect(matchShown(shown, 'a', 2)).toHaveLength(2)
  })

  it('lists the people in the chart first and leaves them out of the others', () => {
    const remote = [person(3, 'Hans', 'Weber'), person(9, 'Otto', 'Weber'), person(1, 'Paul', 'Weber')]
    const { shown: inChart, others } = searchSections(shown, remote, 'weber')
    expect(inChart.map((p) => p.id)).toEqual([3, 1])
    expect(others.map((p) => p.id)).toEqual([9])
  })
})
