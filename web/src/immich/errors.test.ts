import { describe, expect, it } from 'vitest'
import i18n from '../i18n'
import { immichErrorText } from './errors'

describe('Immich error texts', () => {
  it('explains a photo refused for its pixel count', async () => {
    await i18n.changeLanguage('en')
    expect(immichErrorText(i18n.t.bind(i18n), 'image_too_many_pixels')).toBe(
      'The photo has more than 150 megapixels, which GoTree does not accept.',
    )
    await i18n.changeLanguage('de')
    expect(immichErrorText(i18n.t.bind(i18n), 'image_too_many_pixels')).toMatch(/mehr als 150 Megapixel/)
    await i18n.changeLanguage('en')
  })
})
