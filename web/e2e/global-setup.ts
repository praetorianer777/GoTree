import { startFakeImmich } from './fake-immich'

/** Starts the fake Immich for the whole run; the tests find it in E2E_IMMICH_URL. */
export default async function globalSetup() {
  const { server, url } = await startFakeImmich(Number(process.env.E2E_IMMICH_PORT ?? 18292))
  process.env.E2E_IMMICH_URL = url
  return () => new Promise<void>((resolve) => server.close(() => resolve()))
}
