// Playwright test 214: an arc's tickets made from its steps while shaping,
// and its dropped steps. In plan review each live step lists the tickets made
// from it, as Building does, and the words say only what is true (R114): the
// plan note, the call, When you approve and Size. A dropped step is no step
// of the plan: in plan review and once approved the plan numbers its live
// steps only and counts no dropped one; the dropped ones are in one closed
// group after the plan, each with why it was dropped and the tickets still
// on it, which stay under On a dropped step.
import { want } from './support/api'
import { arcsWorld, child, newArc } from './support/arcs'
import { claimMove, move } from './support/decision'
import { key } from './support/ticket'
import { expect, test } from './support/fixtures'

test('plan review lists each step’s tickets and says they wait for the approval; a dropped step is apart, closed, and counted nowhere, then and once approved', async ({ leadPage: page, lead }) => {
  test.setTimeout(150_000)
  const w = await arcsWorld(lead.web)
  const arc = await newArc(lead.web, 'Split refunds across cards')
  want(await move(lead.web, arc, 'to-shape'), 200, 'shape this')
  want(await claimMove(w.planner.session, arc, 'shaping'), 200, 'claim and shape')
  const add = async (text: string) => want(await w.planner.session.call('POST', `/v1/tickets/${arc}/items`, { text, idempotency_key: key('item') }), 201, 'item.add').item as { id: string; version: number }
  const one = await add('A refund can be split across cards')
  await add('Each part goes back to its card')
  const three = await add('Finance gets a report of split refunds')
  const from = async (item: string, title: string) =>
    want(await w.planner.session.call('POST', '/v1/workspaces/PA/tickets', { type: 'task', title, priority: 'normal', parent: arc, fields: { from_item: item }, summary: { goal: `${title}, as support expects.` }, idempotency_key: key('from') }), 201, 'ticket.create from a step').ticket.key as string
  // While shaping: two tickets made from step 1, none from step 2, one from step 3, which is then dropped with the ticket still on it.
  const a = await from(one.id, 'Refund form lists the order’s cards')
  const b = await from(one.id, 'Refund splits the amount by card')
  const kept = await from(three.id, 'Split refunds report')
  const drop = want(await w.planner.session.call('PATCH', `/v1/tickets/${arc}/items/${three.id}`, { expected_version: three.version, state: 'dropped', reason: 'Finance reads the provider’s own report.', idempotency_key: key('drop') }), 200, 'item.update dropped')
  expect((drop.warnings as { code: string }[] | undefined)?.map((x) => x.code)).toEqual(['item_has_tickets'])
  want(await move(w.planner.session, arc, 'plan-review'), 200, 'submit plan')
  want(await w.planner.session.call('POST', `/v1/tickets/${arc}/claim/release`, { idempotency_key: key('release') }), 200, 'claim.release after the plan')

  await page.goto(`/t/${arc}`)
  await expect(page.getByTestId('arc-strip').locator('[aria-current="step"]')).toHaveText('Plan review')
  const plan = page.getByTestId('arc-plan')
  const steps = plan.getByTestId('arc-item')
  // The plan's two live steps, numbered 1 and 2; step 1 lists its two tickets, step 2 none.
  await expect(steps).toHaveCount(2)
  // In Plan review the plan's head is the review of its steps (d15c).
  await expect(plan.getByRole('heading', { name: 'Review the plan: 2 steps' })).toBeVisible()
  await expect(steps.nth(1).locator('h3')).toContainText('2Each part goes back to its card')
  await expect(steps.nth(0).locator(`[data-key="${a}"]`)).toBeVisible()
  await expect(steps.nth(0).locator(`[data-key="${b}"]`)).toBeVisible()
  await expect(steps.nth(1).locator('[data-key]')).toHaveCount(0)
  await expect(page.getByTestId('arc-plan-note')).toHaveText('Tickets under this plan wait until you approve it.')
  // The ticket on the dropped step stays visible, on its own list.
  await expect(plan.getByTestId('arc-on-dropped').locator(`[data-key="${kept}"]`)).toBeVisible()
  // The dropped step: one closed group after the plan, which opens to why and the ticket still on it.
  const gone = plan.getByTestId('arc-dropped-steps')
  await expect(gone.locator('summary')).toHaveText('Dropped steps (1)')
  await expect(gone).not.toHaveAttribute('open')
  await expect(gone.getByTestId('arc-dropped-step')).not.toBeVisible()
  await gone.locator('summary').click()
  await expect(gone.getByTestId('arc-dropped-step')).toHaveCount(1)
  await expect(gone.getByTestId('arc-dropped-step').locator('b')).toHaveText('Finance gets a report of split refunds')
  await expect(gone.getByTestId('arc-drop-reason')).toHaveText('Dropped: Finance reads the provider’s own report.')
  await expect(gone.getByTestId('arc-step-settled')).toHaveText(/^plan-1 dropped this step on (Sun|Mon|Tue|Wed|Thu|Fri|Sat) \d{1,2} [A-Z][a-z]{2}\.$/)
  await expect(gone.getByTestId('arc-dropped-tickets')).toHaveText(`Still on it: ${kept}`)
  // The call, the foot, When you approve and Size count every ticket under the arc, the one on the dropped step too, and the live steps with none (R114).
  await expect(page.getByTestId('arc-call')).toContainText(`Waiting for your approval: 3 tickets under ${arc}, step 2 has none`)
  await expect(page.getByTestId('arc-call')).not.toContainText('No ticket exists yet')
  if (test.info().project.name === 'phone') {
    // The tick makes a ticket from step 2, and the foot counts it.
    await expect(page.getByTestId('arc-call-acts')).toContainText(`Approve the plan?4 tickets, then Now after ${w.checkout} · asks you to confirm`)
  } else {
    // When you approve is one click away, under the call (d15c).
    await page.getByTestId('arc-what-approving').click()
    await expect(page.getByTestId('arc-when')).toContainText(`The 3 tickets under ${arc} can be started; agents take them once it is approved. 1 of 2 steps has none yet.`)
  }
  // Size is folded under the plan, one click away (d15c).
  await page.locator('[data-testid="fold-chip"][data-fold="size"]').click()
  await expect(page.getByTestId('arc-size-tickets')).toHaveText('3')
  await page.getByTestId('arc-approve').click()
  await expect(page.getByTestId('arc-move-dialog')).toContainText(`The 3 tickets under ${arc} can be started; a ticket is made from step 2, titled from the step.`)
  // The focus's Later lane and the Dashboard say the same count, never the steps as tickets to be made.
  await page.goto('/w/PA/arcs')
  await expect(page.getByTestId('lane-later').locator(`[data-key="${arc}"]`).getByTestId('arc-plan-line')).toHaveText('Planned by plan-1: 3 tickets, 1 of 2 steps has none.')
  await page.goto('/')
  const row = page.locator('[data-testid="needs-section"][data-section="approve"]').locator(`[data-testid="needs-row"][data-ticket="${arc}"]`)
  await expect(row.getByTestId('needs-row-meta')).toHaveText(/^Planned by plan-1: 3 tickets, 1 of 2 steps has none\s*sent \d{2}:\d{2}$/)
  await page.goto(`/t/${arc}`)

  // Approved: Building numbers the two live steps only and counts no dropped one; the dropped step is apart, closed.
  want(await move(lead.web, arc, 'building'), 200, 'approve plan, left in Later')
  await page.reload()
  await expect(page.getByTestId('arc-strip').locator('[aria-current="step"]')).toHaveText('Building')
  await expect(plan).toContainText('Plan and tickets')
  await expect(steps).toHaveCount(2)
  await expect(steps.nth(1).locator('h3')).toContainText('2Each part goes back to its card')
  await expect(plan.getByTestId('arc-plan-head')).toHaveText(/ · 0 of 2 steps done · 3 tickets$/)
  await expect(plan.getByTestId('arc-step-dropped')).toHaveCount(0)
  await expect(steps.nth(0).locator(`[data-key="${a}"]`)).toBeVisible()
  await expect(plan.getByTestId('arc-on-dropped').locator(`[data-key="${kept}"]`)).toBeVisible()
  await expect(gone.locator('summary')).toHaveText('Dropped steps (1)')
  await expect(gone).not.toHaveAttribute('open')
  await gone.locator('summary').click()
  await expect(gone.getByTestId('arc-drop-reason')).toHaveText('Dropped: Finance reads the provider’s own report.')
})

test('a plan with no ticket yet says so, and who opens them; a ticket made from no step counts in every place', async ({ leadPage: page, lead }) => {
  const w = await arcsWorld(lead.web)
  const arc = await newArc(lead.web, 'Gift card balance on the receipt')
  want(await move(lead.web, arc, 'to-shape'), 200, 'shape this')
  want(await claimMove(w.planner.session, arc, 'shaping'), 200, 'claim and shape')
  want(await w.planner.session.call('POST', `/v1/tickets/${arc}/items`, { text: 'The receipt shows the balance left', idempotency_key: key('item') }), 201, 'item.add')
  await page.goto(`/t/${arc}`)
  await expect(page.getByTestId('arc-plan')).toContainText('The plan so far')
  await expect(page.getByTestId('arc-plan-note')).toHaveText('No ticket yet: plan-1 opens one for each piece of a step.')
  await expect(page.getByTestId('arc-dropped-steps')).toHaveCount(0)
  // A ticket made from no step, then the plan sent: the call, the foot, When you approve and Size count it, as the note does, and the step has none (R114).
  const off = await child(w.planner.session, arc, 'Receipt spacing for the balance line')
  want(await move(w.planner.session, arc, 'plan-review'), 200, 'submit plan')
  want(await w.planner.session.call('POST', `/v1/tickets/${arc}/claim/release`, { idempotency_key: key('release') }), 200, 'claim.release after the plan')
  await page.reload()
  await expect(page.getByTestId('arc-plan').getByTestId('arc-added').locator(`[data-key="${off}"]`)).toBeVisible()
  // Before the approval nothing is after the plan: the ticket is made from no step.
  await expect(page.getByTestId('arc-plan').getByTestId('arc-added').locator('h3')).toContainText('Made from no step')
  await expect(page.getByTestId('arc-plan-note')).toHaveText('Tickets under this plan wait until you approve it.')
  await expect(page.getByTestId('arc-call')).toContainText(`Waiting for your approval: 1 ticket under ${arc}, its step has none`)
  await expect(page.getByTestId('arc-call')).not.toContainText('No ticket exists yet')
  if (test.info().project.name === 'phone') {
    await expect(page.getByTestId('arc-call-acts')).toContainText(`Approve the plan?2 tickets, then Now after ${w.checkout} · asks you to confirm`)
  } else {
    // When you approve is one click away, under the call (d15c).
    await page.getByTestId('arc-what-approving').click()
    await expect(page.getByTestId('arc-when')).toContainText(`The 1 ticket under ${arc} can be started; agents take it once it is approved. Its step has none yet.`)
  }
  // Size is folded under the plan, one click away (d15c).
  await page.locator('[data-testid="fold-chip"][data-fold="size"]').click()
  await expect(page.getByTestId('arc-size-tickets')).toHaveText('1')
  await page.getByTestId('arc-approve').click()
  await expect(page.getByTestId('arc-move-dialog')).toContainText(`The 1 ticket under ${arc} can be started; a ticket is made from step 1, titled from the step.`)
})
