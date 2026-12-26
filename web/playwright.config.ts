// The UI's end-to-end tests (plan section 9): each test starts a real baton
// serve on a temporary data directory and a free port (e2e/support/server.ts).
//
//   npm run e2e                                   SQLite
//   scripts/with-postgres.sh npm --prefix web run e2e    PostgreSQL
//   npm run e2e:screens                           the screenshot pass
//
// Projects: Chromium at 1280x800; Chromium at a 390x844 touch viewport,
// which runs every test not tagged @desktop; and WebKit at 1280x800, which
// runs the tests tagged @webkit (the first four paths). e2e/support/env.ts
// lists the environment variables.
//
// The screenshot pass (e2e/zz-screens.spec.ts; slice 2b plan, section 6;
// ruling R59) runs only on demand: its projects, screens (Chromium at
// 1280x800), screens-phone (390x844) and screens-webkit, are not default
// projects, so a plain playwright test and npm run e2e leave it out. npm
// run e2e:screens runs all three, which write images to BATON_SCREENS
// (test-results/screens by default); check-all runs it as a step of its
// own on SQLite (ruling R90).
import { defineConfig, devices } from '@playwright/test'
import { answersAtOnce } from './e2e/support/chromium'

const screens = /zz-screens\.spec\.ts$/
const launchOptions = { args: [answersAtOnce()] }
const desktop = { ...devices['Desktop Chrome'], launchOptions, viewport: { width: 1280, height: 800 } }
const phone = { ...devices['Desktop Chrome'], launchOptions, viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true, deviceScaleFactor: 3 }
const webkit = { ...devices['Desktop Safari'], viewport: { width: 1280, height: 800 } }

export default defineConfig({
  testDir: 'e2e',
  globalSetup: './e2e/support/global-setup.ts',
  timeout: 60_000,
  expect: { timeout: 5_000 },
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: 0,
  workers: process.env.BATON_E2E_WORKERS ? Number(process.env.BATON_E2E_WORKERS) : 4,
  reporter: process.env.CI ? [['list'], ['html', { open: 'never' }]] : [['list']],
  outputDir: 'test-results',
  use: {
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    colorScheme: 'dark',
  },
  projects: [
    { name: 'desktop', use: desktop, grepInvert: /@phone/, testIgnore: screens },
    { name: 'phone', use: phone, grepInvert: /@desktop/, testIgnore: screens },
    { name: 'webkit', use: webkit, grep: /@webkit/, testIgnore: screens },
    { name: 'screens', use: desktop, testMatch: screens, default: false },
    { name: 'screens-phone', use: phone, testMatch: screens, default: false },
    { name: 'screens-webkit', use: webkit, testMatch: screens, default: false },
  ],
})
