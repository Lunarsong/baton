// Playwright test 201 (BAT-156, option A, and BAT-158): each ticket row of a building arc's plan
// says who works on it, just left of its state: the holder's face and
// "held · 12 min" (warning-toned "not renewing" once renewals stop), the
// assignee's face when nobody holds it, with who, where and whose agent in
// its hover text and accessible name. An approval waits on whoever sent the
// ticket for approval (R406): lead sent it, so lead's row draws no who mark,
// its state says "Waits on you", the strip counts it as lead's, and the
// Stuck line and the hill say "you", never "any_human".
import type { Page } from '@playwright/test'
import { test, expect, type Lead } from './support/fixtures'
import { want, agentOn, enrolAndStart, type AgentSession, type WebClient } from './support/api'
import { move } from './support/decision'
import { assign, toApproval } from './support/needs'
import { key, setLook } from './support/ticket'

test.use({ demo: false })

/** An agent like agentOn's, with its own responsible human. */
async function agentFor(lead: WebClient, handle: string, host: string, role: string, responsible: string): Promise<AgentSession> {
  want(await lead.call('POST', '/v1/agents', { handle }), 201, 'agent.create')
  want(await lead.call('POST', '/v1/workspaces/PA/members', { handle, access: 'agent', roles: [role] }), 201, 'member.add')
  const added = want(await lead.call('POST', `/v1/agents/${handle}/connections`, { host_label: host, workspaces: ['PA'], scopes: ['read', 'write'], responsible }), 201, 'connection.add')
  return { handle, ...(await enrolAndStart(lead.baton, added.enrolment_code, host, { PA: role })) }
}

async function fromItem(lead: WebClient, arc: string, item: string, title: string): Promise<string> {
  const r = want(await lead.call('POST', '/v1/workspaces/PA/tickets', { type: 'task', title, priority: 'normal', parent: arc, fields: { from_item: item }, summary: { goal: `${title}, as the customer expects.` }, idempotency_key: key('from') }), 201, 'ticket.create from an item')
  return r.ticket.key as string
}

async function hold(agent: AgentSession, t: string, ttl: number) {
  const v = (await agent.session.call('GET', `/v1/tickets/${t}`)).body.ticket.version
  want(await agent.session.call('POST', `/v1/tickets/${t}/claim`, { expected_version: v, move_to: 'in-progress', ttl_s: ttl }), 200, 'claim into in-progress')
}

/**
 * Gift cards at checkout, Building in Now 1: PA-2 held by plan-1 (pat's
 * agent), PA-3 assigned to impl-2 (lead's agent), PA-4 held by impl-2,
 * PA-5 awaiting approval, sent there by lead, so it waits on lead.
 */
async function world(lead: Lead) {
  const web = lead.web
  want(await web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create')
  want(await web.call('POST', '/v1/people', { handle: 'pat' }), 201, 'person.create')
  want(await web.call('POST', '/v1/workspaces/PA/members', { handle: 'pat', access: 'member', roles: [] }), 201, 'member.add pat')
  const plan = await agentFor(web, 'plan-1', 'box-a', 'coordinator', 'pat')
  const impl = await agentOn(web, 'PA', 'impl-2', 'box-b', 'implementer')
  const arc = want(await web.call('POST', '/v1/workspaces/PA/tickets', { type: 'arc', title: 'Gift cards at checkout', priority: 'normal', idempotency_key: key('arc') }), 201, 'arc').ticket.key as string
  want(await move(web, arc, 'to-shape'), 200, 'shape this')
  const v = (await plan.session.call('GET', `/v1/tickets/${arc}`)).body.ticket.version
  want(await plan.session.call('POST', `/v1/tickets/${arc}/claim`, { expected_version: v, move_to: 'shaping' }), 200, 'claim and shape')
  const steps: [string, string][] = [
    ['Enter a gift card at checkout', 'A valid gift card lowers the total before payment, and a spent one says so.'],
    ['Gift card balance on the account page', 'A customer sees the card’s balance and its last five uses.'],
    ['Receipts list the gift card', 'The receipt names the card’s last four digits and the amount taken from it.'],
    ['Refunds go back to the gift card', 'A refunded order puts the amount back on the card it came from.'],
  ]
  for (const [text, done_when] of steps) want(await plan.session.call('POST', `/v1/tickets/${arc}/items`, { text, done_when, idempotency_key: key('item') }), 201, 'item.add')
  want(await move(plan.session, arc, 'plan-review'), 200, 'submit plan')
  want(await plan.session.call('POST', `/v1/tickets/${arc}/claim/release`, { idempotency_key: key('release') }), 200, 'release after the plan')
  want(await move(web, arc, 'building', { place: 'now:1' }), 200, 'approve plan into Now 1')
  const items = want(await web.call('GET', `/v1/tickets/${arc}/items`, undefined, { state: 'all' }), 200, 'item.list').items as { id: string }[]
  const t1a = await fromItem(web, arc, items[0]!.id, 'Gift card field on the payment step')
  const t1b = await fromItem(web, arc, items[0]!.id, 'Spent and expired cards say why')
  const t2 = await fromItem(web, arc, items[1]!.id, 'Balance and last five uses on the account page')
  const t3 = await fromItem(web, arc, items[2]!.id, 'Gift card line on the receipt')
  for (const t of [t1a, t1b, t2]) want(await move(web, t, 'ready'), 200, 'to ready')
  await hold(plan, t1a, 720)
  await assign(web, t1b, ['impl-2'])
  await hold(impl, t2, 150)
  await toApproval(web, t3)
  await web.call('POST', `/v1/tickets/${t3}/claim/release`, { idempotency_key: key('release') })
  return { arc, t1a, t1b, t2, t3 }
}

/**
 * The server marks a lease "not renewing" two thirds into a lease with no
 * renewal (40 s at the shortest); the board reply is given that mark for
 * one card, as the server would send it, so the row's warning shows now.
 */
async function notRenewing(page: Page, k: string) {
  await page.route('**/v1/workspaces/PA/board*', async (route) => {
    const r = await route.fetch()
    const body = await r.json()
    for (const col of body.columns ?? []) for (const c of col.cards ?? []) if (c.key === k && c.holder) c.holder.not_renewing = true
    await route.fulfill({ response: r, json: body })
  })
}

test('a building arc’s ticket rows say who holds each and for how long, who it is assigned to, and whom an approval waits on, in words @webkit', async ({ lead, leadPage: page }, info) => {
  const w = await world(lead)
  await setLook(lead, { palette: 'graphite', theme: 'dark' })
  await notRenewing(page, w.t2)
  await page.goto(`/t/${w.arc}`)
  const plan = page.getByTestId('arc-plan')
  const row = (k: string) => plan.locator(`[data-testid="arc-child"][data-key="${k}"]`)
  await expect(plan.getByTestId('arc-child')).toHaveCount(4)

  // Held: the face and "held · 12 min"; who, where and whose agent in its hover text and name.
  const held = row(w.t1a).getByRole('img', { name: /^Held by plan-1 on box-a, pat’s agent; lease \d+ min left$/ })
  await expect(held).toContainText(/held · \d+ min$/)
  await expect(held).toHaveAttribute('title', /^Held by plan-1 on box-a, pat’s agent; lease \d+ min left$/)
  await expect(row(w.t1a)).toContainText('In progress')
  // Renewals stopped: the warning's tone, and "not renewing" in words.
  const low = row(w.t2).getByRole('img', { name: /^Held by impl-2 on box-b, lead’s agent; lease \d+ min left; renewals have stopped$/ })
  await expect(low).toContainText(/held · \d+ min · not renewing$/)
  await expect(low.locator('[data-low]')).toHaveCount(1)
  // Nobody holds it: the assignee.
  await expect(row(w.t1b).getByRole('img', { name: 'Assigned to impl-2, lead’s agent; nobody holds it' })).toBeVisible()
  // The approval: lead sent it, so it waits on lead (R406). A wait that is the
  // viewer's own draws no who mark; the state says it is theirs, and the strip
  // counts it as theirs, not for anyone here (BAT-158).
  await expect(plan.getByTestId('arc-row-who')).toHaveCount(3)
  await expect(row(w.t3).getByTestId('arc-row-who')).toHaveCount(0)
  await expect(row(w.t3).getByTestId('arc-child-waits')).toHaveText('Waits on you')
  await expect(row(w.t3)).not.toContainText('any person')
  await expect(page.getByTestId('arc-owed')).toHaveText('1 waits on you')
  await expect(page.getByTestId('arc-owed-anyone')).toHaveCount(0)
  await expect(page.getByTestId('arc-stuck')).toContainText(`${w.t3} waits on you`)
  await expect(page.getByTestId('arc-hill-reason')).toHaveText(`${w.t3} waits on you, so part of item 3 is still being worked out.`)
  await expect(page.locator('main')).not.toContainText('any_human')

  // The mark sits above the row's link, so its hover text shows; on a touch
  // screen, which has no hover, a press on it opens the row's ticket. At
  // 1280 it is beside the title, on a phone under it.
  await held.scrollIntoViewIfNeeded()
  await expect.poll(() => held.evaluate((el) => { const r = el.getBoundingClientRect(); const top = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2); return !top ? 'none' : el.contains(top) ? 'mark' : top.closest('a') && top.closest('li') === el.closest('li') ? 'its link' : top.tagName })).toBe(info.project.name === 'phone' ? 'its link' : 'mark')
  const mark = (await held.boundingBox())!
  const title = (await row(w.t1a).getByRole('link').boundingBox())!
  if (info.project.name === 'phone') expect(mark.y).toBeGreaterThanOrEqual(title.y + title.height - 2)
  else expect(mark.x).toBeGreaterThan(title.x + title.width)

  const shots = process.env.ARC_WHO_SHOTS
  if (shots) {
    await page.mouse.move(2, 2)
    await plan.screenshot({ path: `${shots}/${info.project.name}-built.png` })
  }
})
