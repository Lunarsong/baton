// Playwright test 171 (BAT-115): a route handler that fetches and rewrites
// a server answer, as support/rewrite.ts does for every such handler, ends
// quietly when its page's context closes with the answer still in flight.
// That is what a test's context does when the test ends while the Dashboard
// refreshes itself. The answer is held by a small server here, reached
// through route.fetch's url, so it is in flight when the context closes.
import { createServer } from 'node:http'
import type { AddressInfo } from 'node:net'
import type { Route } from '@playwright/test'
import { expect, test } from './support/fixtures'
import { rewrite } from './support/rewrite'

test('a handler lets its route go only when the answer is gone; any other error still fails it', async () => {
  let fellBack = 0
  const failing = (message: string) => ({ fetch: () => Promise.reject(new Error(message)), fallback: async () => void fellBack++ }) as unknown as Route
  await rewrite(failing('apiResponse.json: Response has been disposed'), () => {})
  expect(fellBack).toBe(1)
  await expect(rewrite(failing('connect ECONNREFUSED 127.0.0.1:9'), () => {})).rejects.toThrow('ECONNREFUSED')
  expect(fellBack).toBe(1)
})

test('a fetched-and-rewritten answer in flight when the context closes ends its handler quietly', async ({ browser, baton, lead }) => {
  let asked!: () => void
  const arrived = new Promise<void>((r) => (asked = r))
  let release!: () => void
  const held = new Promise<void>((r) => (release = r))
  const slow = createServer((_req, res) => {
    asked()
    void held.then(() => res.writeHead(200, { 'content-type': 'application/json' }).end('{"sections":[]}'))
  })
  await new Promise<void>((r) => slow.listen(0, '127.0.0.1', r))
  const upstream = `http://127.0.0.1:${(slow.address() as AddressInfo).port}/`

  const ctx = await browser.newContext({ baseURL: baton.url, viewport: test.info().project.use.viewport ?? undefined })
  await ctx.addCookies([lead.web.browserCookie(baton.url)])
  const page = await ctx.newPage()
  let handled = 0
  let edited = 0
  await page.route(/\/v1\/needs(\?|$)/, (route) => {
    handled++
    return rewrite(route, () => {
      edited++
    }, { url: upstream, timeout: 10_000 })
  })
  await page.goto('/')
  await arrived
  await ctx.close()
  release()
  // The handler ends after the close: wait here, so an error it throws
  // fails this test and not the next.
  await new Promise((r) => setTimeout(r, 1_500))
  slow.closeAllConnections()
  await new Promise<void>((r) => slow.close(() => r()))
  expect(handled).toBeGreaterThan(0)
  expect(edited).toBe(0)
})
