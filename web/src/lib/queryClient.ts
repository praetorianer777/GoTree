import { MutationCache, QueryCache, QueryClient } from '@tanstack/react-query'
import { ApiError, needsAuthCheck } from '../api/client'

/**
 * The app's query client. An expired session surfaces as a 401 from any
 * request, a temporary password that still has to be replaced as a 403 with
 * its code; re-checking the auth state then brings up the login or password
 * screen. Tests turn retries off.
 */
export function createQueryClient({ retry = true }: { retry?: boolean } = {}): QueryClient {
  const recheckAuth = (err: Error) => {
    if (needsAuthCheck(err)) void client.invalidateQueries({ queryKey: ['auth'] })
  }
  const client: QueryClient = new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: 30_000,
        retry: retry ? (count, err) => !(err instanceof ApiError && err.status < 500) && count < 1 : false,
      },
    },
    queryCache: new QueryCache({ onError: recheckAuth }),
    mutationCache: new MutationCache({ onError: recheckAuth }),
  })
  return client
}
