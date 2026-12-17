import { MutationCache, QueryCache, QueryClient } from '@tanstack/react-query'
import { ApiError, type AuthState, needsAuthCheck } from '../api/client'

/**
 * Drops every cached query except the auth state. Called whenever the
 * signed-in account changes and after every sign-in, so nothing one person
 * loaded is shown to the next.
 */
export function clearUserData(client: QueryClient): void {
  client.removeQueries({ predicate: (q) => q.queryKey[0] !== 'auth' })
}

function principal(state: AuthState | undefined): string {
  return state?.user ? `${state.user.id}/${state.tree?.id ?? ''}` : ''
}

/**
 * The app's query client. An expired session surfaces as a 401 from any
 * request, a temporary password that still has to be replaced as a 403 with
 * its code; re-checking the auth state then brings up the login or password
 * screen. When that check (or any other) reports a different user or tree
 * than before, the cache is cleared: TanStack keeps old data when a refetch
 * fails, so the next user's 403 would otherwise leave the previous user's
 * people on screen. Tests turn retries off.
 */
export function createQueryClient({ retry = true }: { retry?: boolean } = {}): QueryClient {
  const recheckAuth = (err: Error) => {
    if (needsAuthCheck(err)) void client.invalidateQueries({ queryKey: ['auth'] })
  }
  const queryCache = new QueryCache({ onError: recheckAuth })
  const client: QueryClient = new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: 30_000,
        retry: retry ? (count, err) => !(err instanceof ApiError && err.status < 500) && count < 1 : false,
      },
    },
    queryCache,
    mutationCache: new MutationCache({ onError: recheckAuth }),
  })
  let current: string | undefined
  queryCache.subscribe((event) => {
    if (event.type !== 'updated' || event.query.queryKey[0] !== 'auth' || event.action.type !== 'success') return
    const next = principal(event.query.state.data as AuthState | undefined)
    if (current !== undefined && next !== current) clearUserData(client)
    current = next
  })
  return client
}
