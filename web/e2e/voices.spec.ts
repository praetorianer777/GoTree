import { expect, test } from '@playwright/test'
import { expectAccessible, login, unique } from './helpers'

test.use({ permissions: ['microphone'] })

const vtt = `WEBVTT

00:00.000 --> 00:00.800
<v Interviewer>Where were you born?

00:00.800 --> 00:01.600
<v Grandma>In a small village by the river.

00:01.600 --> 00:03.000
<v Grandma>We had three cows.
`

test('record a voice, import its transcript and follow it', async ({ page }) => {
  await login(page)
  const surname = unique('Voice', page)
  const erna = (await (await page.request.post('/api/persons', { data: { givenNames: 'Erna', surname, sex: 'F' } })).json()) as {
    id: number
  }

  await page.goto(`/people/${erna.id}`)
  const voices = page.getByRole('region', { name: 'Voices' })
  await expect(voices.getByText(`No recordings of Erna ${surname}’s voice yet.`)).toBeVisible()
  await voices.getByRole('button', { name: 'Record' }).click()
  await expect(voices.getByText('Recording…')).toBeVisible()
  await expectAccessible(page)
  await voices.getByRole('button', { name: 'Pause' }).click()
  await expect(voices.getByText('Paused.')).toBeVisible()
  await voices.getByRole('button', { name: 'Resume' }).click()
  await page.waitForTimeout(2500)
  await voices.getByRole('button', { name: 'Stop' }).click()
  await expect(voices.getByLabel('The recording you just made')).toBeVisible()
  await expect(voices.getByRole('checkbox', { name: `This is Erna ${surname}’s voice` })).toBeChecked()
  await voices.getByRole('textbox', { name: /Title/ }).fill(`Erna remembers ${surname}`)
  await expectAccessible(page)
  await voices.getByRole('button', { name: 'Save recording' }).click()
  await expect(voices.getByText('Recording saved.')).toBeVisible()
  // In the person's voices, not among the media that mention her.
  await expect(voices.getByRole('link', { name: `Erna remembers ${surname}` })).toBeVisible()
  await expect(page.getByRole('region', { name: 'Photos and documents' }).getByRole('link', { name: `Erna remembers ${surname}` })).toHaveCount(0)

  await voices.getByRole('link', { name: 'Open it' }).click()
  await expect(page.getByRole('heading', { level: 1, name: `Erna remembers ${surname}` })).toBeVisible()
  const mediaId = Number(page.url().split('/').pop())
  const media = (await (await page.request.get(`/api/media/${mediaId}`)).json()) as { mime: string; voices: { id: number }[] }
  expect(['audio/webm', 'audio/mp4', 'audio/ogg']).toContain(media.mime)
  expect(media.voices.map((v) => v.id)).toEqual([erna.id])

  await page.getByLabel('Import transcript file').setInputFiles({ name: 'interview.vtt', mimeType: 'text/vtt', buffer: Buffer.from(vtt) })
  await expect(page.getByText('Imported 3 segments.')).toBeVisible()
  const transcript = page.getByRole('list', { name: 'Timed transcript' })
  await expect(transcript.getByRole('button')).toHaveCount(3)
  await expect(page.locator('audio track[kind="captions"]')).toHaveAttribute('src', `/api/media/${mediaId}/transcript.vtt?v=3`)
  const captions = await page.request.get(`/api/media/${mediaId}/transcript.vtt`)
  expect(await captions.text()).toContain('<v Grandma>In a small village by the river.')

  // Who "Grandma" is, for every sentence of hers.
  await page.getByRole('searchbox', { name: 'Who is “Grandma”?' }).fill(surname)
  await page.getByRole('button', { name: new RegExp(`^Erna ${surname}`) }).click()
  await expect(transcript.getByText(`Erna ${surname}:`)).toHaveCount(2)
  await expectAccessible(page)

  const second = transcript.getByRole('button', { name: /In a small village/ })
  await second.click()
  await expect(second).toHaveAttribute('aria-current', 'true')
  const time = await page.locator('audio').evaluate((a: HTMLAudioElement) => a.currentTime)
  expect(time).toBeGreaterThanOrEqual(0.79)
  expect(time).toBeLessThan(1.6)
  // Playback moves the mark on to the next sentence.
  await expect(transcript.getByRole('button', { name: /three cows/ })).toHaveAttribute('aria-current', 'true', { timeout: 5000 })
})

test('a story page offers the recorder with the teller as voice', async ({ page }) => {
  await login(page)
  const surname = unique('Teller', page)
  const paul = (await (await page.request.post('/api/persons', { data: { givenNames: 'Paul', surname } })).json()) as { id: number }
  const story = (await (await page.request.post('/api/stories', { data: { title: `Harvest ${surname}`, authorId: paul.id } })).json()) as {
    id: number
  }
  await page.goto(`/stories/${story.id}`)
  const section = page.getByRole('region', { name: 'Record this story' })
  await section.getByRole('button', { name: 'Record' }).click()
  await page.waitForTimeout(1200)
  await section.getByRole('button', { name: 'Stop' }).click()
  await section.getByRole('button', { name: 'Save recording' }).click()
  await expect(section.getByText('Recording saved.')).toBeVisible()
  const list = (await (await page.request.get(`/api/media?voiceOf=${paul.id}`)).json()) as unknown[]
  expect(list).toHaveLength(1)
  await expect(page.getByRole('figure').getByRole('link', { name: /^recording-/ })).toBeVisible()
})
