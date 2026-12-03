// Playwright test p11 (the polish batch, round 0; audit F08): a move
// blocked by decisions and a full column says so in words, one section per
// kind of blocker: the decisions to answer first, each with Answer, and
// the column's WIP limit as "holds n; its limit is m", never the raw code
// "Wip". A human may pass both on the record. The move list says the WIP
// limit is checked when you move.
import { agentOn, want } from './support/api'
import { move, raise } from './support/decision'
import { expect, test } from './support/fixtures'
import { newTicket, openTicket, pickMove } from './support/ticket'

test('a move blocked by two decisions and a full column, in words, passed on the record @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const goal = { goal: 'Totals follow the decided rule.' }

  // in-progress full: its limit is what it will hold once a filler moves in.
  const board = want(await lead.web.call('GET', '/v1/workspaces/PA/board'), 200, 'board.get')
  const inProgress: number = board.columns.find((c: { state: string }) => c.state === 'in-progress').count
  const limit = inProgress + 1
  const cfg = want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  want(
    await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: cfg.config_version, config: { ...cfg.config, columns: { ...(cfg.config.columns ?? {}), 'in-progress': { wip: limit } } } }),
    200,
    'config.change',
  )
  const filler = await newTicket(lead.web, 'Blocked: the ticket that fills in-progress', goal)
  want(await move(lead.web, filler, 'ready'), 200, 'filler to ready')
  want(await move(lead.web, filler, 'in-progress'), 200, 'filler to in-progress')

  const t = await newTicket(lead.web, 'Blocked: two decisions and a full column', goal)
  want(await move(lead.web, t, 'ready'), 200, 'to ready')
  const d1 = await raise(impl.session, { question: 'Round each line, or the total?', blocks: [t] })
  const d2 = await raise(impl.session, { question: 'List the discount first?', blocks: [t] })

  await openTicket(page, t)
  // The move picker says when the limit is checked (the header's Move;
  // round 1, R1-19).
  await pickMove(page, t, 'in-progress', async (picker) => {
    // The limit itself, checked as you move (round 2, R2-33).
    await expect(picker.locator('[data-item="in-progress"]')).toContainText(`WIP limit ${limit}, checked when you move`)
  })
  const dialog = page.getByRole('dialog', { name: `${t} is blocked` })
  // Every wait that holds the move, of every kind, with what it is and who
  // owes it (slice 2c plan, section 6; ticket-2c.html's move dialog).
  const decisions = dialog.getByTestId('blocked-waits').locator('[data-testid="blocked-wait"][data-kind="decision"]')
  await expect(decisions).toHaveCount(2)
  await expect(decisions.first()).toHaveAttribute('data-target', d1.key)
  await expect(decisions.first()).toContainText('waiting on')
  await expect(decisions.first().getByTestId('blocked-answer')).toHaveAttribute('href', `/d/${d1.key}`)
  await expect(decisions.nth(1)).toHaveAttribute('data-target', d2.key)
  await expect(dialog.getByTestId('blocked-wip')).toContainText(`in-progress holds ${limit} ${limit === 1 ? 'ticket' : 'tickets'}; its WIP limit is ${limit}.`)
  await expect(dialog.getByTestId('blocked-wip').getByRole('link', { name: filler })).toBeVisible()
  // No raw code, no advice about findings that are not there.
  await expect(dialog).not.toContainText('Wip')
  await expect(dialog.getByTestId('blocked-open')).toHaveCount(0)
  await expect(dialog.getByTestId('blocked-anyway')).toContainText('the move records that you skipped 2 open decisions and the WIP limit')

  await dialog.getByRole('button', { name: 'Move anyway (recorded)', exact: true }).click()
  await expect(page.getByTestId('ticket-state')).toContainText('in-progress')
  const feed = want(await lead.web.call('GET', `/v1/workspaces/PA/events?ticket=${t}&types=ticket.transitioned&full=true`), 200, 'event.read')
  const moved = feed.events.at(-1)
  expect(moved?.data).toMatchObject({ to: 'in-progress', confirmed_wip: { state: 'in-progress', limit } })
  expect(JSON.stringify(moved?.data)).toContain(d1.key)
})

test('Answer in the blocked dialog opens the decision', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const t = await newTicket(lead.web, 'Blocked: one decision', { goal: 'Receipts list the discount.' })
  want(await move(lead.web, t, 'ready'), 200, 'to ready')
  const d = await raise(impl.session, { question: 'Show the code on the receipt?', blocks: [t] })
  await openTicket(page, t)
  await pickMove(page, t, 'in-progress')
  const dialog = page.getByRole('dialog', { name: `${t} is blocked` })
  await expect(dialog.locator('[data-testid="blocked-wait"][data-kind="decision"]')).toHaveAttribute('data-target', d.key)
  await expect(dialog.getByTestId('blocked-wip')).toHaveCount(0)
  await dialog.getByTestId('blocked-answer').click()
  await expect(page).toHaveURL(new RegExp(`/d/${d.key}$`))
  await expect(page.getByTestId('decision-card')).toBeVisible()
})
