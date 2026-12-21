import { defineConfig } from '@playwright/test'

export default defineConfig({
  testDir: './e2e',
  timeout: 30000,
  use: { baseURL: 'http://127.0.0.1:4173', headless: true, launchOptions: { channel: 'chrome' } },
  webServer: {
    command: 'node node_modules/vite/bin/vite.js build --configLoader native && node node_modules/vite/bin/vite.js preview --configLoader native --host 127.0.0.1 --port 4173 --strictPort',
    url: 'http://127.0.0.1:4173',
    reuseExistingServer: false,
    timeout: 60000,
    env: { API_TARGET: 'http://127.0.0.1:1' },
  },
})
