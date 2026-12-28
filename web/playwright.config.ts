import { defineConfig, devices } from '@playwright/test'

// Phone size. The tests start the whole program (tests/box.ts) with a real MPD.
export default defineConfig({
  testDir: './tests',
  workers: 1,
  timeout: 60_000,
  use: { ...devices['Pixel 5'], viewport: { width: 360, height: 740 } },
  projects: [
    { name: 'light-en', use: { colorScheme: 'light', locale: 'en-US' } },
    { name: 'dark-de', use: { colorScheme: 'dark', locale: 'de-DE' } },
  ],
})
