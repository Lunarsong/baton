// Playwright test 299: a read slower than the server's read limit arrives
// late instead of failing. The page's quiet retry asks the server for up to
// 30 seconds (Baton-Read-Limit); meanwhile a page with nothing to show says
// it is still reading, one with rows keeps them, and one that is left stops
// the read.
//
// The slow server is played here: the board's first read is answered busy,
// as one past the read limit is, and the read that asks for longer reaches
// the server only after some seconds. The server's own long read is tested
// on both engines in internal/core and internal/needs.
import type { Page, Route } from '@playwright/test'
import { boardReady, expect, test } from './support/fixtures'

const BOARD = /\/v1\/workspaces\/PA\/board(\?|$)/
const busy = JSON.stringify({
  type: 'urn:baton:problem:busy',
  title: 'Service Unavailable',
  status: 503,
  code: 'busy',
  detail: 'board.get ran past the server’s read limit; nothing was changed.',
  fix: 'Retry in a moment.',
  retryable: true,
  retry_after_ms: 250,
})

/** A server whose board needs ms to read: busy to a read that asks for no more time; asked holds each read's Baton-Read-Limit. */
async function slowBoard(page: Page, ms: number): Promise<{ asked: (string | undefined)[] }> {
  const asked: (string | undefined)[] = []
  await page.route(BOARD, async (route: Route) => {
    if (route.request().method() !== 'GET') return route.continue()
    const limit = route.request().headers()['baton-read-limit']
    asked.push(limit)
    if (!limit) return route.fulfill({ status: 503, contentType: 'application/problem+json', body: busy })
    await new Promise((ok) => setTimeout(ok, ms))
    return route.continue().catch(() => {}) // the page may have gone
  })
  return { asked }
}

test('a board that takes 6 seconds arrives: the page says it is still reading meanwhile, and never shows an error', async ({ leadPage: page }) => {
  const { asked } = await slowBoard(page, 6_000)
  await page.goto('/w/PA/board')
  const still = page.getByTestId('still-reading')
  await expect(still).toHaveText('Still reading. Baton is slow because this computer is busy.', { timeout: 6_000 })
  await expect(still).toHaveCount(1)
  await expect(page.getByTestId('error-state')).toHaveCount(0)
  await boardReady(page)
  expect(asked).toEqual([undefined, '30'])
  await expect(still).toHaveCount(0)
})

test('leaving a page stops the slow read it was waiting for', async ({ leadPage: page }) => {
  const { asked } = await slowBoard(page, 20_000)
  await page.goto('/w/PA/board')
  await expect.poll(() => asked.length).toBe(2)
  const stopped = page.waitForEvent('requestfailed', (r) => BOARD.test(r.url()))
  await page.getByRole('link', { name: 'Dashboard' }).first().click()
  expect((await stopped).failure()?.errorText).toContain('ABORTED')
  await page.waitForTimeout(3_000)
  expect(asked).toHaveLength(2)
})
