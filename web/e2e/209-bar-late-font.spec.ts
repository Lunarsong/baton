// Playwright test 209 (hotfix batch 35b, BAT-152): the app bar measures
// what fits again when a late font arrives. WebKit fires no loadingdone for
// a font that comes late (only loading), so a bar measured with the
// fallback font stayed folded behind Menu where, in its own font, the
// switcher's tile fits. With spec 158's widest bar (a ten-letter key, a
// 20-letter handle, a count of 128) the fit turns on the font from about
// 1,300 to 1,330 pixels: folded in the fallback font, the whole nav with
// the switcher's name, cut short, in Nunito Sans. The fonts are held 2.5 s
// at 1,315 pixels; once they are in, the bar fits as a fresh measure of it
// says.
import type { Page } from '@playwright/test'
import { want } from './support/api'
import { expect, test } from './support/fixtures'
import { rewrite } from './support/rewrite'

/** Two frames: what a resize or a font starts has been measured. */
const frames = (page: Page) => page.evaluate(() => new Promise<void>((r) => requestAnimationFrame(() => requestAnimationFrame(() => r()))))

const WIDTH = 1315

test('@desktop @webkit fonts held 2.5 s: once they arrive the bar fits as a fresh measure says, at 1,315 pixels with the widest bar (BAT-152)', async ({ leadPage: page, lead }) => {
  // Spec 158's widest bar: a ten-letter key, the Dashboard's count at 128 and a
  // 20-letter handle, by rewriting their reads.
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'QUARTERMAS', name: 'Quartermaster logistics', admin: 'lead' }), 201, 'workspace.create QUARTERMAS')
  await page.route((u) => u.pathname === '/v1/needs' && u.searchParams.get('fields') === 'counts', (route) =>
    rewrite(route, (body) => {
      body.counts.total = 128
    }),
  )
  await page.route('**/v1/auth/session', (route) =>
    rewrite(route, (body) => {
      if (body.person) body.person.handle = 'alexandra-whitfield2'
    }),
  )
  // The fonts are held until the bar has been measured without them, and
  // 2.5 s at least.
  let held = 0
  let release = () => {}
  const gate = new Promise<void>((r) => (release = r))
  await page.route(/\.woff2(\?|$)/, async (route) => {
    held++
    await gate
    await route.continue()
  })
  await page.setViewportSize({ width: WIDTH, height: 800 })
  const start = Date.now()
  // The page's load waits for its fonts: the test goes on once its document is in.
  await page.goto('/w/QUARTERMAS/board', { waitUntil: 'domcontentloaded' })
  await expect(page.getByTestId('phone-needs')).toHaveAttribute('data-known', 'true')
  const bar = page.locator('header[data-fit]')
  await expect(bar).toHaveCount(1)
  await expect.poll(() => held, { message: 'the fonts are asked for, and held' }).toBeGreaterThan(0)
  expect(await page.evaluate(() => document.fonts.status)).toBe('loading')
  await frames(page)
  const before = await bar.getAttribute('data-fit')
  await page.waitForTimeout(Math.max(0, 2500 - (Date.now() - start)))
  release()
  await page.waitForFunction(
    () => {
      let loaded = false
      document.fonts.forEach((f) => (loaded ||= f.status === 'loaded'))
      return document.fonts.status === 'loaded' && loaded
    },
    undefined,
    { timeout: 15_000 },
  )
  await frames(page)
  const settled = await bar.getAttribute('data-fit')
  // A fresh measure: the header's box narrows by a pixel and comes back.
  await page.setViewportSize({ width: WIDTH - 1, height: 800 })
  await frames(page)
  await page.setViewportSize({ width: WIDTH, height: 800 })
  await frames(page)
  const fresh = await bar.getAttribute('data-fit')
  // The width is one where the font decides the fit, or the test shows nothing.
  expect(before, `the bar in the fallback font, against its own font's fit (${fresh}): ${WIDTH} pixels must turn on the font`).not.toBe(fresh)
  expect(settled, `the bar once the fonts are in, against a fresh measure (${fresh})`).toBe(fresh)
})
