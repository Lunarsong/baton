// Approving an agent's proposal says what making the change oneself says
// (BAT-294): a project's Restore that has tickets wait on each other for ever
// says each step and the wait to end, in the toast a move shows it in, which
// stays until it is closed; in Approve's batch, on the proposal's own card.
import { agentOn, want, type AgentSession, type WebClient } from './support/api'
import { propose } from './support/approve'
import { ticketVersion, undoWindow } from './support/decision'
import { expect, test } from './support/fixtures'
import { addLink, addWait, goalTicket, moveTo } from './support/needs'

/** A dropped project whose one ticket waits on it, an agent's proposal to restore it, and the words its restore warns with. */
async function restoreProposed(lead: WebClient, coord: AgentSession, title: string, ticket: string) {
  const arc = want(await lead.call('POST', '/v1/workspaces/PA/tickets', { type: 'arc', title, priority: 'normal', idempotency_key: `e2e:315:${title.replaceAll(' ', '-')}` }), 201, 'ticket.create').ticket.key as string
  const t = await goalTicket(lead, ticket)
  await addWait(lead, t, { kind: 'ticket', target: arc })
  await moveTo(lead, arc, 'dropped', { reason: 'Not now.' })
  await addLink(lead, t, { kind: 'child-of', target: arc })
  const k = await propose(coord.session, 'PA', 'ticket.transition', { to: 'idea', expected_version: await ticketVersion(lead, arc), reason: 'It is wanted again.' }, { key: arc }, 'It is wanted again.')
  return { k, words: `${arc} is a project, finished only when ${t} is, and ${t} waits on ${arc}: they wait on each other for ever.` }
}

test('a project restored by approving a proposal says which wait to end, until it is closed', async ({ leadPage: page, lead }) => {
  await undoWindow(page, 0)
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-c', 'coordinator', ['read', 'write', 'propose'])
  const { k, words } = await restoreProposed(lead.web, coord, 'Gift cards at checkout', 'Write the help page')
  await page.goto(`/p/${k}`)
  await page.getByRole('button', { name: /^Approve/ }).last().click()
  await expect(page.getByTestId('proposal-approved')).toBeVisible()
  const toast = page.getByTestId('toast').filter({ hasText: words })
  await expect(toast).toHaveCount(1)
  // The call that ends the wait is a program's.
  await expect(toast).not.toContainText('baton call')
  await toast.getByRole('button', { name: 'Dismiss' }).click()
  await expect(toast).toHaveCount(0)
})

test('several approved together: each one’s warning is on its own card', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 0)
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-c', 'coordinator', ['read', 'write', 'propose'])
  const made = [await restoreProposed(lead.web, coord, 'Gift cards at checkout', 'Write the help page'), await restoreProposed(lead.web, coord, 'Seats for four', 'Order the print proofs')]
  await page.goto('/decide?tab=approve')
  await expect(page.locator('[data-testid="approve-row"][data-kind="proposal"]')).toHaveCount(2)
  await page.getByTestId('approve-batch-toggle').click()
  const cards = page.getByTestId('proposal-card')
  await expect(cards).toHaveCount(2)
  for (let i = 0; i < 2; i++) await cards.nth(i).getByTestId('choose-approve').click()
  await page.getByTestId('approve-batch-send-bar').getByTestId('send').click()
  await expect(page.getByTestId('approve-batch-summary')).toHaveText('2 items done.', { timeout: 15_000 })
  for (const { k, words } of made) await expect(cards.filter({ hasText: k }).getByTestId('batch-item-warning')).toContainText(words)
  await expect(page.getByTestId('toast')).toHaveCount(0)
})
