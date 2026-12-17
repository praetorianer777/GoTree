/**
 * Recording a voice with MediaRecorder, as a small state machine the UI
 * subscribes to. The browser parts come in through RecorderEnv, so tests
 * can stand in for them.
 */

export type RecorderError = 'denied' | 'noDevice' | 'failed'

export type RecorderState =
  | { status: 'idle' }
  | { status: 'requesting' }
  | { status: 'recording'; elapsedMs: number }
  | { status: 'paused'; elapsedMs: number }
  | { status: 'stopped'; elapsedMs: number; blob: Blob; mime: string }
  | { status: 'error'; error: RecorderError }

export interface RecorderEnv {
  isSecureContext: boolean
  getUserMedia?: (c: MediaStreamConstraints) => Promise<MediaStream>
  MediaRecorder?: {
    new (stream: MediaStream, options?: MediaRecorderOptions): MediaRecorder
    isTypeSupported?: (mime: string) => boolean
  }
  now: () => number
}

export function browserEnv(): RecorderEnv {
  const md = typeof navigator !== 'undefined' ? navigator.mediaDevices : undefined
  return {
    isSecureContext: typeof window !== 'undefined' && window.isSecureContext,
    getUserMedia: md?.getUserMedia ? (c) => md.getUserMedia(c) : undefined,
    MediaRecorder: typeof MediaRecorder !== 'undefined' ? MediaRecorder : undefined,
    now: () => performance.now(),
  }
}

/**
 * Whether this browser can record here: microphones are only offered to
 * secure contexts (HTTPS, or http://localhost).
 */
export function recordingSupport(env: RecorderEnv): 'ok' | 'insecure' | 'unsupported' {
  if (!env.isSecureContext) return 'insecure'
  if (!env.getUserMedia || !env.MediaRecorder) return 'unsupported'
  return 'ok'
}

/**
 * Opus in WebM where the browser has it (Chrome, Firefox, Android), AAC in
 * MP4 on Safari and iOS. Both are fine for the archive; WAV would only be
 * larger. An empty string lets the browser choose.
 */
export const preferredTypes = [
  'audio/webm;codecs=opus',
  'audio/webm',
  'audio/mp4;codecs=mp4a.40.2',
  'audio/mp4',
  'audio/ogg;codecs=opus',
]

export function pickMimeType(isTypeSupported?: (mime: string) => boolean): string {
  if (!isTypeSupported) return ''
  return preferredTypes.find((m) => isTypeSupported(m)) ?? ''
}

/** A file name whose extension the server recognises the recording by. */
export function recordingFileName(mime: string, at: Date): string {
  const base = mime.split(';')[0] ?? ''
  const ext = base === 'audio/mp4' || base === 'video/mp4' ? 'm4a' : base.endsWith('/ogg') ? 'ogg' : 'weba'
  const pad = (n: number) => String(n).padStart(2, '0')
  const stamp = `${at.getFullYear()}-${pad(at.getMonth() + 1)}-${pad(at.getDate())}-${pad(at.getHours())}${pad(at.getMinutes())}`
  return `recording-${stamp}.${ext}`
}

/** "1:05" or "1:02:03". */
export function formatDuration(ms: number): string {
  const total = Math.max(0, Math.floor(ms / 1000))
  const h = Math.floor(total / 3600)
  const m = Math.floor((total % 3600) / 60)
  const s = String(total % 60).padStart(2, '0')
  return h > 0 ? `${h}:${String(m).padStart(2, '0')}:${s}` : `${m}:${s}`
}

export class Recorder {
  state: RecorderState = { status: 'idle' }
  /** The microphone while recording, e.g. for a level meter. */
  stream: MediaStream | null = null
  private recorder: MediaRecorder | null = null
  private chunks: Blob[] = []
  private listeners = new Set<(s: RecorderState) => void>()
  private accumulated = 0
  private resumedAt = 0
  /** Bumped by every start and discard, so a late microphone answer can tell it is stale. */
  private attempt = 0
  private readonly env: RecorderEnv

  constructor(env: RecorderEnv) {
    this.env = env
  }

  subscribe(fn: (s: RecorderState) => void): () => void {
    this.listeners.add(fn)
    return () => this.listeners.delete(fn)
  }

  private set(state: RecorderState) {
    this.state = state
    for (const fn of this.listeners) fn(state)
  }

  /** Milliseconds recorded so far, pauses left out. */
  elapsed(): number {
    return this.accumulated + (this.state.status === 'recording' ? this.env.now() - this.resumedAt : 0)
  }

  async start(): Promise<void> {
    const { getUserMedia, MediaRecorder: Ctor } = this.env
    if (!getUserMedia || !Ctor) {
      this.set({ status: 'error', error: 'failed' })
      return
    }
    this.reset()
    const attempt = ++this.attempt
    this.set({ status: 'requesting' })
    let stream: MediaStream
    try {
      stream = await getUserMedia({ audio: { echoCancellation: true, noiseSuppression: true } })
    } catch (e) {
      if (attempt !== this.attempt) return
      const name = (e as { name?: string }).name
      this.set({
        status: 'error',
        error:
          name === 'NotAllowedError' || name === 'SecurityError'
            ? 'denied'
            : name === 'NotFoundError'
              ? 'noDevice'
              : 'failed',
      })
      return
    }
    // Discarded, e.g. by leaving the page, while the browser asked for the microphone.
    if (attempt !== this.attempt) {
      for (const t of stream.getTracks()) t.stop()
      return
    }
    const mime = pickMimeType(Ctor.isTypeSupported?.bind(Ctor))
    let rec: MediaRecorder
    try {
      rec = new Ctor(stream, mime ? { mimeType: mime } : undefined)
    } catch {
      for (const t of stream.getTracks()) t.stop()
      this.set({ status: 'error', error: 'failed' })
      return
    }
    this.stream = stream
    this.recorder = rec
    rec.ondataavailable = (e) => {
      if (e.data && e.data.size > 0) this.chunks.push(e.data)
    }
    rec.onstop = () => {
      for (const t of stream.getTracks()) t.stop()
      // A discarded recording still stops, after the next may have begun.
      if (this.recorder !== rec) return
      this.stream = null
      const type = rec.mimeType || mime || this.chunks[0]?.type || 'audio/webm'
      this.set({ status: 'stopped', elapsedMs: this.accumulated, blob: new Blob(this.chunks, { type }), mime: type })
    }
    rec.onerror = () => {
      for (const t of stream.getTracks()) t.stop()
      if (this.recorder !== rec) return
      this.stream = null
      this.set({ status: 'error', error: 'failed' })
    }
    // A timeslice delivers data as it comes, so a long recording does not
    // sit in one buffer until the end.
    rec.start(1000)
    this.resumedAt = this.env.now()
    this.set({ status: 'recording', elapsedMs: 0 })
  }

  pause() {
    if (this.state.status !== 'recording' || !this.recorder) return
    this.recorder.pause()
    this.accumulated += this.env.now() - this.resumedAt
    this.set({ status: 'paused', elapsedMs: this.accumulated })
  }

  resume() {
    if (this.state.status !== 'paused' || !this.recorder) return
    this.recorder.resume()
    this.resumedAt = this.env.now()
    this.set({ status: 'recording', elapsedMs: this.accumulated })
  }

  /** Ends the recording; the state turns "stopped" once the data is in. */
  stop() {
    if ((this.state.status !== 'recording' && this.state.status !== 'paused') || !this.recorder) return
    if (this.state.status === 'recording') this.accumulated += this.env.now() - this.resumedAt
    this.recorder.stop()
  }

  /** Throws the recording away, also one still running. */
  discard() {
    this.attempt++
    if (this.recorder && this.recorder.state !== 'inactive') this.recorder.stop()
    this.releaseStream()
    this.reset()
    this.set({ status: 'idle' })
  }

  private reset() {
    this.recorder = null
    this.chunks = []
    this.accumulated = 0
  }

  private releaseStream() {
    for (const t of this.stream?.getTracks() ?? []) t.stop()
    this.stream = null
  }
}
