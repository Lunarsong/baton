// Playwright test p37 (BAT-38): Team's Connections view, the grid with A's
// selection, as lead, who administers PA. lead ticks three connections,
// gives them attach through Change permissions…, reviews and saves them as
// one connection.update_batch. Meanwhile another admin took write away from
// impl-2's connection, so its item is refused (version_conflict) while the
// other two save: its row shows it as it is now with lead's + attach kept,
// the toast sits above the save bar, and a second save leaves the server
// with the re-applied set, read and attach.
import AxeBuilder from '@axe-core/playwright'
import type { Locator, Page, Request } from '@playwright/test'
import { agentOn, want } from './support/api'
import { expect, test } from './support/fixtures'

/** The next connection.update_batch the page sends. */
function batch(page: Page): Promise<Request> {
  return page.waitForRequest((r) => r.method() === 'POST' && new URL(r.url()).pathname === '/v1/connections/updates')
}

/** Whether two boxes on the screen overlap. */
async function overlap(a: Locator, b: Locator): Promise<boolean> {
  const [x, y] = [await a.boundingBox(), await b.boundingBox()]
  if (!x || !y) return true
  return x.x < y.x + y.width && y.x < x.x + x.width && x.y < y.y + y.height && y.y < x.y + x.height
}

test('tick, change, review and save; a connection changed meanwhile keeps its change and saves on the second review', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  for (const [handle, host] of [['impl-1', 'box-a'], ['impl-2', 'box-b'], ['impl-3', 'box-c']]) await agentOn(lead.web, 'PA', handle, host, 'implementer', ['read', 'write'])
  const scopes = async () => {
    const listed = want(await lead.web.call('GET', '/v1/connections'), 200, 'connection.list')
    return Object.fromEntries((listed.connections ?? []).map((c: { host_label: string; scopes: string[] }) => [c.host_label, [...c.scopes].sort()]))
  }

  // A short window, so the save bar sits at its foot, where the toasts are.
  await page.setViewportSize({ width: page.viewportSize()!.width, height: 400 })
  await page.goto('/team?view=connections')
  const grid = page.getByTestId('team-grid')
  await expect(grid).toBeVisible()
  // The head's claim count sits under claim's label, never on it (team-3.html).
  const via = grid.getByTestId('grid-claim-via')
  await expect(via).toHaveText('3 by write')
  expect(await overlap(via, via.locator('xpath=..').getByText('claim', { exact: true }))).toBe(false)
  const row = (host: string) => grid.locator(`[data-testid="grid-row"][data-host="${host}"]`)
  const cell = (host: string, p: string) => row(host).locator(`[data-scope="${p}"] input`)

  // Tick the three; Change permissions… gives them attach, which Apply only marks.
  for (const h of ['box-a', 'box-b', 'box-c']) await row(h).getByRole('checkbox', { name: /^Select / }).check()
  await expect(page.getByTestId('grid-selection')).toContainText('3 connections selected')
  await page.getByTestId('grid-change').click()
  const dialog = page.getByTestId('grid-change-dialog')
  await dialog.getByRole('radiogroup', { name: 'attach' }).getByText('+ Add').click()
  await page.getByTestId('grid-apply').click()
  await expect(page.getByTestId('grid-selection')).toHaveCount(0)
  await expect(page.getByTestId('grid-save')).toContainText('3 changes on 3 connections')
  for (const h of ['box-a', 'box-b', 'box-c']) await expect(cell(h, 'attach')).toBeChecked()
  expect((await scopes())['box-b']).toEqual(['read', 'write'])

  // Meanwhile another admin takes write away from impl-2's connection.
  const listed = want(await lead.web.call('GET', '/v1/connections'), 200, 'connection.list')
  const b = (listed.connections ?? []).find((c: { host_label: string }) => c.host_label === 'box-b')
  want(await lead.web.call('PATCH', `/v1/agents/impl-2/connections/${b.id}`, { expected_version: b.version, scopes: ['read'] }), 200, 'connection.update')

  // The review lists the three; Save sends them as one batch.
  await page.getByTestId('grid-review').click()
  const review = page.getByTestId('grid-review-dialog')
  await expect(review.getByTestId('grid-review-row')).toHaveCount(3)
  await expect(page.getByTestId('grid-review-lead')).toContainText('3 changes.')
  const first = batch(page)
  await page.getByTestId('grid-save-now').click()
  const sent = (await first).postDataJSON()
  expect(sent.updates).toHaveLength(3)
  expect(sent.updates.map((u: { scopes: string[] }) => [...u.scopes].sort())).toEqual([
    ['attach', 'read', 'write'],
    ['attach', 'read', 'write'],
    ['attach', 'read', 'write'],
  ])

  // Two saved; impl-2's is refused and kept: its row as it is now, with + attach.
  await expect(row('box-a').getByTestId('grid-changed')).toBeVisible()
  await expect(row('box-c').getByTestId('grid-changed')).toBeVisible()
  await expect(row('box-b').getByTestId('grid-conflict')).toHaveText('Changed since you read it: its row shows it as it is now. Your change, + attach, is kept.')
  await expect(cell('box-b', 'write')).not.toBeChecked()
  await expect(cell('box-b', 'attach')).toBeChecked()
  await expect(page.getByTestId('grid-save')).toContainText('1 change on 1 connection')
  // The table keeps its rows' own words in cells, and the save bar beside it (BAT-40).
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  // The toast sits above the save bar, clear of its Review.
  const toast = page.getByTestId('toast').filter({ hasText: '2 connections changed' })
  await expect(toast).toBeVisible()
  await expect.poll(() => overlap(toast, page.getByTestId('grid-bar'))).toBe(false)
  expect(await scopes()).toEqual({ 'box-a': ['attach', 'read', 'write'], 'box-b': ['read'], 'box-c': ['attach', 'read', 'write'] })

  // Reviewed again and saved alone, at its new version: read and attach.
  await page.getByTestId('grid-review').click()
  await expect(review.getByTestId('grid-review-row')).toHaveCount(1)
  const second = batch(page)
  await page.getByTestId('grid-save-now').click()
  const again = (await second).postDataJSON()
  expect(again.updates).toHaveLength(1)
  expect(again.updates[0]).toMatchObject({ handle: 'impl-2', id: b.id, expected_version: b.version + 1 })
  await expect(row('box-b').getByTestId('grid-changed')).toBeVisible()
  await expect(page.getByTestId('grid-bar')).toHaveCount(0)
  expect((await scopes())['box-b']).toEqual(['attach', 'read'])
})
