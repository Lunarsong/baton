// Playwright test 262: the workflow editor's map keeps room for everything
// it draws. The rules several moves share run under the columns, each lower
// than the last, with a lock on a human-only one and its words beside it;
// the key line under the map starts below the lowest of them, so no lock,
// line or label overlaps the key, at 1280 and at 390.
import type { Page } from '@playwright/test'
import { expect, test } from './support/fixtures'

async function openEditor(page: Page) {
  await page.goto('/w/PA/admin/workflow')
  await expect(page.getByTestId('wf-svg')).toBeVisible()
}

test('the map\'s locks, lines and labels never overlap its key line', async ({ leadPage: page }) => {
  await openEditor(page)
  const key = page.getByTestId('wf-map').getByLabel('Key', { exact: true })
  await expect(key).toBeVisible()
  // The key's top, against the bottom of each mark the map draws, in the page's coordinates.
  const overlaps = await page.getByTestId('wf-svg').evaluate((svg, keyTop) => {
    const out: string[] = []
    for (const el of Array.from(svg.querySelectorAll('path, circle, text'))) {
      const r = el.getBoundingClientRect()
      if (r.width === 0 && r.height === 0) continue
      if (r.bottom > keyTop) out.push(`${el.tagName} ${el.getAttribute('d') ?? el.textContent ?? ''} ends at ${Math.round(r.bottom)}`)
    }
    return out
  }, (await key.boundingBox())!.y)
  expect(overlaps, 'every mark ends above the key line').toEqual([])
  // Nothing the map draws is cut off at its foot: the map does not scroll down.
  const map = page.getByTestId('wf-lane').locator('..')
  expect(await map.evaluate((m) => m.scrollHeight - m.clientHeight)).toBeLessThanOrEqual(0)
})
