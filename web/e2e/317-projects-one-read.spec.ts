// Playwright spec 317 (BAT-293): the Projects page reads its projects in one
// request, however many there are, and in one again after an event; it asks
// for no project by itself. What it shows of each comes with that request:
// its tickets by state, and for a plan that waits, whom it waits on, its
// planner and its count.
import type { Page } from '@playwright/test'
import { want } from './support/api'
import { arcsWorld, child, newArc } from './support/arcs'
import { expect, test } from './support/fixtures'

/** The page's reads of projects since it was last asked: lists of them, and reads of one ticket. */
function reads(page: Page) {
  let seen: string[] = []
  page.on('request', (r) => {
    const u = new URL(r.url())
    if (r.method() === 'GET' && /^\/v1\/(workspaces\/PA\/tickets|tickets\/PA-\d+|tickets\/PA-\d+\/items)$/.test(u.pathname)) seen.push(u.pathname + u.search)
  })
  return () => {
    const was = seen
    seen = []
    return was
  }
}
const LIST = '/v1/workspaces/PA/tickets?type=arc&with=project&limit=200'

test('the Projects page reads every project in one request, and again in one after an event', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  const w = await arcsWorld(lead.web)
  const since = reads(page)
  await page.goto('/w/PA/arcs')
  const row = page.getByTestId('lane-now').locator(`[data-key="${w.checkout}"]`)
  await expect(row.getByTestId('arc-progress').locator('li')).toHaveText(['1 done', '1 in progress', '1 in review', '2 ready, 1 blocked', '1 in backlog'])
  await expect(page.getByTestId('live-mark')).toHaveText('Live')
  expect(since()).toEqual([LIST])

  await child(lead.web, w.checkout, 'Round the total')
  await expect(row.getByTestId('arc-progress').locator('li').last()).toHaveText('2 in backlog')
  const again = since()
  expect(again.length).toBeGreaterThan(0)
  expect(again.filter((u) => u !== LIST)).toEqual([])

  // One more project costs no request more.
  const made = await newArc(lead.web, 'Receipts by email')
  await expect(page.locator(`[data-key="${made}"]`).first()).toBeVisible()
  expect(since().filter((u) => u !== LIST)).toEqual([])
  want(await lead.web.call('GET', `/v1/tickets/${made}`), 200, 'ticket.get')
})

test('a read of the projects that fails leaves those read before on the page, with Try again', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  const w = await arcsWorld(lead.web)
  await page.goto('/w/PA/arcs')
  const parts = page.getByTestId('lane-now').locator(`[data-key="${w.checkout}"]`).getByTestId('arc-progress').locator('li')
  await expect(parts.last()).toHaveText('1 in backlog')
  await expect(page.getByTestId('live-mark')).toHaveText('Live')

  const list = (u: URL) => u.pathname === '/v1/workspaces/PA/tickets' && u.searchParams.get('with') === 'project'
  await page.route(list, (r) => r.fulfill({ status: 500, contentType: 'application/problem+json', body: JSON.stringify({ type: 'about:blank', title: 'Internal Server Error', status: 500, code: 'internal', detail: 'The list could not be read.', retryable: true }) }))
  await child(lead.web, w.checkout, 'Round the total')
  const notice = page.getByText('The projects could not be read again. The page shows what was read before.')
  await expect(notice).toBeVisible()
  await expect(parts.last()).toHaveText('1 in backlog')

  await page.unroute(list)
  await page.getByRole('button', { name: 'Try again' }).click()
  await expect(parts.last()).toHaveText('2 in backlog')
  await expect(notice).toHaveCount(0)
})
