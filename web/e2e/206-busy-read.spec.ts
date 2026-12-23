// Playwright test 206 (R394; BAT-170): Baton rides out a busy host. A read
// the server answers 503 busy is sent again quietly, after its retry_after
// and once more with back-off, each time asking the server to read for up to
// 30 seconds, before the page sees an error; while it waits the page shows no error. A read that stays busy ends in plain words,
// with Try again, never the operator's serve flag.
//
// The busy server is played here by answering the board's read in the real
// server's words for an operator whose read ran past the read limit (its fix
// names --read-timeout).
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page, Route } from '@playwright/test'
import { boardReady, expect, test } from './support/fixtures'
import { LOOKS, lookName, setLook } from './support/ticket'

const BOARD = /\/v1\/workspaces\/PA\/board(\?|$)/

const busy = JSON.stringify({
  type: 'urn:baton:problem:busy',
  title: 'Service Unavailable',
  status: 503,
  code: 'busy',
  detail: 'board.get ran past the server’s read limit; nothing was changed.',
  fix: 'Retry in a moment. If reads keep running past it, raise the read limit (5 s) with baton serve’s --read-timeout.',
  retryable: true,
  retry_after_ms: 250,
})

/** Answers the board's read busy n times (always when n < 0), then lets the server answer; count is how many reads came. */
async function busyBoard(page: Page, n: number): Promise<{ count: () => number }> {
  let seen = 0
  await page.route(BOARD, (route: Route) => {
    if (route.request().method() !== 'GET') return route.continue()
    seen++
    if (n < 0 || seen <= n) return route.fulfill({ status: 503, contentType: 'application/problem+json', body: busy })
    return route.continue()
  })
  return { count: () => seen }
}

test('a read the server answers busy twice is sent again quietly: the board shows, and no error ever does', async ({ leadPage: page }) => {
  const board = await busyBoard(page, 2)
  await page.goto('/w/PA/board')
  // The second busy answer came; the page waits out its back-off with no error.
  await expect.poll(board.count).toBe(2)
  await expect(page.getByTestId('error-state')).toHaveCount(0)
  await boardReady(page)
  expect(board.count()).toBe(3)
  await expect(page.getByTestId('error-state')).toHaveCount(0)
})

test('a read that stays busy ends in plain words after two retries, and Try again reads it', async ({ leadPage: page }) => {
  const board = await busyBoard(page, -1)
  await page.goto('/w/PA/board')
  const failed = page.getByTestId('error-state')
  await expect(failed).toBeVisible({ timeout: 15_000 })
  expect(board.count()).toBe(3)
  await expect(failed).toContainText(/Baton is slow because this computer is busy\. It tried again twice, for \d+ seconds in all\./)
  await expect(failed).not.toContainText('read limit')
  await expect(failed).not.toContainText('--read-timeout')
  await page.unroute(BOARD)
  await failed.getByTestId('try-again').click()
  await boardReady(page)
  await expect(failed).toHaveCount(0)
})

// The pictures (R394): the board while its read is retried, and the plain
// error once it stays busy; the lead's view, Graphite dark at 1280.
const out = process.env.BATON_SCREENS
for (const look of LOOKS.filter((l) => lookName(l) === 'graphite-dark')) {
  test(`busy read screens, ${lookName(look)} @desktop`, async ({ leadPage: page, lead }, info) => {
    test.skip(!out, 'captures run with BATON_SCREENS')
    test.setTimeout(120_000)
    const dir = join(out!, info.project.name, lookName(look))
    mkdirSync(dir, { recursive: true })
    await setLook(lead, look)
    await busyBoard(page, 2)
    await page.goto('/w/PA/board')
    // Past the first retry's wait: the page as it waits for the second.
    await page.waitForTimeout(1500)
    await page.screenshot({ path: join(dir, '01-lead-board-read-retried.png') })
    await page.unroute(BOARD)
    await busyBoard(page, -1)
    await page.reload()
    await expect(page.getByTestId('error-state')).toBeVisible({ timeout: 15_000 })
    await page.waitForTimeout(300)
    await page.screenshot({ path: join(dir, '02-lead-board-busy-error.png') })
  })
}
