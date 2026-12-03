// Playwright test p06 (the polish batch, round 0; audit F01 and F12): a
// page that is not there reads as a calm "not here" with where to go next,
// never a red alarm; a read that failed says so with Try again, and a queue
// that could not be read never claims that nothing waits, in its tabs or in
// the app bar's Dashboard count.
import type { Route } from '@playwright/test'
import { expect, test } from './support/fixtures'

/** A server that cannot answer just now: a retryable problem document. */
const unavailable = (route: Route) =>
  route.fulfill({
    status: 503,
    contentType: 'application/problem+json',
    body: JSON.stringify({ type: 'about:blank', title: 'Service Unavailable', status: 503, code: 'unavailable', detail: 'The server could not answer just now.', fix: 'Try again in a moment.', retryable: true }),
  })

test('a missing ticket, decision, workspace or page reads as not here, with where to go next', async ({ leadPage: page }) => {
  const cases: [string, string][] = [
    ['/t/PA-999', 'PA-999 isn’t here, or you can’t see it.'],
    ['/d/PA-D999', 'PA-D999 isn’t here, or you can’t see it.'],
    ['/w/NOPE/board', 'The NOPE board isn’t here, or you can’t see it.'],
    ['/no/such/page', 'There is no page here, or you can’t see it.'],
  ]
  for (const [path, title] of cases) {
    await page.goto(path)
    const here = page.getByTestId('not-here')
    await expect(here, path).toContainText(title)
    await expect(here.getByRole('link', { name: 'Your workspaces' })).toBeVisible()
    // An unknown page offers Your workspaces alone (the written layouts, "Not found").
    await expect(here.getByRole('link', { name: 'Decisions' })).toHaveCount(path === '/no/such/page' ? 0 : 1)
    // Not an alarm: no alert, and no Try again for something that is not there.
    await expect(page.getByRole('main').getByRole('alert'), path).toHaveCount(0)
    await expect(page.getByTestId('try-again')).toHaveCount(0)
  }
  // A decision that is not there keeps its page's frame and crumbs, as
  // loading does (decision.html's 1,000-pixel frame).
  await page.goto('/d/PA-D999')
  await expect(page.getByRole('navigation', { name: 'Breadcrumb' }).getByRole('link', { name: 'Dashboard' })).toBeVisible()
  const frame = await page.getByRole('main').locator('h1').boundingBox()
  const viewport = page.viewportSize()!
  if (viewport.width >= 1100) expect(frame!.x).toBeGreaterThanOrEqual((viewport.width - 1000) / 2)
})

test('a queue that could not be read says so with Try again, and never claims that nothing waits', async ({ leadPage: page }) => {
  // The queue and the counts (needs.get, which the tabs and the bar read).
  const waiting = (u: URL) => (u.pathname === '/v1/decisions' && u.searchParams.get('waiting_on') === 'me') || u.pathname === '/v1/needs'
  await page.route(waiting, unavailable)
  // The Answer tab, which the address names: the demo's ticket waiting for
  // approval would otherwise move Decide to Approve once the counts are read.
  await page.goto('/decide?tab=decide')
  const failed = page.getByTestId('error-state')
  await expect(failed).toContainText('The decisions could not be read.')
  await expect(failed.getByRole('alert')).toBeVisible()
  // No empty state, in any words ("Nothing to decide." among them, R107): nothing is known to wait or not.
  await expect(page.getByTestId('decide-empty')).toHaveCount(0)
  // Decide's first tab is Answer (round 1, R1-23).
  await expect(page.getByRole('tab', { name: /Answer/ })).toContainText('–')
  await expect(page.getByRole('tab', { name: /Ratify/ })).toContainText('–')
  // The app bar's count is not known either: "–", never 0.
  await expect(page.getByTestId('needs-count')).toHaveText('–')
  await expect(page.getByTestId('needs-count')).toHaveAttribute('data-known', 'false')

  await page.unroute(waiting)
  await page.getByTestId('try-again').click()
  await expect(failed).toHaveCount(0)
  await expect(page.getByTestId('decide-rows').or(page.getByTestId('decide-empty'))).toBeVisible()
  await expect(page.getByRole('tab', { name: /Answer/ })).not.toContainText('–')
})

test('a board, a ticket or a member list that could not be read offers Try again, and reads again', async ({ leadPage: page }) => {
  const board = (u: URL) => u.pathname === '/v1/workspaces/PA/board'
  await page.route(board, unavailable)
  await page.goto('/w/PA/board')
  // One verb for a failed read on every page (round 3, R3-53).
  await expect(page.getByTestId('error-state')).toContainText('The PA board could not be read.')
  await page.unroute(board)
  await page.getByTestId('try-again').click()
  await expect(page.getByTestId('board')).toBeVisible()
  await expect(page.getByTestId('error-state')).toHaveCount(0)

  const ticket = (u: URL) => u.pathname === '/v1/tickets/PA-1'
  await page.route(ticket, unavailable)
  await page.goto('/t/PA-1')
  await expect(page.getByTestId('error-state')).toContainText('PA-1 could not be read.')
  await page.unroute(ticket)
  await page.getByTestId('try-again').click()
  await expect(page.getByTestId('ticket-page')).toBeVisible()

  // Members: the failure once, with Try again, and no empty table under it.
  const members = (u: URL) => u.pathname === '/v1/workspaces/PA/members'
  await page.route(members, unavailable)
  await page.goto('/team?ws=PA')
  await expect(page.getByTestId('error-state')).toContainText('PA\'s members could not be read.')
  await expect(page.getByRole('table')).toHaveCount(0)
  await page.unroute(members)
  await page.getByTestId('try-again').click()
  await expect(page.getByRole('row').filter({ hasText: 'lead' }).first()).toBeVisible()

  // A form whose config could not be read: the failure with Try again in
  // the page's frame, never a form that cannot be sent (the written layouts).
  const config = (u: URL) => u.pathname === '/v1/workspaces/PA/config'
  await page.route(config, unavailable)
  for (const [path, form] of [
    ['/w/PA/new', 'new-ticket'],
    ['/w/PA/decide/new', 'raise-form'],
  ] as const) {
    await page.goto(path)
    await expect(page.getByTestId('error-state')).toContainText('could not be read.')
    await expect(page.getByTestId(form)).toHaveCount(0)
  }
  await page.unroute(config)
  await page.getByTestId('try-again').click()
  await expect(page.getByTestId('raise-form')).toBeVisible()
})
