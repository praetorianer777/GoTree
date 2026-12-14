import { createContext, useContext } from 'react'
import { thumbUrl } from '../api/endpoints'
import type { PortraitRef } from '../api/types'

/**
 * Where a portrait is loaded from. The app uses the media thumbnails; the
 * share view, which may not reach those, provides its own addresses.
 */
export type PortraitSrc = (personId: number | undefined, portrait: PortraitRef, size: 128 | 256) => string

export const PortraitSrcContext = createContext<PortraitSrc>((_id, portrait, size) =>
  thumbUrl(portrait.mediaId, size, portrait.regionId),
)

export const usePortraitSrc = () => useContext(PortraitSrcContext)
