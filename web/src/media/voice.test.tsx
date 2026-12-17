import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Media, Segment } from '../api/types'
import { axeViolations } from '../test/axe'
import { mockApi, renderApp } from '../test/render'
import {
  formatDuration,
  pickMimeType,
  Recorder,
  recordingFileName,
  recordingSupport,
  type RecorderEnv,
} from './recorder'
import { activeSegment } from './transcriptSync'
import { VoiceRecorder } from './VoiceRecorder'

const seg = (startMs: number, endMs: number, text: string, speaker = ''): Segment => ({
  startMs,
  endMs,
  text,
  speaker,
  speakerPerson: null,
})

const segments = [
  seg(0, 2000, 'Where were you born?', 'Tim'),
  seg(2000, 5500, 'In a small village.', 'Oma'),
  seg(7000, 9000, 'Near the river.', 'Oma'),
]

describe('activeSegment', () => {
  it('finds the segment being spoken', () => {
    expect(activeSegment(segments, 0)).toBe(0)
    expect(activeSegment(segments, 1999)).toBe(0)
    expect(activeSegment(segments, 2000)).toBe(1)
    expect(activeSegment(segments, 6000)).toBe(-1)
    expect(activeSegment(segments, 8000)).toBe(2)
    expect(activeSegment(segments, 9000)).toBe(-1)
    expect(activeSegment([], 10)).toBe(-1)
    expect(activeSegment([seg(500, 500, 'tick')], 500)).toBe(0)
    expect(activeSegment([seg(500, 900, 'later')], 100)).toBe(-1)
  })
})

describe('recorder helpers', () => {
  it('prefers Opus in WebM, falls back to AAC in MP4 on Safari', () => {
    expect(pickMimeType((m) => m.startsWith('audio/webm'))).toBe('audio/webm;codecs=opus')
    expect(pickMimeType((m) => m === 'audio/mp4')).toBe('audio/mp4')
    expect(pickMimeType(() => false)).toBe('')
    expect(pickMimeType(undefined)).toBe('')
  })

  it('names files by what the server recognises', () => {
    const at = new Date(2026, 11, 14, 9, 5)
    expect(recordingFileName('audio/webm;codecs=opus', at)).toBe('recording-2026-12-14-0905.weba')
    expect(recordingFileName('audio/mp4', at)).toBe('recording-2026-12-14-0905.m4a')
    expect(recordingFileName('audio/ogg;codecs=opus', at)).toBe('recording-2026-12-14-0905.ogg')
  })

  it('formats durations', () => {
    expect(formatDuration(0)).toBe('0:00')
    expect(formatDuration(65_400)).toBe('1:05')
    expect(formatDuration(3_723_000)).toBe('1:02:03')
  })
})

class FakeMediaRecorder {
  static isTypeSupported = (m: string) => m === 'audio/mp4'
  static last: FakeMediaRecorder | null = null
  state: RecordingState = 'inactive'
  mimeType: string
  ondataavailable: ((e: { data: Blob }) => void) | null = null
  onstop: (() => void) | null = null
  onerror: (() => void) | null = null
  constructor(_stream: MediaStream, options?: MediaRecorderOptions) {
    this.mimeType = options?.mimeType ?? ''
    FakeMediaRecorder.last = this
  }
  start() {
    this.state = 'recording'
  }
  pause() {
    this.state = 'paused'
  }
  resume() {
    this.state = 'recording'
  }
  stop() {
    this.state = 'inactive'
    this.ondataavailable?.({ data: new Blob(['voice'], { type: this.mimeType }) })
    queueMicrotask(() => this.onstop?.())
  }
}

function fakeEnv(overrides: Partial<RecorderEnv> = {}) {
  let clock = 0
  const stopTrack = vi.fn()
  const env: RecorderEnv = {
    isSecureContext: true,
    getUserMedia: vi.fn(async () => ({ getTracks: () => [{ stop: stopTrack }] }) as unknown as MediaStream),
    MediaRecorder: FakeMediaRecorder as unknown as RecorderEnv['MediaRecorder'],
    now: () => clock,
    ...overrides,
  }
  return { env, stopTrack, advance: (ms: number) => (clock += ms) }
}

describe('Recorder', () => {
  it('records, pauses, resumes and stops', async () => {
    const { env, stopTrack, advance } = fakeEnv()
    const r = new Recorder(env)
    const seen: string[] = []
    r.subscribe((s) => seen.push(s.status))
    await r.start()
    expect(r.state.status).toBe('recording')
    advance(3000)
    r.pause()
    expect(r.state).toEqual({ status: 'paused', elapsedMs: 3000 })
    advance(10_000)
    expect(r.elapsed()).toBe(3000)
    r.resume()
    advance(2000)
    expect(r.elapsed()).toBe(5000)
    r.stop()
    await waitFor(() => expect(r.state.status).toBe('stopped'))
    const state = r.state as Extract<typeof r.state, { status: 'stopped' }>
    expect(state.mime).toBe('audio/mp4')
    expect(state.elapsedMs).toBe(5000)
    expect(await state.blob.text()).toBe('voice')
    expect(stopTrack).toHaveBeenCalled()
    expect(seen).toEqual(['requesting', 'recording', 'paused', 'recording', 'stopped'])
  })

  it('discards a running recording without ending up stopped', async () => {
    const { env } = fakeEnv()
    const r = new Recorder(env)
    await r.start()
    r.discard()
    await Promise.resolve()
    await Promise.resolve()
    expect(r.state.status).toBe('idle')
  })

  it('does not start recording when discarded while asking for the microphone (#157)', async () => {
    let grant: (s: MediaStream) => void = () => {}
    const stopTrack = vi.fn()
    const { env } = fakeEnv({ getUserMedia: () => new Promise((resolve) => (grant = resolve)) })
    FakeMediaRecorder.last = null
    const r = new Recorder(env)
    const started = r.start()
    expect(r.state.status).toBe('requesting')
    r.discard()
    grant({ getTracks: () => [{ stop: stopTrack }] } as unknown as MediaStream)
    await started
    expect(r.state.status).toBe('idle')
    expect(FakeMediaRecorder.last).toBeNull()
    expect(stopTrack).toHaveBeenCalled()
  })

  it('reports a refused microphone', async () => {
    const { env } = fakeEnv({
      getUserMedia: () => Promise.reject(Object.assign(new Error('no'), { name: 'NotAllowedError' })),
    })
    const r = new Recorder(env)
    await r.start()
    expect(r.state).toEqual({ status: 'error', error: 'denied' })
  })

  it('knows when recording cannot work', () => {
    expect(recordingSupport(fakeEnv({ isSecureContext: false }).env)).toBe('insecure')
    expect(recordingSupport(fakeEnv({ MediaRecorder: undefined }).env)).toBe('unsupported')
    expect(recordingSupport(fakeEnv().env)).toBe('ok')
  })
})

function renderRecorder(env: RecorderEnv) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={client}>
      <MemoryRouter>
        <VoiceRecorder
          owner={{ entityType: 'story', entityId: 3 }}
          voiceOf={{ id: 7, name: 'Erna Probst' }}
          env={env}
        />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('VoiceRecorder', () => {
  beforeEach(() => {
    vi.stubGlobal('URL', Object.assign(URL, { createObjectURL: () => 'blob:preview', revokeObjectURL: () => {} }))
  })

  it('explains that recording needs HTTPS', () => {
    mockApi({})
    renderRecorder(fakeEnv({ isSecureContext: false }).env)
    expect(screen.getByText(/Recording needs a secure connection/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Record/ })).not.toBeInTheDocument()
  })

  it('records, previews and uploads as the voice of a person', async () => {
    const fetchMock = mockApi({
      'POST /api/media': [201, { id: 12, title: 'recording', date: '', description: '', transcript: '' }],
      'PUT /api/media/12': [200, { id: 12, title: 'Grandma on the farm' }],
    })
    const user = userEvent.setup()
    const { container } = renderRecorder(fakeEnv().env)
    await user.click(screen.getByRole('button', { name: /Record/ }))
    expect(await screen.findByText('Recording…')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Pause' }))
    expect(screen.getByText('Paused.')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Resume' }))
    await user.click(screen.getByRole('button', { name: 'Stop' }))
    expect(await screen.findByLabelText('The recording you just made')).toHaveAttribute('src', 'blob:preview')
    expect(screen.getByRole('checkbox', { name: 'This is Erna Probst’s voice' })).toBeChecked()
    expect(await axeViolations(container)).toEqual([])

    await user.type(screen.getByRole('textbox', { name: /Title/ }), 'Grandma on the farm')
    await user.click(screen.getByRole('button', { name: 'Save recording' }))
    expect(await screen.findByText('Recording saved.')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Open it' })).toHaveAttribute('href', '/media/12')

    const upload = fetchMock.mock.calls.find(([, init]) => init?.method === 'POST')!
    const url = new URL(String(upload[0]), 'http://localhost')
    expect(Object.fromEntries(url.searchParams)).toEqual({ entityType: 'story', entityId: '3', voiceOf: '7' })
    const file = (upload[1]!.body as FormData).get('file') as File
    expect(file.name).toMatch(/^recording-\d{4}-\d{2}-\d{2}-\d{4}\.m4a$/)
    expect(file.type).toBe('audio/mp4')
  })

  it('records again after discarding', async () => {
    mockApi({})
    const user = userEvent.setup()
    renderRecorder(fakeEnv().env)
    await user.click(screen.getByRole('button', { name: /Record/ }))
    await user.click(await screen.findByRole('button', { name: 'Stop' }))
    await user.click(await screen.findByRole('button', { name: 'Record again' }))
    expect(await screen.findByText('Recording…')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Discard' }))
    expect(screen.getByRole('button', { name: /Record/ })).toBeInTheDocument()
  })
})

const recording: Media = {
  id: 5,
  kind: 'audio',
  mime: 'audio/webm',
  title: 'Grandma tells',
  width: null,
  height: null,
  storage: 'file',
  immichAssetId: null,
  size: 1000,
  originalName: 'recording.weba',
  date: '',
  description: '',
  transcript: 'Where were you born?\nIn a small village.\nNear the river.',
  takenAt: '',
  lat: null,
  lng: null,
  links: [],
  regions: [],
  voices: [],
  segmentCount: 3,
}

describe('timed transcript on the media page', () => {
  let play: ReturnType<typeof vi.fn>
  let paused = true
  beforeEach(() => {
    play = vi.fn(() => Promise.resolve())
    paused = true
    vi.spyOn(HTMLMediaElement.prototype, 'play').mockImplementation(play as unknown as () => Promise<void>)
    vi.spyOn(HTMLMediaElement.prototype, 'paused', 'get').mockImplementation(() => paused)
  })
  afterEach(() => vi.restoreAllMocks())

  it('seeks on click, marks the current sentence and serves captions', async () => {
    mockApi({
      'GET /api/media/5': [200, recording],
      'GET /api/media/5/transcript': [200, { mediaId: 5, segments }],
    })
    const user = userEvent.setup()
    const { container } = renderApp('/media/5')
    const list = await screen.findByRole('list', { name: 'Timed transcript' })
    const audio = container.querySelector('audio')!
    expect(audio.querySelector('track')).toHaveAttribute('kind', 'captions')
    expect(audio.querySelector('track')).toHaveAttribute('src', '/api/media/5/transcript.vtt?v=3')

    const second = screen.getByRole('button', { name: /In a small village/ })
    await user.click(second)
    expect(audio.currentTime).toBe(2)
    expect(play).toHaveBeenCalled()
    expect(second).toHaveAttribute('aria-current', 'true')

    const scrollTo = vi.fn()
    list.scrollTo = scrollTo as unknown as typeof list.scrollTo
    Object.defineProperty(list, 'clientHeight', { configurable: true, value: 100 })
    const third = screen.getByRole('button', { name: /Near the river/ })
    Object.defineProperty(third.parentElement!, 'offsetTop', { configurable: true, value: 400 })
    vi.stubGlobal('matchMedia', (q: string) => ({
      matches: q.includes('reduce'),
      media: q,
      addEventListener() {},
      removeEventListener() {},
    }))
    paused = false
    act(() => {
      audio.currentTime = 8
      fireEvent.timeUpdate(audio)
    })
    expect(third).toHaveAttribute('aria-current', 'true')
    expect(second).not.toHaveAttribute('aria-current')
    expect(scrollTo).toHaveBeenCalledWith({ top: expect.any(Number), behavior: 'auto' })

    act(() => {
      audio.currentTime = 6
      fireEvent.timeUpdate(audio)
    })
    expect(list.querySelector('[aria-current]')).toBeNull()
    expect(screen.getAllByText('Oma:', { exact: false, selector: 'span' })).toHaveLength(2)
    expect(await axeViolations(container)).toEqual([])
  })

  it('imports a transcript file', async () => {
    const fetchMock = mockApi({
      'GET /api/media/5': [200, { ...recording, segmentCount: 0, transcript: '' }],
      'PUT /api/media/5/transcript': [200, { mediaId: 5, segments }],
    })
    const user = userEvent.setup()
    renderApp('/media/5')
    const input = await screen.findByLabelText('Import transcript file')
    await user.upload(
      input,
      new File(['WEBVTT\n\n00:00.000 --> 00:02.000\nHi\n'], 'interview.vtt', { type: 'text/vtt' }),
    )
    expect(await screen.findByText('Imported 3 segments.')).toBeInTheDocument()
    const put = fetchMock.mock.calls.find(([, init]) => init?.method === 'PUT')!
    expect(put[1]!.body).toBe('WEBVTT\n\n00:00.000 --> 00:02.000\nHi\n')
  })

  it('names the speakers of a transcript', async () => {
    const fetchMock = mockApi({
      'GET /api/media/5': [200, recording],
      'GET /api/media/5/transcript': [200, { mediaId: 5, segments }],
      'GET /api/persons': [
        200,
        {
          items: [
            {
              id: 7,
              givenNames: 'Erna',
              surname: 'Probst',
              sex: 'F',
              birthDate: '',
              deathDate: '',
              living: false,
              portrait: null,
            },
          ],
          total: 1,
        },
      ],
      'PUT /api/media/5/speakers': [200, { mediaId: 5, segments }],
    })
    const user = userEvent.setup()
    renderApp('/media/5')
    await user.type(await screen.findByRole('searchbox', { name: 'Who is “Oma”?' }), 'Erna')
    await user.click(await screen.findByRole('button', { name: /^Erna Probst/ }))
    await waitFor(() =>
      expect(fetchMock.mock.calls.some(([u, init]) => init?.method === 'PUT' && String(u).endsWith('/speakers'))).toBe(
        true,
      ),
    )
    const call = fetchMock.mock.calls.find(([u]) => String(u).endsWith('/speakers'))!
    expect(JSON.parse(String(call[1]!.body))).toEqual({ speaker: 'Oma', personId: 7 })
  })
})
