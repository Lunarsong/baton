// Playwright test 31 (the independent review of slice 2a): a column's WIP
// limit (ruling R34) refuses a move into a full column; the move's dialog
// says how full it is, lists the tickets in it, and offers the human the
// recorded confirmation to move past it (design 4.2: a human may drag past
// a column limit after confirming, on the record). The board's count says
// the limit is enforced.
import { want } from './support/api'
import { expect, test } from './support/fixtures'
import { newTicket, openTicket, pickMove } from './support/ticket'

test('a full column lists its tickets, and a human moves past its limit on the record @webkit', async ({ leadPage: page, lead, isMobile }) => {
  // The demo's ready column, with room for one more ticket.
  const board = want(await lead.web.call('GET', '/v1/workspaces/PA/board'), 200, 'board.get')
  const inReady: number = board.columns.find((c: { state: string }) => c.state === 'ready').count
  const limit = inReady + 1
  const cfg = want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  want(
    await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: cfg.config_version, config: { ...cfg.config, columns: { ...(cfg.config.columns ?? {}), ready: { wip: limit } } } }),
    200,
    'config.change',
  )
  const first = await newTicket(lead.web, 'WIP: the ticket that fills ready', { goal: 'Totals follow the decided rule.' })
  const second = await newTicket(lead.web, 'WIP: the ticket moved past the limit', { goal: 'Receipts list the discount.' })
  want(await lead.web.call('POST', `/v1/tickets/${first}/transition`, { expected_version: 1, to: 'ready' }), 200, 'ticket.transition')

  await openTicket(page, second)
  // The header's Move (round 1, R1-19).
  await pickMove(page, second, 'ready')
  const dialog = page.getByRole('dialog', { name: 'ready is at its WIP limit' })
  await expect(dialog.getByTestId('wip-limit')).toHaveText(`ready holds ${limit} ${limit === 1 ? 'ticket' : 'tickets'}; its WIP limit is ${limit}.`)
  await expect(dialog.getByTestId('wip-tickets').getByRole('link', { name: first })).toBeVisible()
  // Keeping it here moves nothing.
  // Its dismiss button is Cancel, as in every dialog (round 1, R1-58).
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(dialog).toBeHidden()
  await expect(page.getByTestId('ticket-state')).toContainText('backlog')

  await pickMove(page, second, 'ready')
  await page.getByRole('dialog', { name: 'ready is at its WIP limit' }).getByRole('button', { name: 'Move anyway', exact: true }).click()
  await expect(page.getByTestId('ticket-state')).toContainText('ready')
  const feed = want(await lead.web.call('GET', `/v1/workspaces/PA/events?ticket=${second}&types=ticket.transitioned&full=true`), 200, 'event.read')
  const moved = feed.events.at(-1)
  expect(moved?.data).toMatchObject({ from: 'backlog', to: 'ready', confirmed_wip: { state: 'ready', limit, count: limit } })

  // The board's count says the limit is enforced.
  await page.goto('/w/PA/board')
  // On a phone the board shows one column at a time, chosen by its tab.
  if (isMobile) await page.getByRole('tablist', { name: 'States' }).getByRole('tab', { name: /^ready\s*\d+/ }).tap()
  const count = page.locator('[data-testid="column-head"][data-state="ready"] [data-testid="column-count"]')
  await expect(count).toHaveText(`${limit + 1}/${limit}`)
  await expect(count).toHaveAttribute('title', `WIP limit ${limit}: a move into a full column is refused, unless a human confirms it, on the record`)
})
