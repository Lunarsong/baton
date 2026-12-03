// Playwright test 215: the arc page nudges a ticket per step (R408 part 2).
// In plan review an open step with no ticket says so, with Make one from the
// step (Shaping marks nothing), and the call names the steps with none;
// approving offers to make a ticket from each step that has none, ticked by
// default unless a new ticket's first state needs a field, in one action
// (item.make_tickets). In Building a step with no ticket says so in place of
// Open, with Make one, and an arc whose open steps all have none says so at
// the top of its plan, with Make a ticket for each step….
import { want } from './support/api'
import { config } from './support/approve'
import { arcsWorld, newArc } from './support/arcs'
import { claimMove, move } from './support/decision'
import { key } from './support/ticket'
import { expect, test } from './support/fixtures'
import type { WebClient } from './support/api'

type Step = { id: string; version: number }

/** An arc shaped by plan-1 with these steps, each with the tickets named, sent to plan review and released. */
async function planned(lead: WebClient, title: string, steps: [string, string[]][]): Promise<{ arc: string; ids: string[]; w: Awaited<ReturnType<typeof arcsWorld>> }> {
  const w = await arcsWorld(lead)
  const arc = await newArc(lead, title)
  want(await move(lead, arc, 'to-shape'), 200, 'shape this')
  want(await claimMove(w.planner.session, arc, 'shaping'), 200, 'claim and shape')
  const ids: string[] = []
  for (const [text, tickets] of steps) {
    const it = want(await w.planner.session.call('POST', `/v1/tickets/${arc}/items`, { text, idempotency_key: key('item') }), 201, 'item.add').item as Step
    ids.push(it.id)
    for (const t of tickets)
      want(await w.planner.session.call('POST', '/v1/workspaces/PA/tickets', { type: 'task', title: t, priority: 'normal', parent: arc, fields: { from_item: it.id }, summary: { goal: `${t}.` }, idempotency_key: key('from') }), 201, 'ticket.create from a step')
  }
  want(await move(w.planner.session, arc, 'plan-review'), 200, 'submit plan')
  want(await w.planner.session.call('POST', `/v1/tickets/${arc}/claim/release`, { idempotency_key: key('release') }), 200, 'claim.release after the plan')
  return { arc, ids, w }
}

/** The arc's tickets, each with its title and the step it is made from. */
async function under(lead: WebClient, arc: string): Promise<{ key: string; title: string; from?: string }[]> {
  const rows = want(await lead.call('GET', `/v1/workspaces/PA/tickets?parent=${arc}&limit=200`), 200, 'ticket.list').tickets as { key: string }[]
  return Promise.all(rows.map(async (r) => {
    const t = want(await lead.call('GET', `/v1/tickets/${r.key}`), 200, 'ticket.get').ticket as { key: string; title: string; fields?: { from_item?: string } }
    return { key: t.key, title: t.title, from: t.fields?.from_item }
  }))
}

test('plan review marks a step with no ticket and makes one from it; approving with the tick makes a ticket from each step left', async ({ leadPage: page, lead }) => {
  test.setTimeout(150_000)
  const { arc, ids } = await planned(lead.web, 'Split refunds across cards', [
    ['A refund can be split across cards', ['Refund form lists the order’s cards', 'Refund splits the amount by card']],
    ['Each part goes back to its card', ['Card refunds by provider']],
    ['Finance sees each split refund', []],
    ['Support can see where each part went', []],
  ])
  await page.goto(`/t/${arc}`)
  await expect(page.getByTestId('arc-strip').locator('[aria-current="step"]')).toHaveText('Plan review')
  const steps = page.getByTestId('arc-plan').getByTestId('arc-item')
  // The call counts the tickets under the steps and names the steps with none; the tick offers to make them, ticked.
  const call = page.getByTestId('arc-call')
  await expect(call.locator('h2')).toHaveText('Waiting for your approval: 3 tickets under 4 steps, steps 3 and 4 have none')
  const tick = page.getByTestId('arc-make-tick')
  await expect(call.getByRole('checkbox', { name: 'When I approve, make a ticket from each step that has none (2)' })).toBeVisible()
  await expect(tick).toBeChecked()
  // Each step with none says so where its tickets go, with Make one; a step with tickets has no such row.
  await expect(steps.nth(0).getByTestId('arc-step-none')).toHaveCount(0)
  await expect(steps.nth(2).getByTestId('arc-step-none')).toHaveText('No ticket yetplan-1 hasn’t opened oneMake one from the step')
  await expect(steps.nth(3).getByTestId('arc-step-none')).toBeVisible()

  // Make one: the title comes from the step and can be changed; the ticket is made under the arc, from the step.
  await steps.nth(2).getByTestId('arc-step-make').click()
  const one = page.getByTestId('arc-make-one')
  await expect(one).toContainText('Make a ticket from step 3')
  await expect(one.getByTestId('arc-make-one-title')).toHaveValue('Finance sees each split refund')
  await one.getByTestId('arc-make-one-title').fill('Split refunds report for finance')
  await one.getByTestId('arc-make-one-confirm').click()
  await expect(one).toHaveCount(0)
  await expect(steps.nth(2).getByTestId('arc-step-none')).toHaveCount(0)
  await expect(steps.nth(2).getByTestId('arc-child')).toHaveText(/Split refunds report for finance/)
  const made = (await under(lead.web, arc)).find((t) => t.title === 'Split refunds report for finance')
  expect(made?.from).toBe(ids[2])
  await expect(call.locator('h2')).toHaveText('Waiting for your approval: 4 tickets under 4 steps, step 4 has none')
  await expect(call.getByRole('checkbox', { name: 'When I approve, make a ticket from each step that has none (1)' })).toBeChecked()

  // The tickets come before the move: when making them is refused, the plan is not approved and nothing is made.
  const made1 = '**/v1/tickets/*/items/tickets'
  await page.route(made1, (r) => r.fulfill({ status: 422, contentType: 'application/problem+json', body: JSON.stringify({ title: 'Refused', status: 422, code: 'invalid_reference', detail: 'Refused for the test.' }) }))
  await page.getByTestId('arc-approve').click()
  await page.getByTestId('arc-move-confirm').click()
  await expect(page.getByTestId('arc-move-dialog')).toContainText('Refused for the test.')
  expect((want(await lead.web.call('GET', `/v1/tickets/${arc}`), 200, 'ticket.get').ticket as { state: string }).state).toBe('plan-review')
  expect(await under(lead.web, arc)).toHaveLength(4)
  await page.unroute(made1)
  await page.getByTestId('arc-move-dialog').getByRole('button', { name: 'Cancel', exact: true }).click()

  // Approve plan, ticked: the dialog says what it makes, and one action makes it and approves the plan.
  await page.getByTestId('arc-approve').click()
  const dlg = page.getByTestId('arc-move-dialog')
  await expect(dlg).toContainText(`The 4 tickets under ${arc} can be started; a ticket is made from step 4, titled from the step.`)
  await dlg.getByTestId('arc-move-confirm').click()
  await expect(page.getByTestId('arc-strip').locator('[aria-current="step"]')).toHaveText('Building')
  const all = await under(lead.web, arc)
  expect(all).toHaveLength(5)
  expect(all.filter((t) => t.from === ids[3]).map((t) => t.title)).toEqual(['Support can see where each part went'])
  // Every open step has a ticket: no step says it has none, and the plan has no banner.
  await expect(steps.nth(3).getByTestId('arc-step-state')).toHaveText('0 of 1 done')
  await expect(page.getByTestId('arc-step-no-ticket')).toHaveCount(0)
  await expect(page.getByTestId('arc-no-tickets')).toHaveCount(0)
})

test('approving unticked makes none; Building marks each step with none and says so at the top, and makes them all or one', async ({ leadPage: page, lead }) => {
  test.setTimeout(150_000)
  const { arc, ids } = await planned(lead.web, 'Gift card balance on the receipt', [
    ['The receipt shows the balance left', []],
    ['The order email shows it too', []],
    ['Support sees it on the order', []],
  ])
  await page.goto(`/t/${arc}`)
  await expect(page.getByTestId('arc-call').locator('h2')).toHaveText('Waiting for your approval: 3 steps, no ticket yet')
  await page.getByTestId('arc-make-tick').uncheck()
  await page.getByTestId('arc-approve').click()
  const dlg = page.getByTestId('arc-move-dialog')
  await expect(dlg).toContainText(`No ticket is under ${arc} yet: plan-1 opens one for each piece of a step.`)
  await dlg.getByTestId('arc-move-confirm').click()
  await expect(page.getByTestId('arc-strip').locator('[aria-current="step"]')).toHaveText('Building')
  expect(await under(lead.web, arc)).toHaveLength(0)

  // Building: each open step says it has no ticket in place of Open, and the plan says so at its top.
  const plan = page.getByTestId('arc-plan')
  const steps = plan.getByTestId('arc-item')
  const banner = plan.getByTestId('arc-no-tickets')
  await expect(banner).toContainText('3 steps have no ticket. plan-1 opens a ticket for each piece of work from its step, or settles the step.')
  await expect(steps.nth(1).getByTestId('arc-step-state')).toHaveText('No ticketMake one')
  await expect(plan.getByTestId('arc-step-open')).toHaveCount(0)

  // Make one from step 2: its title from the step, unchanged.
  await steps.nth(1).getByTestId('arc-step-make').click()
  const one = page.getByTestId('arc-make-one')
  await expect(one.getByTestId('arc-make-one-title')).toHaveValue('The order email shows it too')
  await one.getByTestId('arc-make-one-confirm').click()
  await expect(steps.nth(1).getByTestId('arc-step-state')).toHaveText('0 of 1 done')
  // Step 2 has a ticket now, so the open steps do not all have none: the banner goes, and steps 1 and 3 still say so.
  await expect(banner).toHaveCount(0)
  await expect(plan.getByTestId('arc-step-no-ticket')).toHaveCount(2)
  expect((await under(lead.web, arc)).map((t) => [t.title, t.from])).toEqual([['The order email shows it too', ids[1]]])
})

test('Make a ticket for each step… makes one from every open step with none, in one command', async ({ leadPage: page, lead }) => {
  const { arc, ids } = await planned(lead.web, 'Gift cards in the order history', [
    ['A shopper sees gift card payments in the order history', []],
    ['A refund to a gift card shows there too', []],
  ])
  want(await move(lead.web, arc, 'building'), 200, 'approve plan')
  await page.goto(`/t/${arc}`)
  const plan = page.getByTestId('arc-plan')
  await expect(plan.getByTestId('arc-no-tickets')).toContainText('2 steps have no ticket.')
  await plan.getByTestId('arc-make-all-open').click()
  const all = page.getByTestId('arc-make-all')
  await expect(all).toContainText(`A ticket is made under ${arc} from each of the 2 steps with none, titled from its step.`)
  await all.getByTestId('arc-make-all-confirm').click()
  await expect(plan.getByTestId('arc-no-tickets')).toHaveCount(0)
  await expect(plan.getByTestId('arc-step-no-ticket')).toHaveCount(0)
  await expect(plan.getByTestId('arc-item').nth(0).getByTestId('arc-step-state')).toHaveText('0 of 1 done')
  expect((await under(lead.web, arc)).map((t) => [t.title, t.from])).toEqual([
    ['A shopper sees gift card payments in the order history', ids[0]],
    ['A refund to a gift card shows there too', ids[1]],
  ])
})

test('in Shaping each step lists its tickets, with no mark and no Make one for a step with none', async ({ leadPage: page, lead }) => {
  test.setTimeout(150_000)
  const w = await arcsWorld(lead.web)
  const arc = await newArc(lead.web, 'Gift card top-ups')
  want(await move(lead.web, arc, 'to-shape'), 200, 'shape this')
  want(await claimMove(w.planner.session, arc, 'shaping'), 200, 'claim and shape')
  const a = want(await w.planner.session.call('POST', `/v1/tickets/${arc}/items`, { text: 'A shopper tops up a gift card', idempotency_key: key('item') }), 201, 'item.add').item as Step
  want(await w.planner.session.call('POST', `/v1/tickets/${arc}/items`, { text: 'The top-up shows on the receipt', idempotency_key: key('item') }), 201, 'item.add')
  want(await w.planner.session.call('POST', '/v1/workspaces/PA/tickets', { type: 'task', title: 'Top-up form', priority: 'normal', parent: arc, fields: { from_item: a.id }, summary: { goal: 'Top-up form.' }, idempotency_key: key('from') }), 201, 'ticket.create from a step')
  await page.goto(`/t/${arc}`)
  await expect(page.getByTestId('arc-strip').locator('[aria-current="step"]')).toHaveText('Shaping')
  const plan = page.getByTestId('arc-plan')
  await expect(plan.getByTestId('arc-item')).toHaveCount(2)
  await expect(plan.getByTestId('arc-item').nth(0).getByTestId('arc-child')).toHaveText(/Top-up form/)
  // The planner is still shaping: step 2 is a draft, so it is neither marked nor offered a ticket.
  await expect(plan.getByTestId('arc-step-none')).toHaveCount(0)
  await expect(plan.getByTestId('arc-step-make')).toHaveCount(0)
})

test('a step settled done has no ticket and none is promised: the call, the tick, the dialog, the focus and the Dashboard count the open steps alone', async ({ leadPage: page, lead }) => {
  test.setTimeout(150_000)
  const w = await arcsWorld(lead.web)
  const arc = await newArc(lead.web, 'Gift card expiry dates')
  want(await move(lead.web, arc, 'to-shape'), 200, 'shape this')
  want(await claimMove(w.planner.session, arc, 'shaping'), 200, 'claim and shape')
  const add = async (text: string) => want(await w.planner.session.call('POST', `/v1/tickets/${arc}/items`, { text, idempotency_key: key('item') }), 201, 'item.add').item as Step
  const a = await add('The expiry date shows on the card page')
  const b = await add('Old cards keep no expiry')
  const c = await add('Support can extend a card')
  want(await w.planner.session.call('POST', '/v1/workspaces/PA/tickets', { type: 'task', title: 'Expiry on the card page', priority: 'normal', parent: arc, fields: { from_item: a.id }, summary: { goal: 'Expiry on the card page.' }, idempotency_key: key('from') }), 201, 'ticket.create from a step')
  // Step 2 is settled done while shaping, with no ticket made from it.
  want(await w.planner.session.call('PATCH', `/v1/tickets/${arc}/items/${b.id}`, { expected_version: b.version, state: 'done', fields: { confidence: 'verified', evidence: [{ url: 'https://ci.example.org/runs/4410', url_kind: 'ci_run' }] }, idempotency_key: key('done') }), 200, 'item.update done')
  want(await move(w.planner.session, arc, 'plan-review'), 200, 'submit plan')
  want(await w.planner.session.call('POST', `/v1/tickets/${arc}/claim/release`, { idempotency_key: key('release') }), 200, 'claim.release after the plan')

  await page.goto(`/t/${arc}`)
  const call = page.getByTestId('arc-call')
  await expect(call.locator('h2')).toHaveText('Waiting for your approval: 1 ticket under 3 steps, step 3 has none')
  await expect(call.getByRole('checkbox', { name: 'When I approve, make a ticket from each step that has none (1)' })).toBeChecked()
  const steps = page.getByTestId('arc-plan').getByTestId('arc-item')
  await expect(steps).toHaveCount(3)
  await expect(steps.nth(2).getByTestId('arc-step-none')).toBeVisible()
  await expect(steps.nth(1).getByTestId('arc-step-none')).toHaveCount(0)
  // Step 2 shows Building's Done mark.
  await expect(steps.nth(1).getByTestId('arc-step-done')).toHaveText('Done')
  if (test.info().project.name === 'phone') {
    // The pinned foot counts the ticket the tick makes too.
    await expect(page.getByTestId('arc-call-acts')).toContainText(`Approve the plan?2 tickets, then Now after ${w.checkout} · asks you to confirm`)
  }
  // The focus's Later lane and the Dashboard count the same.
  await page.goto('/w/PA/arcs')
  await expect(page.getByTestId('lane-later').locator(`[data-key="${arc}"]`).getByTestId('arc-plan-line')).toHaveText('Planned by plan-1: 1 ticket, 1 of 3 steps has none.')
  await page.goto('/')
  const row = page.locator('[data-testid="needs-section"][data-section="approve"]').locator(`[data-testid="needs-row"][data-ticket="${arc}"]`)
  await expect(row.getByTestId('needs-row-meta')).toHaveText(/^Planned by plan-1: 1 ticket, 1 of 3 steps has none\s*sent \d{2}:\d{2}$/)

  // Approving makes a ticket from step 3 alone.
  await page.goto(`/t/${arc}`)
  await page.getByTestId('arc-approve').click()
  const dlg = page.getByTestId('arc-move-dialog')
  await expect(dlg).toContainText(`The 1 ticket under ${arc} can be started; a ticket is made from step 3, titled from the step.`)
  await dlg.getByTestId('arc-move-confirm').click()
  await expect(page.getByTestId('arc-strip').locator('[aria-current="step"]')).toHaveText('Building')
  expect((await under(lead.web, arc)).map((t) => t.from).sort()).toEqual([a.id, c.id].sort())
})

test('when a new ticket’s first state needs a field, the tick starts off with the same words, and ticked it is refused once', async ({ leadPage: page, lead }) => {
  test.setTimeout(150_000)
  const { arc } = await planned(lead.web, 'Gift card fraud checks', [
    ['A risky top-up waits for a check', []],
    ['Support sees why a top-up waits', []],
  ])
  // Every new ticket now needs a severity, so a ticket made from a step by its title alone is refused.
  const got = await config(lead.web)
  const cfg = structuredClone(got.config)
  cfg.fields.severity = { type: 'enum', values: ['low', 'high'] }
  cfg.workflow.states.find((s: { name: string }) => s.name === 'backlog').required_fields = ['severity']
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { idempotency_key: key('config'), expected_version: got.config_version, config: cfg }), 200, 'config.change')
  await page.goto(`/t/${arc}`)
  const tick = page.getByTestId('arc-call').getByRole('checkbox', { name: 'When I approve, make a ticket from each step that has none (2)' })
  await expect(tick).toBeVisible()
  await expect(tick).not.toBeChecked()
  // Unticked, the phone's pinned foot counts no ticket from a step.
  if (test.info().project.name === 'phone') await expect(page.getByTestId('arc-call-acts')).toContainText('Approve the plan?2 steps, then ')
  // Ticked, item.make_tickets refuses once, naming the field and the steps; nothing is made and the plan stays in review.
  await tick.check()
  await page.getByTestId('arc-approve').click()
  const dlg = page.getByTestId('arc-move-dialog')
  await dlg.getByTestId('arc-move-confirm').click()
  await expect(dlg).toContainText(`No ticket is made from steps 1 and 2 of ${arc}: a ticket starts in backlog, which needs fields.severity, and one made from a step has its title alone.`)
  expect((want(await lead.web.call('GET', `/v1/tickets/${arc}`), 200, 'ticket.get').ticket as { state: string }).state).toBe('plan-review')
  expect(await under(lead.web, arc)).toHaveLength(0)
  await dlg.getByRole('button', { name: 'Cancel', exact: true }).click()
  // Unticked, approving makes none.
  await tick.uncheck()
  await page.getByTestId('arc-approve').click()
  await expect(dlg).toContainText(`No ticket is under ${arc} yet: plan-1 opens one for each piece of a step.`)
  await dlg.getByTestId('arc-move-confirm').click()
  await expect(page.getByTestId('arc-strip').locator('[aria-current="step"]')).toHaveText('Building')
  expect(await under(lead.web, arc)).toHaveLength(0)
})
