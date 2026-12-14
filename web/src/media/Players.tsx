import type { Ref } from 'react'

interface Props<E> {
  src: string
  label: string
  /** WebVTT made from the timed transcript; empty while there is none. */
  captions: string
  captionsLabel: string
  ref?: Ref<E>
}

export function AudioPlayer({ src, label, captions, captionsLabel, ref }: Props<HTMLAudioElement>) {
  return (
    <audio ref={ref} controls preload="metadata" src={src} className="w-full" aria-label={label}>
      <track kind="captions" src={captions} label={captionsLabel} />
    </audio>
  )
}

export function VideoPlayer({ src, label, captions, captionsLabel, ref }: Props<HTMLVideoElement>) {
  return (
    <video ref={ref} controls preload="metadata" src={src} className="max-h-[70dvh] w-full" aria-label={label}>
      <track kind="captions" src={captions} label={captionsLabel} />
    </video>
  )
}
