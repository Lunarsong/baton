// R367, BAT-135: a claim on a ticket with no assignee makes the claimer its
// assignee, and the ticket's history says the claim did; the Config page's
// "Assign on claim" switch, saved with the Agents and claims card, turns it
// off, as a recorded config version.
import { agentOn, humanOn, want } from './support/api'
import { config } from './support/approve'
import { claimMove, move } from './support/decision'
import { expect, test } from './support/fixtures'
import { newTicket, openTicket } from './support/ticket'

test('an agent’s claim makes it the assignee, the history says the claim did, and the Config page’s switch turns it off', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const t = await newTicket(lead.web, 'Show the refund on the receipt', { goal: 'The receipt names the refund, as support expects.' })
  want(await move(lead.web, t, 'ready'), 200, 'ticket.transition to ready')
  want(await claimMove(impl.session, t, 'in-progress'), 200, 'claim.take with move_to')
  await openTicket(page, t)
  const history = page.getByTestId('history')
  await history.locator('summary').click()
  const ev = history.locator('[data-type="ticket.updated"]').first()
  await expect(ev).toContainText('became its assignee by claiming it')
  await expect(ev.getByTestId('identity-line')).toContainText('impl-1')

  const before = await config(lead.web)
  expect(before.config.assign_on_claim).toBeUndefined()
  await page.goto('/w/PA/admin/config#agents')
  const setting = page.getByTestId('assign-on-claim')
  await expect(setting).toHaveAttribute('data-on', 'true')
  await expect(setting).toContainText('Assign on claim')
  const sw = setting.getByRole('switch')
  await expect(sw).toBeChecked()
  await sw.click()
  await expect(setting).toHaveAttribute('data-on', 'false', { timeout: 10_000 })
  await expect(setting).toContainText('A claim leaves a ticket’s assignees as they are')
  await page.getByTestId('cfg-card-agents').getByTestId('cfg-save').click()
  await expect(page.getByTestId('cfg-sum-agents')).toContainText('assign on claim: off')
  await page.getByTestId('cfg-json').click()
  await expect(page.getByLabel('Config (JSON)')).toHaveValue(/"assign_on_claim": false/)
  const after = await config(lead.web)
  expect(after.config_version).toBe(before.config_version + 1)
  expect(after.config).toEqual({ ...before.config, assign_on_claim: false })

  // Off, a claim assigns no one.
  const t2 = await newTicket(lead.web, 'List the discount above the gift card', { goal: 'The receipt lists the discount first.' })
  want(await move(lead.web, t2, 'ready'), 200, 'ticket.transition to ready')
  want(await claimMove(impl.session, t2, 'in-progress'), 200, 'claim.take with move_to')
  const got = want(await lead.web.call('GET', `/v1/tickets/${t2}`), 200, 'ticket.get') as { ticket: { assignees: string[] } }
  expect(got.ticket.assignees).toEqual([])
})

test('a member reads Assign on claim, with no switch', async ({ page, context, baton, lead }) => {
  const pat = await humanOn(lead.web, 'PA', 'pat', 'member', ['owner'])
  await context.addCookies([pat.browserCookie(baton.url)])
  await page.goto('/w/PA/admin/config#agents')
  const setting = page.getByTestId('assign-on-claim')
  await expect(setting).toContainText('Assign on claim: on')
  await expect(setting).toContainText('Only an admin of PA may change it.')
  await expect(setting.getByRole('switch')).toHaveCount(0)
})
