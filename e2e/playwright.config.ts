import { defineConfig, devices } from '@playwright/test'

// The stack is started by run.sh; NVR_URL and NVR_PASSWORD come from there.
export default defineConfig({
  testDir: './tests',
  fullyParallel: false,
  workers: 1,
  forbidOnly: !!process.env.CI,
  retries: 0,
  timeout: 60_000,
  reporter: process.env.CI ? [['list'], ['html', { open: 'never' }], ['github']] : [['list']],
  use: {
    // localhost, matching PUBLIC_URL in compose.yaml: WebAuthn refuses IP addresses.
    baseURL: process.env.NVR_URL ?? 'http://localhost:18080',
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
})
