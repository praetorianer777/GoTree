import { localizeFields, localizeServerMessage } from '../lib/serverMessages'

export class ApiError extends Error {
  readonly status: number
  readonly fields: Record<string, string>
  /** A machine-readable reason some endpoints add, e.g. "immich_permission". */
  readonly code: string
  /** The Immich permission a key lacks, with code "immich_permission". */
  readonly permission: string

  constructor(status: number, message: string, fields: Record<string, string> = {}, code = '', permission = '') {
    super(localizeServerMessage(message))
    this.status = status
    this.fields = localizeFields(fields)
    this.code = code
    this.permission = permission
  }
}

/** The server's code for a user who must replace a temporary password first. */
export const passwordChangeRequired = 'password_change_required'

/** Whether an error means the session ended or must change its password first. */
export function needsAuthCheck(err: unknown): boolean {
  return err instanceof ApiError && (err.status === 401 || (err.status === 403 && err.code === passwordChangeRequired))
}

async function request<T>(method: string, path: string, body?: unknown, signal?: AbortSignal, text = false): Promise<T> {
  const headers: Record<string, string> = { Accept: 'application/json' }
  if (body !== undefined) headers['Content-Type'] = text ? 'text/plain; charset=utf-8' : 'application/json'
  const res = await fetch(`/api${path}`, {
    method,
    signal,
    headers,
    body: body === undefined ? undefined : text ? String(body) : JSON.stringify(body),
  })
  if (!res.ok) {
    let message = res.statusText
    let fields: Record<string, string> = {}
    let code = ''
    let permission = ''
    try {
      const err = (await res.json()) as { error?: string; fields?: Record<string, string>; code?: string; permission?: string }
      message = err.error ?? message
      fields = err.fields ?? {}
      code = err.code ?? ''
      permission = err.permission ?? ''
    } catch {
      // Non-JSON error bodies (e.g. a proxy page) keep the status text.
    }
    throw new ApiError(res.status, message, fields, code, permission)
  }
  if (res.status === 204) return undefined as T
  return (await res.json()) as T
}

/** Uploads one file as multipart form data ("file"). */
export async function uploadFile<T>(path: string, file: File, extra: Record<string, File> = {}): Promise<T> {
  const body = new FormData()
  body.append('file', file)
  for (const [field, f] of Object.entries(extra)) body.append(field, f)
  const res = await fetch(`/api${path}`, { method: 'POST', body, headers: { Accept: 'application/json' } })
  if (!res.ok) {
    let message = res.statusText
    try {
      message = ((await res.json()) as { error?: string }).error ?? message
    } catch {
      // keep the status text
    }
    throw new ApiError(res.status, message)
  }
  return (await res.json()) as T
}

export const getJSON = <T>(path: string, signal?: AbortSignal) => request<T>('GET', path, undefined, signal)
export const postJSON = <T>(path: string, body?: unknown) => request<T>('POST', path, body)
export const putJSON = <T>(path: string, body: unknown) => request<T>('PUT', path, body)
export const patchJSON = <T>(path: string, body: unknown) => request<T>('PATCH', path, body)
export const del = (path: string) => request<void>('DELETE', path)
/** PUTs a text body as it is, e.g. a transcript file. */
export const putText = <T>(path: string, text: string) => request<T>('PUT', path, text, undefined, true)

export interface Health {
  status: 'ok' | 'degraded'
  version: string
  database: 'ok' | 'unreachable'
}

export const getHealth = (signal?: AbortSignal) => getJSON<Health>('/health', signal)

export interface User {
  id: number
  username: string
  displayName: string
  role: 'admin' | 'user'
  /** A person signs in; a service account is an app that only uses API tokens. */
  kind: 'person' | 'service'
}

export interface AuthState {
  setupRequired: boolean
  /** Setup from another machine needs the code the server printed to its log. */
  setupCodeRequired?: boolean
  user: User | null
  tree: { id: number; name: string; role: 'owner' | 'editor' | 'viewer' } | null
  /** Signed in with a password an administrator chose; a new one comes first. */
  passwordChangeRequired?: boolean
}

export const getAuthState = (signal?: AbortSignal) => getJSON<AuthState>('/auth/state', signal)

export interface SetupInput {
  username: string
  password: string
  treeName: string
  setupCode?: string
}

export const setup = (input: SetupInput) => postJSON<AuthState>('/auth/setup', input)
export const login = (username: string, password: string) => postJSON<void>('/auth/login', { username, password })
export const logout = () => postJSON<void>('/auth/logout')
