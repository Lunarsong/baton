// Playwright test 198 (hotfix batch 29, BAT-154): what a person's reading
// and approving costs in requests, since every request counts against their
// credential's request limit. A world like a reviewer's day: five tickets
// awaiting approval, each with an agent's approval note of nine pictures,
// and two of them with a decision whose three options carry three pictures
// each. One view of such a ticket, one live event while it is open, and
// opening, approving and leaving the five in a row (Next) are each counted
// by operation, as the server counts them; no picture is read one by one.
import { agentOn, want, type AgentSession, type WebClient } from './support/api'
import { raise } from './support/decision'
import type { Page } from '@playwright/test'
import { expect, test } from './support/fixtures'
import { demoDone, goalTicket, toApproval } from './support/needs'
import { attach, ready } from './support/pictures'
import { countRequests, type Counts } from './support/requests'
import { append } from './support/ticket'

const FILES = ['a-desktop.png', 'a-phone.png', 'b-desktop.png', 'b-phone.png', 'look.png', 'receipt-after.png', 'receipt-before.png', 'receipt-copy.png', 'elsewhere.png']

/**
 * Budgets, in requests besides the thumbnails' first loads (the browser
 * keeps each thumbnail once read): one view, one live event, and the five
 * tickets in a row. Measured on desktop and a phone: 15 and 15, 4 and 4,
 * 112 and 112. One live event has room for the bar's 15 s read of the Dashboard's
 * count, which a slow run's event can catch; its stream reads once.
 */
const VIEW_MAX = 15
const EVENT_MAX = 5
const EVENT_ENTRY_LIST_MAX = 1
const FIVE_MAX = 116

/**
 * What R375 leaves, by operation: the activity's counts come with the
 * ticket's read, so a view or a live event reads entry.list for the stream
 * only; what the live feed keeps fresh (the config, the templates, the
 * notifications) is read once in the five, and the members at most twice
 * (measured 2); and an approval's own event reads nothing its write already
 * read again, so each ticket's read is its prefetch and its move's (measured
 * 10). In the five, the bar's count is read only after a write or an event
 * that changes it, and the Dashboard's sections where the review's Next reads
 * them (measured 17); the ticket's feed is one long-poll, live as of the
 * history's read (event.read measured 15); the open questions are read
 * again only on an event that may change them, and the approver's own lines of
 * the last day once a ticket, as its step opens (entry.list measured 20); the
 * decision queue once a page and on a decision's event (measured 6); and the
 * Similar section's ranking once a ticket, since an approval changes none of
 * what it reads (ticket.similar measured 5); and the Dashboard's Your tickets
 * count, read again after each approval moves a ticket (ticket.list measured 4).
 */
const ENTRY_LIST_MAX = 2
const ONCE = ['config.get', 'template.list', 'notification.list']
const MEMBERS_FIVE_MAX = 2
const TICKET_GET_FIVE_MAX = 12
const NEEDS_GET_FIVE_MAX = 19
const EVENT_READ_FIVE_MAX = 16
const ENTRY_LIST_FIVE_MAX = 21
const DECISION_LIST_FIVE_MAX = 7
const SIMILAR_FIVE_MAX = 5
const TICKET_LIST_FIVE_MAX = 5

/** A picture's load: a thumbnail's or a content's address. */
const PICTURE = /\/attachments\/at_[^/]+\/(thumbnail|content)(\?|$)/

/** A count's requests besides the thumbnails' and the contents' loads. */
const besidesPictures = (c: { total: number; by: Counts }) => c.total - (c.by['attachment.thumbnail'] ?? 0) - (c.by['attachment.content'] ?? 0)

async function pictures(impl: AgentSession, lead: WebClient, ticket: string, n: number): Promise<string[]> {
  const ids = await Promise.all(Array.from({ length: n }, (_, i) => attach(impl.session, ticket, FILES[i % FILES.length], `shot-${i + 1}.png`)))
  await Promise.all(ids.map((id) => ready(lead, ticket, id)))
  return ids
}

/** A ticket awaiting approval with an agent's note of nine pictures and, when asked, a decision of three options of three pictures. */
async function pictureTicket(impl: AgentSession, lead: WebClient, n: number, decision: boolean): Promise<string> {
  const t = await goalTicket(lead, `Pictures ${n}: the checkout's gift card field`)
  const ids = await pictures(impl, lead, t, 9)
  await append(impl.session, t, { type: 'note', body: `Ready for approval: the field on every screen.\n\n${ids.map((id, i) => `![Screen ${i + 1}](attachment:${id})`).join('\n\n')}` })
  if (decision) {
    const d = await pictures(impl, lead, t, 9)
    const ref = (i: number) => ({ image: `attachment:${d[i]}`, caption: `View ${(i % 3) + 1}` })
    await raise(impl.session, {
      question: `Where should ticket ${n}'s field go?`,
      addressee: 'lead',
      about: [t],
      options: ['A', 'B', 'C'].map((key, o) => ({ key, label: `Place ${key}`, explanation: `The field in place ${key}.`, images: [ref(o * 3), ref(o * 3 + 1), ref(o * 3 + 2)] })),
    })
  }
  await toApproval(lead, t)
  return t
}

function line(what: string, c: { total: number; by: Counts }): string {
  const l = `${what}: ${c.total} requests, ${besidesPictures(c)} besides pictures: ${Object.entries(c.by).map(([op, n]) => `${op} ${n}`).join(', ')}`
  console.log(l)
  return l
}

/** Goes to path inside the app, as its own links do. */
async function goInApp(page: Page, path: string) {
  await page.evaluate((to) => {
    history.pushState({}, '', to)
    dispatchEvent(new PopStateEvent('popstate'))
  }, path)
}

test('a picture-heavy ticket costs a handful of requests to view, few per live event, and five approved in a row stay well under the limit', async ({ leadPage: page, lead }, info) => {
  test.setTimeout(300_000)
  await demoDone(lead.web)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'attach'])
  const tickets: string[] = []
  for (let n = 1; n <= 5; n++) tickets.push(await pictureTicket(impl, lead.web, n, n === 1 || n === 3))
  const counter = await countRequests(page)
  const report: string[] = []

  // One view of the first ticket, the app already open.
  await page.goto('/')
  await counter.settle()
  let mark = counter.sent.length
  await goInApp(page, `/t/${tickets[0]}`)
  await expect(page.locator('img[src*="/thumbnail"]').first()).toBeVisible({ timeout: 15_000 })
  await counter.settle(2500)
  const view = counter.since(mark)
  report.push(line('one view', view))

  // One live event while it is open: the agent's note.
  mark = counter.sent.length
  await append(impl.session, tickets[0], { type: 'note', body: 'One more check passed.' })
  await expect(page.getByText('One more check passed.').or(page.getByText(/new entr/)).first()).toBeVisible({ timeout: 15_000 })
  await counter.settle(2500)
  const event = counter.since(mark)
  report.push(line('one live event', event))

  // Opening, approving and leaving the five in a row, as from the Dashboard.
  mark = counter.sent.length
  await page.goto(`/t/${tickets[0]}?review&from=needs`)
  const sheet = page.getByTestId('review-sheet')
  for (let i = 0; i < 5; i++) {
    await expect(page.locator('img[src*="/thumbnail"]').first()).toBeVisible({ timeout: 15_000 })
    await sheet.getByTestId('review-approve').click()
    await expect(sheet.getByTestId('review-done')).toContainText('Approved', { timeout: 15_000 })
    if (i < 4) await sheet.getByTestId('review-next').click()
  }
  await goInApp(page, '/')
  await expect(page.getByTestId('review-sheet')).toHaveCount(0)
  await counter.settle(2500)
  const five = counter.since(mark)
  report.push(line('five approved in a row', five))
  if (process.env.BATON_REQUEST_ORDER) console.log(`five in order: ${counter.sent.slice(mark).filter(Boolean).join(' ')}`)
  if (process.env.BATON_REQUEST_ORDER === 'paths') console.log(`five's paths:\n${counter.paths.slice(mark).filter((p) => p && !PICTURE.test(p)).join('\n')}`)
  for (const t of tickets) expect(want(await lead.web.call('GET', `/v1/tickets/${t}`), 200, 'ticket.get').ticket.state).toBe('approved')

  await info.attach('request counts', { body: report.join('\n'), contentType: 'text/plain' })
  for (const c of [view, event, five]) expect.soft(c.by['attachment.get'] ?? 0, 'no picture read one by one').toBe(0)
  // The approval call draws from the ticket's read, which carries the open
  // approval's shares and leanings (R406 part 4).
  for (const c of [view, event, five]) expect.soft(c.by['wait.get'] ?? 0, 'no approval read whole').toBe(0)
  // The claim's read, snapshot.get, once a view: each part that shows it
  // trusts a read just made.
  expect.soft(view.by['snapshot.get'] ?? 0, 'snapshot.get in one view').toBeLessThanOrEqual(1)
  expect.soft(view.by['entry.list'] ?? 0, 'entry.list in one view').toBeLessThanOrEqual(ENTRY_LIST_MAX)
  expect.soft(event.by['entry.list'] ?? 0, 'entry.list for one live event').toBeLessThanOrEqual(EVENT_ENTRY_LIST_MAX)
  for (const op of ONCE) expect.soft(five.by[op] ?? 0, `${op} in five in a row`).toBeLessThanOrEqual(1)
  expect.soft(five.by['member.list'] ?? 0, 'member.list in five in a row').toBeLessThanOrEqual(MEMBERS_FIVE_MAX)
  expect.soft(five.by['ticket.list'] ?? 0, 'ticket.list in five in a row').toBeLessThanOrEqual(TICKET_LIST_FIVE_MAX)
  expect.soft(five.by['ticket.get'] ?? 0, 'ticket.get in five in a row').toBeLessThanOrEqual(TICKET_GET_FIVE_MAX)
  expect.soft(five.by['needs.get'] ?? 0, 'needs.get in five in a row').toBeLessThanOrEqual(NEEDS_GET_FIVE_MAX)
  expect.soft(five.by['event.read'] ?? 0, 'event.read in five in a row').toBeLessThanOrEqual(EVENT_READ_FIVE_MAX)
  expect.soft(five.by['entry.list'] ?? 0, 'entry.list in five in a row').toBeLessThanOrEqual(ENTRY_LIST_FIVE_MAX)
  expect.soft(five.by['decision.list'] ?? 0, 'decision.list in five in a row').toBeLessThanOrEqual(DECISION_LIST_FIVE_MAX)
  expect.soft(five.by['ticket.similar'] ?? 0, 'ticket.similar in five in a row').toBeLessThanOrEqual(SIMILAR_FIVE_MAX)
  // Every picture is addressed at its hash, which the server lets the
  // browser keep, so none reaches the server twice.
  const loads = counter.paths.filter((p) => PICTURE.test(p))
  expect.soft(loads.filter((p) => !/[?&]v=[0-9a-f]{12}/.test(p)), 'pictures addressed without their hash').toEqual([])
  expect.soft(loads.filter((p, i) => loads.indexOf(p) !== i), 'pictures loaded again').toEqual([])
  expect.soft(besidesPictures(view), 'one view').toBeLessThanOrEqual(VIEW_MAX)
  expect.soft(besidesPictures(event), 'one live event').toBeLessThanOrEqual(EVENT_MAX)
  expect.soft(besidesPictures(five), 'five in a row').toBeLessThanOrEqual(FIVE_MAX)
})
