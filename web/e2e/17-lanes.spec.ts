// Swimlanes (plan section 6, the board): by assignee or by label, computed
// in the browser from the cards; a card in several lanes appears in each,
// marked, and counts once. The default is no lanes. Not one of section 9's
// numbered tests: the second pass's swimlanes, checked in the browser.
import { want } from './support/api'
import { boardReady, expect, test } from './support/fixtures'

test('lanes by label and by assignee; a card in two lanes counts once', async ({ leadPage: page, lead }) => {
  const t = (await lead.web.call('GET', '/v1/tickets/PA-1')).body.ticket
  expect(t.state).toBe('backlog')
  want(await lead.web.call('PATCH', '/v1/tickets/PA-1', { expected_version: t.version, labels: ['checkout', 'docs'], assignees: ['lead'] }), 200, 'ticket.update')
  const backlog = (await lead.web.call('GET', '/v1/workspaces/PA/board')).body.columns.find((c: { state: string }) => c.state === 'backlog')

  await page.goto('/w/PA/board')
  await boardReady(page)
  // Named by the words it shows (round 3, R3-43).
  const lanes = page.getByRole('combobox', { name: 'Lanes', exact: true })
  await expect(lanes).toHaveValue('none')
  const backlogCount = page.locator('[data-testid="column-head"][data-state="backlog"] [data-testid="column-count"]')
  await expect(backlogCount).toHaveText(String(backlog.count))

  await lanes.selectOption('label')
  const pa1 = page.locator('[data-testid="card"][data-key="PA-1"]')
  await expect(pa1).toHaveCount(2)
  await expect(pa1.first()).toContainText('in 2 lanes')
  await expect(page.getByText('checkout', { exact: true }).first()).toBeVisible()
  // The column still counts PA-1 once.
  await expect(backlogCount).toHaveText(String(backlog.count))

  // The choice is kept in this browser.
  await page.reload()
  await boardReady(page)
  await expect(lanes).toHaveValue('label')
  await expect(pa1).toHaveCount(2)

  await lanes.selectOption('assignee')
  await expect(pa1).toHaveCount(1)
  // The lane of cards with no assignee says so in the words a card uses (board-states.html).
  await expect(page.getByTestId('lane-head').filter({ hasText: 'No assignee' })).toBeVisible()
  await expect(backlogCount).toHaveText(String(backlog.count))

  await lanes.selectOption('none')
  await expect(page.getByTestId('lane-head')).toHaveCount(0)
})
