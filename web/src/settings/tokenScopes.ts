import type { TFunction } from 'i18next'
import type { ApiToken, ApiTokenPermissions, TokenScope } from '../api/types'
import { formatDay } from '../lib/format'

export type ScopeLevel = 'none' | 'read' | 'write'

/** The areas of token scopes, in the order the server lists them, with the levels each one has. */
export const scopeAreas = [
  { area: 'persons', levels: ['read', 'write'] },
  { area: 'families', levels: ['read', 'write'] },
  { area: 'events', levels: ['read', 'write'] },
  { area: 'places', levels: ['read', 'write'] },
  { area: 'sources', levels: ['read', 'write'] },
  { area: 'stories', levels: ['read', 'write'] },
  { area: 'media', levels: ['read', 'write'] },
  { area: 'heirlooms', levels: ['read', 'write'] },
  { area: 'research', levels: ['read', 'write'] },
  { area: 'tree', levels: ['read', 'write'] },
  { area: 'export', levels: ['read'] },
  { area: 'import', levels: ['write'] },
  { area: 'changes', levels: ['read'] },
] as const satisfies readonly { area: string; levels: readonly ('read' | 'write')[] }[]

export type ScopeArea = (typeof scopeAreas)[number]['area']

const scopesOf = (pick: (levels: readonly ('read' | 'write')[]) => 'read' | 'write' | null): TokenScope[] =>
  scopeAreas.flatMap(({ area, levels }) => {
    const level = pick(levels)
    return level ? [`${area}:${level}` as TokenScope] : []
  })

export const presets = {
  read: {
    scopes: scopesOf((l) => (l.includes('read') ? 'read' : null)),
    private: true,
    ownContentOnly: false,
  },
  edit: {
    scopes: scopesOf((l) => (l.includes('write') ? 'write' : 'read')),
    private: true,
    ownContentOnly: false,
  },
  companion: {
    scopes: ['stories:write', 'media:write', 'persons:read', 'tree:read'],
    private: false,
    ownContentOnly: true,
  },
} satisfies Record<string, ApiTokenPermissions>

export type Preset = keyof typeof presets

/** The level a set of scopes gives an area; write includes read. */
export function levelOf(scopes: readonly TokenScope[], area: ScopeArea): ScopeLevel {
  if (scopes.includes(`${area}:write` as TokenScope)) return 'write'
  if (scopes.includes(`${area}:read` as TokenScope)) return 'read'
  return 'none'
}

export function withLevel(scopes: readonly TokenScope[], area: ScopeArea, level: ScopeLevel): TokenScope[] {
  const others = scopes.filter((s) => !s.startsWith(`${area}:`))
  return level === 'none' ? others : [...others, `${area}:${level}` as TokenScope]
}

export const writes = (scopes: readonly TokenScope[]) => scopes.some((s) => s.endsWith(':write'))

function sameScopes(a: readonly TokenScope[], b: readonly TokenScope[]) {
  return scopeAreas.every(({ area }) => levelOf(a, area) === levelOf(b, area))
}

/** The preset a token matches, if any. */
export function presetOf(p: ApiTokenPermissions): Preset | null {
  for (const [name, preset] of Object.entries(presets) as [Preset, ApiTokenPermissions][]) {
    if (
      sameScopes(p.scopes, preset.scopes) &&
      p.private === preset.private &&
      p.ownContentOnly === preset.ownContentOnly
    ) {
      return name
    }
  }
  return null
}

/** What a token may do, in words: its preset, or its areas with their levels, and its limits. */
export function describeScopes(t: TFunction, tok: Pick<ApiToken, 'scopes' | 'private' | 'ownContentOnly'>): string {
  const preset = presetOf(tok)
  if (preset) return t(`tokenScopes.preset_${preset}`)
  const parts = scopeAreas
    .map(({ area }) => ({ area, level: levelOf(tok.scopes, area) }))
    .filter(({ level }) => level !== 'none')
    .map(({ area, level }) =>
      t('tokenScopes.areaLevel', { area: t(`tokenScopes.area_${area}`), level: t(`tokenScopes.level_${level}`) }),
    )
  if (tok.private) parts.push(t('tokenScopes.withPrivate'))
  if (tok.ownContentOnly) parts.push(t('tokenScopes.ownOnly'))
  return parts.join(', ')
}

/** When a token was made, last used and works until. */
export function describeUse(t: TFunction, tok: ApiToken): string {
  return [
    t('apiTokens.created', { date: formatDay(tok.createdAt) }),
    tok.lastUsedAt ? t('apiTokens.lastUsed', { date: formatDay(tok.lastUsedAt) }) : t('apiTokens.neverUsed'),
    tok.revokedAt
      ? t('apiTokens.revokedOn', { date: formatDay(tok.revokedAt) })
      : tok.expiresAt
        ? // expiresAt is the first moment it no longer works; show the last day it does.
          t('apiTokens.expires', { date: formatDay(new Date(new Date(tok.expiresAt).getTime() - 1).toISOString()) })
        : t('apiTokens.noExpiry'),
  ].join(' · ')
}
