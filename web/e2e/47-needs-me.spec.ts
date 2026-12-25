// Playwright test 47 (slice 2c plan, sections 0, 6 and 7; R63, R64, R2-24;
// ruling 27, ruling 30; needs.html): The Dashboard is home. lead's Dashboard holds
// what waits on lead once each, in sections, the count in the bar the sum of
// the counted sections, FYI and what lead asked of others left out; a
// decision lead asked of pat is under You asked, uncounted; three items lead
// owns on one ticket are one row; acting from a row removes it and lowers
// the count. An Approve row, and a ?move= link, open the ticket's review
// step and record no move; its Approve makes the human-only move, Reject…
// asks a reason, and Next follows the list it came from (ui_approve_detail).
// Decide's Approve in a batch never takes a ticket, whose row there opens
// the review step (ui_no_batch_approval).
import { want } from './support/api'
import { headSeq } from './support/decision'
import { expect, test } from './support/fixtures'
import { counts, needs, needsWorld } from './support/needs'

/** The events of a type on a ticket after a sequence. */
async function eventsAfter(c: { call: (m: string, p: string, b?: unknown, q?: Record<string, string | number>) => Promise<{ status: number; body: any }> }, after: number, ws = 'PA'): Promise<any[]> {
  return want(await c.call('GET', `/v1/workspaces/${ws}/events`, undefined, { after, limit: 200, wait: 0 }), 200, 'event.read').events ?? []
}

test('The Dashboard holds what waits on lead once, in sections, and the bar counts them', async ({ leadPage: page, lead, baton }) => {
  test.setTimeout(90_000)
  const world = await needsWorld(baton, lead)
  const n = await needs(lead.web)
  const c = n.counts
  // The one count: the counted sections' sum; FYI and You asked never in it.
  expect(c.total).toBe(c.decide + c.ratify + c.approve + c.answer + c.unblock + c.review + c.check)
  // The demo's ticket in review waits on lead, under the review_by_other
  // needsWorld ticks, as the reviewer needsWorld names (R226, R346).
  expect(c.review).toBe(1)
  expect(c.asked).toBeGreaterThan(0)

  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Dashboard', level: 1 })).toBeVisible()
  await expect(page.getByTestId('needs-count')).toHaveText(String(c.total))
  await expect(page).toHaveTitle(`(${c.total}) Dashboard · Baton`)
  const section = (name: string) => page.locator(`[data-testid="needs-section"][data-section="${name}"]`)
  // Start here's row is on its card, so its section counts one less (R464).
  const onCard = (name: string) => (n.start?.row.section === name ? 1 : 0)
  for (const [name, count] of Object.entries({ decide: c.decide, approve: c.approve, answer: c.answer, unblock: c.unblock, check: c.check })) {
    await expect(section(name)).toHaveAttribute('data-count', String(count - onCard(name)))
  }
  // Ratify is empty: a word in the quiet tail's one line, not a section (R464, d15c).
  await expect(section('ratify')).toHaveCount(0)
  await expect(page.getByTestId('needs-empty-kinds')).toContainText('Nothing to ratify')

  // Decide: the decision with looks says so; it blocks a ticket, so it is Start here's row, on its card (R464). You asked is folded, uncounted.
  const decide = section('decide')
  const start = page.getByTestId('needs-start')
  await expect(start.locator(`[data-object="${world.looks.key}"]`)).toContainText('2 links')
  // Each row names the decision's kind (needs.html).
  const kind = want(await lead.web.call('GET', `/v1/decisions/${world.looks.key}`), 200, 'decision.get').decision.kind
  await expect(start.locator(`[data-object="${world.looks.key}"]`).getByTestId('needs-row-meta')).toContainText(kind)
  await expect(decide.getByTestId('needs-asked')).toContainText('You asked')
  await expect(decide.getByTestId('needs-asked')).toContainText('not counted')
  await decide.getByTestId('needs-asked').click()
  await expect(decide.getByTestId('needs-asked-row')).toContainText('waiting on pat')
  await expect(decide.locator(`[data-testid="needs-row"][data-object="${world.asked}"]`)).toHaveCount(0)

  // Approve: the tickets, the request; a row says how long and who moved it there.
  const approve = section('approve')
  await expect(approve.locator(`[data-ticket="${world.approvals[0]}"]`)).toContainText('moved here by')
  await expect(approve.locator(`[data-ticket="${world.approvals[0]}"]`).getByTestId('needs-row-type')).toHaveText(/^Task ·\s*Awaiting approval$/)
  await expect(approve.locator(`[data-ticket="${world.approvals[0]}"]`)).not.toContainText('in Awaiting approval')
  await expect(approve.locator('[data-kind="enrolment_request"]')).toContainText('impl-4')

  // Unblock: lead's three items on one ticket are one row, with their boxes.
  const items = section('unblock').locator(`[data-kind="items"][data-ticket="${world.unblock.items}"]`)
  await expect(items).toHaveCount(1)
  await expect(items).toContainText('3 items are yours')
  // The row names its ticket's title (needs.html).
  await expect(items.getByTestId('needs-row-meta')).toContainText('Put a printed card in each gift card parcel')
  await expect(items.getByTestId('item')).toHaveCount(3)

  // Acting from a row removes it and lowers the count: impl-1's wait on lead, closed.
  const before = (await counts(lead.web)).total
  const wait = section('unblock').locator(`[data-kind="actor"][data-ticket="${world.unblock.actorWaitTicket}"]`)
  await wait.getByTestId('needs-close').click()
  await expect(wait).toHaveCount(0)
  await expect(page.getByTestId('needs-count')).toHaveText(String(before - 1))
  // A box ticked is an item done: the row says one fewer, and the count stays (one row a ticket).
  await items.getByTestId('item-box').first().click()
  await expect(items.getByTestId('item')).toHaveCount(2)
})

test('an Approve row opens the review step, which records no move until Approve, and Next follows the Dashboard', async ({ leadPage: page, lead, baton }) => {
  test.setTimeout(90_000)
  const world = await needsWorld(baton, lead)
  const first = world.approvals[0]
  const head = await headSeq(lead.web)
  await page.goto('/')
  const row = page.locator(`[data-testid="needs-row"][data-ticket="${first}"]`)
  // The row opens in place (R471): the ticket's summary and its approval call, whose Review opens the step.
  await row.getByTestId('needs-row-link').click()
  await expect(row.getByTestId('needs-open-ticket')).toHaveAttribute('data-key', first)
  await row.getByTestId('needs-open-item').getByTestId('approval-review').click()
  const sheet = page.getByTestId('review-sheet')
  await expect(sheet.getByTestId('review-approve')).toBeVisible()
  // Opening sends nothing.
  expect((await eventsAfter(lead.web, head)).filter((e) => e.type === 'ticket.transitioned')).toEqual([])

  // A ?move= link in a note opens it too, and sends nothing.
  await page.goto(`/t/${world.approvals[1]}?move=approved`)
  await expect(page.getByTestId('review-sheet').getByTestId('review-approve')).toBeVisible()
  expect((await eventsAfter(lead.web, head)).filter((e) => e.type === 'ticket.transitioned')).toEqual([])

  // Approve: the human-only move by the web session; then Next, from the Dashboard's Approve.
  await page.getByTestId('review-sheet').getByTestId('review-approve').click()
  const done = page.getByTestId('review-done')
  await expect(done).toContainText(`Approved · ${world.approvals[1]} moved to Approved.`)
  const moved = want(await lead.web.call('GET', `/v1/tickets/${world.approvals[1]}`, undefined, { full: true }), 200, 'ticket.get').ticket
  expect(moved.changed.by).toMatchObject({ handle: 'lead', credential: 'web_session' })
  const next = done.getByTestId('review-next')
  await expect(next).toContainText('Next:')
  await next.click()
  await expect(page.getByTestId('review-sheet').getByTestId('review-approve')).toBeVisible()
})

test('Decide’s Approve in a batch takes only requests and proposals; a ticket’s row there says Review and opens its review step', async ({ leadPage: page, lead, baton }) => {
  test.setTimeout(90_000)
  const world = await needsWorld(baton, lead)
  await page.goto('/decide?tab=approve')
  const ticketRow = page.locator(`[data-testid="approve-row"][data-kind="approval"][data-id="${world.approvals[0]}"]`)
  await expect(ticketRow).toContainText('Review')
  await expect(ticketRow).toContainText('in Awaiting approval')
  const toggle = page.getByTestId('approve-batch-toggle')
  await expect(toggle).toHaveText(/^Approve in a batch · 1 request$/)
  await toggle.click()
  // The batch holds the request's card alone.
  await expect(page.getByTestId('request-card')).toHaveCount(1)
  await expect(page.getByTestId('review-sheet')).toHaveCount(0)
  await page.goto('/decide?tab=approve')
  await page.locator(`[data-testid="approve-row"][data-kind="approval"][data-id="${world.approvals[0]}"]`).getByRole('link').click()
  await expect(page.getByTestId('review-sheet').getByTestId('review-approve')).toBeVisible()
  expect(want(await lead.web.call('GET', `/v1/tickets/${world.approvals[0]}`), 200, 'ticket.get').ticket.state).toBe('awaiting-approval')
})
