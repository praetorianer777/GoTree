import { describe, expect, it } from 'vitest'
import i18n from '../i18n'
import { gedcomDate } from './gedcomDate'

describe('GEDCOM dates', () => {
  const de = i18n.getFixedT('de')
  const en = i18n.getFixedT('en')

  it.each([
    ['12 MAR 1850', '12. März 1850'],
    ['MAR 1850', 'März 1850'],
    ['1850', '1850'],
    ['ABT 1850', 'um 1850'],
    ['BEF 3 JUN 1912', 'vor 3. Juni 1912'],
    ['AFT 1901', 'nach 1901'],
    ['EST 1800', 'geschätzt 1800'],
    ['BET 1850 AND 1860', 'zwischen 1850 und 1860'],
    ['FROM 1920 TO 1965', 'von 1920 bis 1965'],
    ['FROM 1920', 'ab 1920'],
    ['INT 1850 (Michaelis 1850)', '1850 (Michaelis 1850)'],
    ['(about Easter)', 'about Easter'],
    ['@#DJULIAN@ 11 FEB 1731/32', '11. Februar 1731/32 (julianisch)'],
    ['50 B.C.', '50 v. Chr.'],
    ['12.3.1850', '12.3.1850'],
    ['', ''],
  ])('%j in German is %j', (raw, want) => {
    expect(gedcomDate(de, raw)).toBe(want)
  })

  it('keeps the GEDCOM form in English', () => {
    expect(gedcomDate(en, 'ABT 12 MAR 1850')).toBe('ABT 12 MAR 1850')
  })
})
