import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useEffect, useId, useMemo, useRef, useState, useSyncExternalStore } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { updateMedia, uploadMedia, type MediaOwner } from '../api/endpoints'
import type { Media } from '../api/types'
import { Button } from '../components/Button'
import { TextField } from '../components/TextField'
import { browserEnv, formatDuration, Recorder, recordingFileName, recordingSupport, type RecorderEnv } from './recorder'

interface Props {
  /** What the recording is linked to; null keeps it only in the media list. */
  owner: MediaOwner | null
  /** The person whose voice it is, when recording on their page. */
  voiceOf?: { id: number; name: string }
  /** Stands in for the browser in tests. */
  env?: RecorderEnv
}

/**
 * Records a voice in the browser, lets the user listen, redo or discard
 * it, and uploads it through the media upload.
 */
export function VoiceRecorder({ owner, voiceOf, env }: Props) {
  const { t } = useTranslation()
  const environment = useMemo(() => env ?? browserEnv(), [env])
  const recorder = useMemo(() => new Recorder(environment), [environment])
  const state = useSyncExternalStore(
    (fn) => recorder.subscribe(fn),
    () => recorder.state,
  )
  const support = recordingSupport(environment)
  const [elapsed, setElapsed] = useState(0)
  const [title, setTitle] = useState('')
  const [isVoice, setIsVoice] = useState(true)
  const [saved, setSaved] = useState<Media | null>(null)
  const queryClient = useQueryClient()
  const checkboxId = useId()

  useEffect(() => () => recorder.discard(), [recorder])

  useEffect(() => {
    if (state.status !== 'recording') return
    const id = window.setInterval(() => setElapsed(recorder.elapsed()), 250)
    return () => window.clearInterval(id)
  }, [state, recorder])

  const preview = useMemo(() => (state.status === 'stopped' ? URL.createObjectURL(state.blob) : null), [state])
  useEffect(
    () => () => {
      if (preview) URL.revokeObjectURL(preview)
    },
    [preview],
  )

  const upload = useMutation({
    mutationFn: async () => {
      if (state.status !== 'stopped') throw new Error('nothing recorded')
      const file = new File([state.blob], recordingFileName(state.mime, new Date()), { type: state.mime.split(';')[0] })
      let media = await uploadMedia(file, owner, voiceOf && isVoice ? voiceOf.id : undefined)
      if (title.trim()) {
        media = await updateMedia(media.id, {
          title: title.trim(),
          date: media.date,
          description: media.description,
          transcript: media.transcript,
        })
      }
      return media
    },
    onSuccess: (media) => {
      setSaved(media)
      setTitle('')
      recorder.discard()
      void queryClient.invalidateQueries({ queryKey: ['media'] })
      void queryClient.invalidateQueries({ queryKey: ['person'] })
    },
  })

  const start = () => {
    setSaved(null)
    upload.reset()
    void recorder.start()
  }

  if (support !== 'ok') {
    return (
      <p className="rounded-lg border border-slate-300 p-3 text-sm text-slate-700 dark:border-slate-700 dark:text-slate-300">
        {support === 'insecure' ? t('voice.insecure') : t('voice.unsupported')}
      </p>
    )
  }

  const live = state.status === 'recording' || state.status === 'paused'
  return (
    <div className="space-y-3 rounded-xl border border-slate-200 p-3 dark:border-slate-800">
      <p role="status" className="text-sm font-medium">
        {state.status === 'requesting' && t('voice.requesting')}
        {state.status === 'recording' && t('voice.recording')}
        {state.status === 'paused' && t('voice.paused')}
        {state.status === 'stopped' && t('voice.stopped', { duration: formatDuration(state.elapsedMs) })}
        {state.status === 'idle' && saved && (
          <>
            {t('voice.saved')}{' '}
            <Link to={`/media/${saved.id}`} className="text-brand-700 underline underline-offset-4 dark:text-brand-100">
              {t('voice.openSaved')}
            </Link>
          </>
        )}
      </p>
      {state.status === 'error' && (
        <p role="alert" className="text-sm font-medium text-red-700 dark:text-red-400">
          {t(`voice.errors.${state.error}`)}
        </p>
      )}

      {live && (
        <div className="flex items-center gap-3">
          <span className="font-mono text-lg tabular-nums">
            <span className="sr-only">{t('voice.elapsed')} </span>
            {formatDuration(state.status === 'recording' ? Math.max(elapsed, state.elapsedMs) : state.elapsedMs)}
          </span>
          <LevelMeter stream={recorder.stream} active={state.status === 'recording'} />
        </div>
      )}

      <div className="flex flex-wrap gap-2">
        {(state.status === 'idle' || state.status === 'error') && (
          <Button variant="secondary" onClick={start}>
            <span aria-hidden="true" className="text-red-700 dark:text-red-400">
              ●
            </span>
            {state.status === 'error' ? t('voice.tryAgain') : t('voice.record')}
          </Button>
        )}
        {state.status === 'recording' && (
          <Button variant="secondary" onClick={() => recorder.pause()}>
            {t('voice.pause')}
          </Button>
        )}
        {state.status === 'paused' && (
          <Button variant="secondary" onClick={() => recorder.resume()}>
            {t('voice.resume')}
          </Button>
        )}
        {live && <Button onClick={() => recorder.stop()}>{t('voice.stop')}</Button>}
        {live && (
          <Button variant="ghost" onClick={() => recorder.discard()}>
            {t('voice.discard')}
          </Button>
        )}
      </div>

      {state.status === 'stopped' && preview && (
        <div className="space-y-3">
          <Preview src={preview} label={t('voice.preview')} />
          <TextField
            label={t('voice.title')}
            hint={t('voice.titleHint')}
            value={title}
            onChange={(e) => setTitle(e.target.value)}
          />
          {voiceOf && (
            <div className="flex min-h-control items-center gap-2">
              <input
                id={checkboxId}
                type="checkbox"
                className="size-5"
                checked={isVoice}
                onChange={(e) => setIsVoice(e.target.checked)}
              />
              <label htmlFor={checkboxId}>{t('voice.isVoiceOf', { name: voiceOf.name })}</label>
            </div>
          )}
          {upload.error && (
            <p role="alert" className="text-sm font-medium text-red-700 dark:text-red-400">
              {t('voice.uploadFailed', { message: upload.error.message })}
            </p>
          )}
          <div className="flex flex-wrap gap-2">
            <Button busy={upload.isPending} onClick={() => upload.mutate()}>
              {t('voice.save')}
            </Button>
            <Button variant="secondary" disabled={upload.isPending} onClick={start}>
              {t('voice.redo')}
            </Button>
            <Button variant="ghost" disabled={upload.isPending} onClick={() => recorder.discard()}>
              {t('voice.discard')}
            </Button>
          </div>
        </div>
      )}
    </div>
  )
}

function Preview({ src, label }: { src: string; label: string }) {
  return (
    // biome-ignore lint/a11y/useMediaCaption: a preview of what was just recorded, before there can be a transcript
    // eslint-disable-next-line jsx-a11y/media-has-caption -- a preview of what was just recorded, before there can be a transcript
    <audio controls src={src} className="w-full" aria-label={label} />
  )
}

/** A bar showing how loud the microphone is; purely visual. */
function LevelMeter({ stream, active }: { stream: MediaStream | null; active: boolean }) {
  const bar = useRef<HTMLSpanElement>(null)
  useEffect(() => {
    const Ctx = typeof window !== 'undefined' ? window.AudioContext : undefined
    if (!stream || !active || !Ctx) return
    let ctx: AudioContext
    try {
      ctx = new Ctx()
    } catch {
      return
    }
    const analyser = ctx.createAnalyser()
    analyser.fftSize = 512
    ctx.createMediaStreamSource(stream).connect(analyser)
    const data = new Uint8Array(analyser.fftSize)
    let frame = 0
    const tick = () => {
      analyser.getByteTimeDomainData(data)
      let peak = 0
      for (const v of data) peak = Math.max(peak, Math.abs(v - 128))
      if (bar.current) bar.current.style.width = `${Math.min(100, (peak / 128) * 160)}%`
      frame = requestAnimationFrame(tick)
    }
    frame = requestAnimationFrame(tick)
    return () => {
      cancelAnimationFrame(frame)
      void ctx.close()
    }
  }, [stream, active])
  return (
    <span
      aria-hidden="true"
      className="relative block h-3 w-40 overflow-hidden rounded-full border border-slate-500 bg-slate-100 dark:bg-slate-800"
    >
      <span ref={bar} className="absolute inset-y-0 left-0 w-0 bg-brand-700 dark:bg-brand-100" />
    </span>
  )
}
