import { defineConfig } from '@playwright/test'

export default defineConfig({
  testDir: './e2e',
  use: { baseURL: process.env.PULSEOPS_E2E_URL ?? 'http://127.0.0.1:8088', timezoneId: 'UTC' },
  timeout: 45000,
})
