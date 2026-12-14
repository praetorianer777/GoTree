import { existsSync } from 'node:fs'
import { defineConfig, devices } from '@playwright/test'

// The tests use the system's Chrome or Chromium instead of a downloaded
// browser: CI runners ship Chrome, developer machines have one anyway.
const candidates = [
  process.env.CHROME_PATH,
  '/usr/bin/google-chrome',
  '/usr/bin/google-chrome-stable',
  '/usr/bin/chromium',
  '/usr/bin/chromium-browser',
  '/opt/google/chrome/chrome',
  '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
]
const executablePath = candidates.find((p) => p && existsSync(p))
if (!executablePath) throw new Error('No Chrome or Chromium found; set CHROME_PATH')

const port = Number(process.env.E2E_PORT ?? 18095)

export default defineConfig({
  testDir: './e2e',
  globalSetup: './e2e/global-setup.ts',
  // One server and database for all tests, so they run one after another.
  workers: 1,
  fullyParallel: false,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? 'github' : 'list',
  use: {
    baseURL: `http://127.0.0.1:${port}`,
    // A fake microphone that plays a tone, allowed without asking, so the
    // voice recorder can be tested.
    launchOptions: { executablePath, args: ['--use-fake-device-for-media-stream', '--use-fake-ui-for-media-stream'] },
    // The app follows the browser language; the suite is written against English.
    locale: 'en-US',
    trace: 'retain-on-failure',
  },
  projects: [
    // The admin comes from the environment and has to choose a new password
    // first; the other projects sign in with that one.
    { name: 'bootstrap', testMatch: /bootstrap\.setup\.ts/, use: { ...devices['Desktop Chrome'] } },
    {
      name: 'desktop',
      dependencies: ['bootstrap'],
      use: { ...devices['Desktop Chrome'], viewport: { width: 1280, height: 800 } },
    },
    {
      name: 'mobile',
      dependencies: ['bootstrap'],
      use: { ...devices['Pixel 7'], viewport: { width: 390, height: 844 } },
    },
  ],
  webServer: {
    // A fresh data directory per run; the admin comes from the environment.
    command: `sh -c 'rm -rf .e2e-data && exec ../gotree -data-dir .e2e-data -listen 127.0.0.1:${port}'`,
    url: `http://127.0.0.1:${port}/api/health`,
    env: { GOTREE_ADMIN_USER: 'admin', GOTREE_ADMIN_PASSWORD: 'e2e bootstrap horse' },
    reuseExistingServer: false,
    stdout: 'ignore',
    stderr: 'pipe',
  },
})
