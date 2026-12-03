// Playwright test 170 (hotfix batch 22; board-2c.html's head): a column's
// head judges its name long by the label it shows, not by its state key
// (longColumnName). At 1280, a short key with a long label and a card the
// viewer owes moves its count into the note, "1 of n for you", and the
// label stays whole.
import { agentOn, want } from './support/api'
import { boardReady, expect, test } from './support/fixtures'
import { addWait, goalTicket } from './support/needs'

const LABEL = 'Backlog, not yet triaged'

test('a short key with a long label: the head says how many of its cards are for you and keeps its label whole at 1280 @desktop', async ({ leadPage: page, lead }) => {
  await page.setViewportSize({ width: 1280, height: 800 })
  const cfg = want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  const states = cfg.config.workflow.states.map((s: { name: string }) => (s.name === 'backlog' ? { ...s, label: LABEL } : s))
  want(
    await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: cfg.config_version, config: { ...cfg.config, workflow: { ...cfg.config.workflow, states } } }),
    200,
    'config.change',
  )
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const owed = await goalTicket(lead.web, 'Board head: the rounding rule for the cap')
  await addWait(impl.session, owed, { kind: 'actor', target: 'lead', reason: 'confirm the rounding rule for the cap' })

  await page.goto('/w/PA/board')
  await boardReady(page)
  const col = want(await lead.web.call('GET', '/v1/workspaces/PA/board'), 200, 'board.get').columns.find((c: { state: string }) => c.state === 'backlog')
  expect(col.for_you).toBeGreaterThan(0)
  const head = page.locator('[data-testid="column-head"][data-state="backlog"]')
  const name = head.getByTestId('column-name')
  await expect(name).toHaveText(LABEL)
  // The label is long, though its key is short: the note carries the count.
  await expect(head.getByTestId('column-for-you')).toHaveText(`${col.for_you} of ${col.cards.length} for you`)
  // And the label is whole, never cut.
  expect(await name.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
})
