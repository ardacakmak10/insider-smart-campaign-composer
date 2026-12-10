// Playwright (D69). `make e2e` calistirir; E2E_BASE_URL stack'in adresidir.
import { defineConfig, devices } from '@playwright/test'

export default defineConfig({
  testDir: 'e2e',
  testMatch: '**/*.e2e.ts',
  timeout: 180_000,
  workers: 1,
  retries: 0,
  reporter: 'list',
  use: {
    baseURL: process.env.E2E_BASE_URL ?? 'http://127.0.0.1:18200',
    // Component'ler ve vitest testleri data-test kullanir (data-testid degil).
    testIdAttribute: 'data-test',
    // Bulunamayan bir oge testi 3 dakika bekletmesin.
    actionTimeout: 30_000,
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
})
