// Playwright test 262: the workflow editor's map keeps room for everything
// it draws. The rules several moves share run under the columns, each lower
// than the last, with a lock on a human-only one and its words beside it;
// the key line under the map starts below the lowest of them, so no lock,
// line or label overlaps the key, at 1280 and at 390. On a phone the rules
// and the moves back run down the left, and all of them stay inside the
// map's card, at 390 and at 360, long moves forward included.
import type { Page } from '@playwright/test'
import { want } from './support/api'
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

test('on a phone every line, lock and label of the map stays inside its card @phone', async ({ leadPage: page, lead }) => {
  await openEditor(page)
  // Each mark the map draws that reaches past any side of the map's card.
  const outside = () =>
    page.getByTestId('wf-svg').evaluate((svg) => {
      const card = svg.closest('[data-testid="wf-map"]')!.getBoundingClientRect()
      const out: string[] = []
      for (const el of Array.from(svg.querySelectorAll('path, circle, text'))) {
        const r = el.getBoundingClientRect()
        if (r.width === 0 && r.height === 0) continue
        if (r.left < card.left || r.right > card.right || r.top < card.top || r.bottom > card.bottom)
          out.push(`${el.tagName} ${el.getAttribute('d') ?? el.textContent ?? ''} at ${Math.round(r.left)}-${Math.round(r.right)}, card ${Math.round(card.left)}-${Math.round(card.right)}`)
      }
      return out
    })
  await expect.poll(outside, { message: 'every mark inside the card at 390' }).toEqual([])
  await page.setViewportSize({ width: 360, height: 780 })
  await expect.poll(outside, { message: 'every mark inside the card at 360' }).toEqual([])
  // Two long moves forward, one human only, stay inside the right gutter.
  const cfg = want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  const add = [{ from: ['ready'], to: 'done', guards: { human_only: true } }, { from: ['backlog'], to: 'duplicate' }]
  const config = { ...cfg.config, workflow: { ...cfg.config.workflow, transitions: [...cfg.config.workflow.transitions, ...add] } }
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: cfg.config_version, config }), 200, 'config.change')
  await openEditor(page)
  await expect.poll(outside, { message: 'every mark of two long moves forward inside the card at 360' }).toEqual([])
  await page.setViewportSize({ width: 390, height: 844 })
  await expect.poll(outside, { message: 'every mark of two long moves forward inside the card at 390' }).toEqual([])
})
