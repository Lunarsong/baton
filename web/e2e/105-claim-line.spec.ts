// Slice 3's ticket page (plan section 6; ticket-3.html): the claim line
// says who holds the ticket and where, or that nobody does; Claim and Take
// over are each confirmed in a dialog saying what happens, Take over forced
// while the holder still renews; the hand-off composer ends with the
// claim's fate, Keep holding, Release or Park, Park off while the ticket
// waits on nothing and saying so. The Dashboard (needs-3.html, R226 part 11)
// draws an agent's ticket in review, which names no reviewer and which no
// other agent may review, for every person (R346), and another person's takeover of an agent that still renews as a
// Check row for the person who answers for the agent.
import { agentOn, humanOn, want } from './support/api'
import { heldTicket } from './support/claims'
import { claimMove, move, ticketState, ticketVersion } from './support/decision'
import { expect, test } from './support/fixtures'
import { addWait } from './support/needs'
import { newTicket, openTicket, summaryVersion } from './support/ticket'
import { reviewByOther } from './support/workflow'

test('@desktop a person claims a ticket nobody holds, then hands off and releases or parks it', async ({ leadPage: page, lead }) => {
  const t = await newTicket(lead.web, 'Show the refund on the receipt', { goal: 'The receipt names the refund, as support expects.' })
  // In an active state, where the line says nobody holds it (R242).
  want(await move(lead.web, t, 'ready'), 200, 'ticket.transition to ready')
  want(await move(lead.web, t, 'in-progress'), 200, 'ticket.transition to in-progress')
  await openTicket(page, t)
  const line = page.getByTestId('hold-line')
  await expect(line.getByTestId('hold-holder')).toHaveText('Nobody holds it')
  await line.getByTestId('hold-claim').click()
  const claim = page.getByTestId('claim-dialog-claim')
  await expect(claim.getByTestId('claim-happens')).toContainText('No agent moves it')
  await claim.getByTestId('claim-dialog-go').click()
  await expect(line.getByTestId('hold-holder')).toContainText('You hold it')

  // The composer's after-row: Release by default, Park off without an open wait.
  await page.getByTestId('composer-inline').getByLabel('Type').selectOption('handoff')
  const card = page.getByTestId('composer-inline')
  const after = card.getByTestId('handoff-after')
  await expect(after.getByRole('radio', { name: 'Release' })).toBeChecked()
  await expect(after.getByRole('radio', { name: 'Park' })).toBeDisabled()
  await expect(after).toContainText(`Park needs an open wait: ${t} waits on nothing. Add a wait to park it.`)
  await expect(after.getByTestId('handoff-after-line')).toContainText('Who picks it up: nobody holds it after this.')
  await after.getByRole('radio', { name: 'Keep holding' }).check()
  await expect(card.getByTestId('composer-add')).toHaveText('Hand off')
  await after.getByRole('radio', { name: 'Release' }).check()
  await expect(card.getByTestId('composer-add')).toHaveText('Hand off and release')
  await card.getByLabel('Stopped at').fill('The receipt line is drawn; its wording is next.')
  await card.getByTestId('composer-add').click()
  // The release moves it back to Ready (BAT-D50 B), where nobody holding it shows no line.
  await expect.poll(() => ticketState(lead.web, t)).toBe('ready')
  await expect(line).toHaveCount(0)

  // With an open wait, Park is on and picked, and the ticket is parked where it is.
  want(await move(lead.web, t, 'in-progress'), 200, 'ticket.transition back to in-progress')
  const first = await newTicket(lead.web, 'Agree the refund wording with support')
  await addWait(lead.web, t, { kind: 'ticket', target: first, reason: 'Support agrees the wording first.' })
  await page.reload()
  await line.getByTestId('hold-claim').click()
  await page.getByTestId('claim-dialog-claim').getByTestId('claim-dialog-go').click()
  await expect(line.getByTestId('hold-holder')).toContainText('You hold it')
  await page.getByTestId('composer-inline').getByLabel('Type').selectOption('handoff')
  await expect(after.getByRole('radio', { name: 'Park' })).toBeChecked()
  await expect(after).not.toContainText('Park needs an open wait')
  await expect(after.getByTestId('handoff-after-line')).toContainText(`parked on ${first}. When ${first} is done it comes back to`)
  await expect(card.getByTestId('composer-add')).toHaveText('Hand off and park')
  await card.getByLabel('Stopped at').fill('Waiting on the reviewer’s read of the wording.')
  await card.getByTestId('composer-add').click()
  await expect(line.getByTestId('hold-holder')).toHaveText('Nobody holds it')
})

test('@desktop taking over an agent that still renews is forced, and says so', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-b', 'implementer')
  const t = await heldTicket(lead.web, impl, 'Retry the payment call once on a timeout')
  await openTicket(page, t)
  const line = page.getByTestId('hold-line')
  await expect(line.getByTestId('hold-holder')).toContainText('impl-1 lead’s agent · box-b')
  await line.getByTestId('hold-takeover').click()
  const d = page.getByTestId('claim-dialog-takeover')
  await expect(d.getByTestId('claim-forced')).toBeVisible()
  await d.getByLabel('Reason').fill('impl-1 is stuck on the old branch.')
  await d.getByTestId('claim-dialog-go').click()
  await expect(d).toBeHidden()
  await expect(line.getByTestId('hold-holder')).toContainText('You hold it')
})

test('The Dashboard draws a ticket in review and an agent’s claim taken by force, as needs-3.html words them', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  // Its move out of review takes a review by someone else, as an admin ticks it.
  await reviewByOther(lead.web)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-b', 'implementer')
  const ops = await humanOn(lead.web, 'PA', 'ops', 'admin')
  // impl-1 moves its ticket into review; no reviewer is named and no other agent may review, so it waits on every person but its writer (R346).
  const r = await heldTicket(lead.web, impl, 'Coupon codes in the receipt')
  // Its hand-off before the move is what it asks of the review.
  want(await impl.session.call('POST', `/v1/tickets/${r}/handoff`, { idempotency_key: `${r}:handoff:ask`, stopped_at: '3 findings fixed' }), 201, 'handoff.write')
  const fields = { head_revision: '4f2a9c1e', verification: [{ check: 'unit tests', result: 'pass', evidence: '50 of 50 passed' }] }
  const summary = { expected_version: await summaryVersion(impl.session, r), status: 'Ready for review.' }
  want(await impl.session.call('POST', `/v1/tickets/${r}/transition`, { expected_version: await ticketVersion(impl.session, r), to: 'in-review', fields, summary }), 200, 'ticket.transition to in-review')
  // ops takes over impl-1's claim while it still renews: forced, a Check row for lead, who answers for impl-1.
  const t = await newTicket(lead.web, 'Refund the shipping on a late order', { goal: 'Refund the shipping, as support expects.' })
  want(await move(lead.web, t, 'ready'), 200, 'ticket.transition to ready')
  const c = want(await claimMove(impl.session, t, 'in-progress'), 200, 'claim.take with move_to') as { claim: string; version: number }
  want(await ops.call('POST', `/v1/tickets/${t}/claim/takeover`, { expected_claim_id: c.claim, expected_claim_version: c.version, reason: 'Release is at 16:00.', idempotency_key: `${t}:takeover` }), 200, 'claim.takeover')

  await page.goto('/')
  const review = page.locator('[data-testid="needs-section"][data-section="review"]')
  const row = review.locator(`[data-testid="needs-row"][data-ticket="${r}"]`)
  await expect(row).toContainText('Coupon codes in the receipt')
  // It waits on every person but its writer, so it is for anyone here, not for lead alone (R233).
  await expect(row).toContainText('for anyone here, from impl-1')
  await expect(row).not.toContainText('for you')
  // What impl-1 asks, from the ticket's last hand-off (needs-3.html, R280).
  await expect(row.getByTestId('needs-row-ask')).toHaveText('impl-1 asks: “3 findings fixed”')
  const check = page.locator('[data-testid="needs-section"][data-section="check"]')
  const forced = check.locator('[data-testid="needs-check-row"][data-source="claim_forced"]')
  await expect(forced).toContainText(`ops took over ${t} from impl-1, your agent`)
  await expect(forced.getByTestId('needs-row-why')).toContainText('forced: impl-1 was still renewing')
  await expect(forced).toContainText('“Release is at 16:00.”')
  await expect(forced).toContainText(`you can see both on ${t}`)
})

test('the ticket lists its holder’s three newest progress notes and where the work is', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-b', 'implementer')
  const t = await heldTicket(lead.web, impl, 'Show what a gift card covers')
  await openTicket(page, t)
  await expect(page.getByTestId('progress-none')).toHaveText('impl-1 has reported no progress yet.')
  const notes = ['Gift card field added to the payment step.', 'Running the checkout suite.', 'Code check passes; drafting the covered amount.', 'The covered amount renders under the total.']
  for (const [i, note] of notes.entries()) {
    want(await impl.session.call('POST', '/v1/claims/renew', { tickets: [t], progress: { note, work: { branch: 'checkout-gift', head: `9c1e2a${i}` } } }), 200, 'claim.renew with progress')
  }
  await page.reload()
  const panel = page.getByTestId('progress-block')
  await expect(panel.getByRole('heading', { name: 'Progress' })).toBeVisible()
  await expect(panel).toContainText('3 newest')
  await expect(panel.getByTestId('progress-note')).toHaveText([/^The covered amount renders under the total\./, /^Code check passes; drafting the covered amount\./, /^Running the checkout suite\./])
  // Each note says where the work was when it was reported, under the note
  // (ticket-3.html; BAT-104); the foot says it only when the claim's
  // pointer differs from the newest note's.
  await expect(panel.getByTestId('progress-note-work')).toHaveText(['branch checkout-gift · at 9c1e2a3', 'branch checkout-gift · at 9c1e2a2', 'branch checkout-gift · at 9c1e2a1'])
  await expect(panel.getByTestId('progress-work')).toHaveCount(0)
})
