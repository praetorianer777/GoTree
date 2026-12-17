import { afterEach, describe, expect, it } from 'vitest'
import { ApiError } from '../api/client'
import i18n from '../i18n'

describe('server messages', () => {
  afterEach(() => i18n.changeLanguage('en'))

  it('are translated by their English text', async () => {
    await i18n.changeLanguage('de')
    const err = new ApiError(422, 'invalid input', { surname: 'is too long', x: 'something new' })
    expect(err.message).toBe('ungültige Eingabe')
    expect(err.fields).toEqual({ surname: 'ist zu lang', x: 'something new' })
  })

  it('are translated with the numbers they carry', async () => {
    await i18n.changeLanguage('de')
    expect(new ApiError(413, 'the file is larger than 100 MB').message).toBe('Die Datei ist größer als 100 MB.')
    expect(new ApiError(422, 'this does not look like a GEDCOM file (line 3)').message).toBe(
      'Das sieht nicht wie eine GEDCOM-Datei aus (Zeile 3).',
    )
    expect(new ApiError(409, 'another import or export check is running; try again in a moment').message).toBe(
      'Gerade läuft ein anderer Import oder eine andere Exportprüfung; versuche es gleich noch einmal.',
    )
    expect(new ApiError(413, 'the file is larger than many MB or so').message).toBe('the file is larger than many MB or so')
  })

  it('stay as they are in English', () => {
    expect(new ApiError(404, 'not found').message).toBe('not found')
  })
})
