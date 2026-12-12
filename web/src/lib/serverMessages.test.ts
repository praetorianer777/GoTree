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

  it('stay as they are in English', () => {
    expect(new ApiError(404, 'not found').message).toBe('not found')
  })
})
