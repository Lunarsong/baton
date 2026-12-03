// Playwright test 7 (plan section 9): an agent's API write appears on the
// board within 2 s (appendix C5), and a reorder waits behind "n updates".
import { agentOn, want } from './support/api'
import { boardReady, card, column, expect, showColumn, test } from './support/fixtures'

test('an agent write appears within 2 s; a reorder waits behind n updates', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const board = (await lead.web.call('GET', '/v1/workspaces/PA/board')).body
  const backlog: { key: string; version: number }[] = board.columns.find((c: { state: string }) => c.state === 'backlog').cards
  const [edited, moved] = backlog

  await page.goto('/w/PA/board')
  await boardReady(page)
  await expect(page.getByTestId('live-mark')).toContainText('Live')

  // An in-place change: the card updates where it is, within 2 s, and says who changed it.
  want(await impl.session.call('PATCH', `/v1/tickets/${edited.key}`, { expected_version: edited.version, title: 'Checkout flow: renamed by the agent' }), 200, 'ticket.update')
  await expect(card(page, edited.key)).toContainText('Checkout flow: renamed by the agent', { timeout: 2000 })
  await expect(card(page, edited.key)).toContainText('by impl-1 on box-a')
  await expect(page.getByTestId('updates')).toHaveCount(0)

  // A move to another column would reorder the board: it waits behind "1 update".
  want(await impl.session.call('POST', `/v1/tickets/${moved.key}/transition`, { expected_version: moved.version, to: 'ready' }), 200, 'ticket.transition')
  await expect(page.getByTestId('updates')).toHaveText('1 update', { timeout: 2000 })
  await expect(column(page, 'backlog').locator(`[data-key="${moved.key}"]`)).toBeVisible()
  await expect(card(page, moved.key)).toContainText('update waiting')

  // A new ticket waits too: now "2 updates".
  const created = want(
    await impl.session.call('POST', '/v1/workspaces/PA/tickets', { idempotency_key: 'e2e:live:1', title: 'Docs: a ticket the agent wrote' }),
    201,
    'ticket.create',
  )
  await expect(page.getByTestId('updates')).toHaveText('2 updates', { timeout: 2000 })
  await expect(card(page, created.ticket.key)).toHaveCount(0)

  // Applying them places both.
  await page.getByTestId('updates').click()
  await expect(column(page, 'backlog').locator(`[data-key="${created.ticket.key}"]`)).toBeVisible()
  await expect(page.getByTestId('updates')).toHaveCount(0)
  await showColumn(page, 'ready')
  await expect(column(page, 'ready').locator(`[data-key="${moved.key}"]`)).toBeVisible()
})
