import type { ReactNode } from 'react'
import type { Theme } from '../lib/theme'
import { DarkThemeIcon, LightThemeIcon, SystemThemeIcon } from './icons'

export const modes: { value: Theme; Icon: () => ReactNode }[] = [
  { value: 'system', Icon: SystemThemeIcon },
  { value: 'light', Icon: LightThemeIcon },
  { value: 'dark', Icon: DarkThemeIcon },
]
