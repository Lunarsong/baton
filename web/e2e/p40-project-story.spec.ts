// Playwright test p40 (BAT-82): a project's Activity tells what happened to it. Its moves stand between the entries, by
// time: planned, sent back with the reason, approved, paused, its tickets opened and finished. A line near the top says
// what is new since its reader looked, and leads to where that begins. On one invented project over nine days, which rae
// looked at on the fifth, and on one nobody wrote on. BATON_SCREENS=DIR also takes its pictures, with the story's own days.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { agentOn, humanOn, want, type WebClient } from './support/api'
import { changeFocus, child, newArc } from './support/arcs'
import { claimMove, move } from './support/decision'
import { expect, test } from './support/fixtures'
import { moveTo, toApproval } from './support/needs'
import { append, editSummary, key } from './support/ticket'

/** A person's look at a project, as its page notes it. */
async function looks(who: WebClient, arc: string) {
  const { read_seq } = want(await who.call('GET', `/v1/tickets/${arc}`), 200, 'look')
  want(await who.call('POST', '/v1/read-markers', { scope: 'ticket', workspace: 'PA', ticket: arc, seq: read_seq }), 200, 'read_marker.set')
}

/** Both projects as they went, and told: the story's own time for each time the server wrote. */
async function story(L: WebClient) {
  const rae = await humanOn(L, 'PA', 'rae', 'member', [], 'Rae Lind')
  const plan = await agentOn(L, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'arcs_propose'])
  const impl1 = await agentOn(L, 'PA', 'impl-1', 'box-a', 'implementer')
  const impl2 = await agentOn(L, 'PA', 'impl-2', 'box-b', 'implementer')

  // The story's clock: what the server wrote from each mark on reads as the mark's day and time.
  const marks: { real: number; story: number }[] = []
  const at = async (daysAgo: number, hhmm: string) => {
    await new Promise((r) => setTimeout(r, 15))
    const d = new Date()
    const [h, m] = hhmm.split(':').map(Number)
    d.setDate(d.getDate() - daysAgo)
    d.setHours(h!, m!, 0, 0)
    marks.push({ real: Date.now(), story: d.getTime() })
    await new Promise((r) => setTimeout(r, 15))
  }
  const told = (t: number) => {
    let b = marks[0]!
    for (const m of marks) if (m.real <= t) b = m
    return b.story + (t - b.real)
  }

  await at(9, '09:40')
  const arc = await newArc(L, 'Gift cards at checkout', { summary: { goal: 'A shopper pays all or part of an order with a gift card, and sees what is left on it.' } })
  await at(9, '10:05')
  want(await move(L, arc, 'to-shape'), 200, 'shape this')
  await at(9, '10:20')
  want(await claimMove(plan.session, arc, 'shaping'), 200, 'claim and shape')
  await at(8, '11:30')
  const step = async (text: string, done_when: string) => want(await plan.session.call('POST', `/v1/tickets/${arc}/items`, { text, done_when, idempotency_key: key('item') }), 201, 'item.add')
  await step('Take a gift card on the payment step', 'A valid card lowers what is left to pay.')
  await step('Pay part by gift card, part by bank card', 'Both amounts add up to the total, to the cent.')
  await step('Show the balance left on the card', 'The balance shows after payment and in the order.')
  await step('Name the gift card on the receipt', 'The receipt lists the card’s last four digits.')
  const release = async () => want(await plan.session.call('POST', `/v1/tickets/${arc}/claim/release`, { idempotency_key: key('release') }), 200, 'claim.release')
  await at(8, '11:45')
  want(await move(plan.session, arc, 'plan-review'), 200, 'send the plan')
  await release()
  await at(8, '16:10')
  want(await move(L, arc, 'shaping', { reason: 'Refunds are missing. Where does the money go when an order paid by gift card is cancelled?' }), 200, 'send back')
  await at(7, '09:15')
  want(await plan.session.call('POST', `/v1/tickets/${arc}/claim`, { idempotency_key: key('take') }), 200, 'claim again')
  await step('Refund a cancelled order to the gift card', 'The refund is on the card it came from within a minute.')
  await at(7, '09:50')
  want(await move(plan.session, arc, 'plan-review'), 200, 'send the plan again')
  await release()
  await at(7, '14:20')
  want(await move(L, arc, 'building', { place: 'now:1' }), 200, 'approve into Now')
  want(await L.call('POST', `/v1/tickets/${arc}/items/tickets`, { idempotency_key: key('make') }), 200, 'item.make_tickets')
  await at(6, '15:30')
  await append(impl1.session, arc, { type: 'note', body: 'The payment step takes a gift card now, behind a switch. Totals come from the server, so a card can never pay more than the order costs.' })
  await at(5, '11:10')
  const q = await append(impl2.session, arc, { type: 'question', body: 'The bank’s test cards refuse a part payment. Do we wait for new ones, or ship whole payments first?', fields: { addressee: 'lead' } })
  await at(5, '13:00')
  await looks(rae, arc)
  await at(5, '16:45')
  await append(L, arc, { type: 'answer', body: 'Wait for them. Paying part by gift card is what people ask for, and the bank says two days.', fields: { target: q } })
  await at(5, '17:00')
  await changeFocus(L, () => ({ now: [], next: [], paused: [{ arc }] }))
  await at(3, '09:30')
  await changeFocus(L, () => ({ now: [{ arc, at_least: 0 }], next: [], paused: [] }))
  await at(3, '10:15')
  await child(plan.session, arc, 'Gift card terms on the help page')
  await child(plan.session, arc, 'Say why a gift card is refused')
  const kids = want(await L.call('GET', '/v1/workspaces/PA/tickets', undefined, { parent: arc }), 200, 'ticket.list').tickets as { key: string; title: string }[]
  const kid = (words: string) => kids.find((k) => k.title.startsWith(words))!.key
  const close = async (t: string) => {
    await editSummary(L, t, { goal: 'As the step says.' })
    await toApproval(L, t)
    await moveTo(L, t, 'approved')
    await moveTo(L, t, 'done', { fields: { merged_revision: 'a1b2c3d4' } })
  }
  await at(2, '14:00')
  await close(kid('Take a gift card'))
  await at(1, '11:20')
  await close(kid('Pay part'))
  await at(0, '09:10')
  const newest = await append(impl1.session, arc, { type: 'note', body: 'Part payment works with the bank’s new test cards. Refunds are next: they need the order’s payment record, which the last ticket added.' })
  // A second project, planned, approved and paused, on which nobody wrote.
  await at(6, '10:00')
  const quiet = await newArc(L, 'Gift cards by post', { summary: { goal: 'A shopper orders a printed gift card and it arrives in two days.' } })
  want(await move(L, quiet, 'to-shape'), 200, 'shape this')
  want(await claimMove(plan.session, quiet, 'shaping'), 200, 'claim and shape')
  await at(5, '15:00')
  for (const text of ['Order a printed card', 'Print and post it', 'Say when it arrives']) want(await plan.session.call('POST', `/v1/tickets/${quiet}/items`, { text, idempotency_key: key('item') }), 201, 'item.add')
  want(await move(plan.session, quiet, 'plan-review'), 200, 'send the plan')
  want(await plan.session.call('POST', `/v1/tickets/${quiet}/claim/release`, { idempotency_key: key('release') }), 200, 'claim.release')
  await at(4, '09:20')
  want(await move(L, quiet, 'building', { place: 'next' }), 200, 'approve into Next')
  want(await L.call('POST', `/v1/tickets/${quiet}/items/tickets`, { idempotency_key: key('make') }), 200, 'item.make_tickets')
  await at(3, '11:00')
  const steps = want(await L.call('GET', `/v1/tickets/${quiet}/items`, undefined, { state: 'all' }), 200, 'item.list').items as { id: string; text: string; version: number }[]
  const last = steps.find((x) => x.text === 'Say when it arrives')!
  want(await L.call('PATCH', `/v1/tickets/${quiet}/items/${last.id}`, { expected_version: last.version, state: 'dropped', reason: 'The post office sends its own message.', idempotency_key: key('drop') }), 200, 'drop a step')
  await at(2, '16:40')
  await changeFocus(L, (b) => ({ ...b, next: [], paused: [{ arc: quiet }] }))
  await new Promise((r) => setTimeout(r, 15))
  marks.push({ real: Date.now(), story: Date.now() })
  return { arc, quiet, newest, rae, told, from: marks[0]!.real }
}

const rows = (page: Page) => page.getByTestId('stream-move')
const lines = async (page: Page) => (await rows(page).locator('p > span').allTextContents()).map((x) => x.replace(/PA-\d+/g, 'PA-n'))
const TOLD = [
  'lead added the project',
  'lead asked for a plan',
  'plan-1 sent the plan for approval: 4 steps',
  'lead sent the plan back: “Refunds are missing. Where does the money go when an order paid by gift card is cancelled?”',
  'plan-1 sent the plan again, with 1 step more',
  'lead approved the plan, put it in Now and opened its first 5 tickets',
  'lead paused the project',
  'lead brought the project back into Now',
  'plan-1 opened 2 tickets: PA-n and PA-n',
  'PA-n is finished: Take a gift card on the payment step',
  'PA-n is finished: Pay part by gift card, part by bank card',
]

test('a project’s Activity tells its moves between the notes, live, and asks for nothing more than before @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(300_000)
  const { arc, quiet } = await story(lead.web)
  const asked: string[] = []
  page.on('request', (r) => {
    const u = new URL(r.url())
    if (u.pathname.endsWith('/events') && u.searchParams.get('ticket') === arc && !Number(u.searchParams.get('wait'))) asked.push('history')
    if (u.pathname.endsWith('/tickets') && u.searchParams.get('parent') === arc && u.searchParams.get('with') === 'child') asked.push('tickets')
  })
  await page.goto(`/t/${arc}`)
  await expect(rows(page)).toHaveCount(TOLD.length)
  expect(await lines(page)).toEqual(TOLD)
  expect(asked.sort()).toEqual(['history', 'tickets'])
  // The notes stay where they were, and the count is theirs.
  const drawn = await page.locator('[data-testid="stream"] ol > li').evaluateAll((xs) => xs.map((x) => (x.querySelector('[data-testid="stream-move"]') ? 'move' : x.querySelector('[data-testid="entry"]') ? 'entry' : '')).filter(Boolean))
  expect(drawn.join(' ')).toBe('move move move move move move entry entry entry move move move move move entry')
  await expect(page.getByTestId('stream-head')).toContainText('4 entries')
  // The history at the foot lists the project's own changes alone.
  await expect(page.getByTestId('history')).not.toContainText('focus')

  for (const colorScheme of ['light', 'dark'] as const) {
    await page.emulateMedia({ colorScheme })
    expect((await new AxeBuilder({ page }).include('[data-testid="stream"]').analyze()).violations).toEqual([])
  }
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)

  // j and k reach the moves as they reach the entries.
  if (test.info().project.name !== 'phone') {
    await page.keyboard.press('j')
    await expect(rows(page).first()).toBeFocused()
    await page.keyboard.press('j')
    await expect(rows(page).nth(1)).toBeFocused()
    await page.keyboard.press('k')
    await expect(rows(page).first()).toBeFocused()
  }

  // A pause comes in by itself.
  await changeFocus(lead.web, (b) => ({ ...b, now: [], paused: [...(b.paused ?? []), { arc }] }))
  await expect(rows(page)).toHaveCount(TOLD.length + 1)
  await expect(rows(page).last()).toContainText('lead paused the project')

  // Under a filter only entries stand.
  await page.getByTestId('stream').getByRole('radio', { name: /^Notes/ }).click()
  await expect(rows(page)).toHaveCount(0)

  // Nobody wrote on this one: its moves are its Activity. A long reason is cut, and opens in place.
  const why = 'The post office stops printing cards for others in March, so nothing we order now would come in time. Both printers we asked want a year’s order in advance. Gift cards by mail stay.'
  want(await move(lead.web, quiet, 'dropped', { reason: why }), 200, 'drop the project')
  await page.goto(`/t/${quiet}`)
  await expect(rows(page).last()).toContainText('lead dropped the project: “The post office stops')
  await expect(page.getByTestId('stream-empty')).toHaveCount(0)
  await expect(page.getByTestId('stream')).toContainText('lead dropped a step: Say when it arrives: “The post office sends its own message.”')
  await expect(rows(page).last()).not.toContainText('Gift cards by mail stay.')
  await rows(page).last().getByRole('button', { name: 'Show all' }).click()
  await expect(rows(page).last()).toContainText('Gift cards by mail stay.”')
})

test('a line near the top says what is new since its reader looked, once, and Show goes to where it begins @webkit', async ({ page, baton, lead }) => {
  test.setTimeout(300_000)
  const { arc, quiet, rae } = await story(lead.web)
  await page.context().addCookies([rae.browserCookie(baton.url)])
  const line = page.getByTestId('arc-news')
  const mark = page.getByTestId('stream-new')
  const NEW = /^Since you looked at \d\d:\d\d Paused by lead, and back since \d\d:\d\d · 2 tickets finished · 2 tickets opened · 1 question answered · 1 new note Show$/
  const reads = async () => (await line.innerText()).replace(/\s+/g, ' ').replace(/ ?· ?/g, ' · ').trim()
  const beside = () =>
    page.locator('[data-testid="stream"] ol > li').evaluateAll((xs) => {
      const i = xs.findIndex((x) => x.querySelector('[data-testid="stream-new"]'))
      return [xs[i - 1], xs[i + 1]].map((x) => x?.textContent ?? '')
    })
  // The look is not noted yet, so that each load is the same visit.
  await page.route('**/v1/read-markers', (route) => route.fulfill({ status: 200, json: { scope: 'ticket', moved: false } }))
  const asked: string[] = []
  page.on('request', (r) => {
    const u = new URL(r.url())
    if (u.pathname.endsWith('/events') && u.searchParams.get('ticket') === arc && !Number(u.searchParams.get('wait'))) asked.push('history')
    if (u.pathname.endsWith('/tickets') && u.searchParams.get('parent') === arc && u.searchParams.get('with') === 'child') asked.push('tickets')
    if (u.pathname.endsWith(`/tickets/${arc}/entries`) && u.searchParams.get('replies')) asked.push('entries')
  })
  const load = async (width: number) => {
    await page.setViewportSize({ width, height: 844 })
    await page.goto(`/t/${arc}`)
    await expect(line).toBeVisible()
    expect(await reads()).toMatch(NEW)
    await expect(page.getByText('5 changed since you looked')).toBeVisible()
    await expect(mark).toHaveText('New since you looked')
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  }
  const widths = test.info().project.name === 'phone' ? [390] : [390, 1280]
  for (const width of widths) {
    asked.length = 0
    await load(width)
    expect(asked.sort()).toEqual(['entries', 'history', 'tickets'])
    for (const colorScheme of ['light', 'dark'] as const) {
      await page.emulateMedia({ colorScheme })
      for (const part of ['arc-news', 'stream']) expect((await new AxeBuilder({ page }).include(`[data-testid="${part}"]`).analyze()).violations).toEqual([])
    }
    // On a phone Show stands beside the line's first words, with the rest below both.
    const [head, words, show] = await Promise.all([line.locator('b'), line.locator('b + span'), line.getByRole('button')].map(async (x) => (await x.boundingBox())!))
    expect(Math.abs(head!.y + head!.height / 2 - (show!.y + show!.height / 2))).toBeLessThan(6)
    if (width === 390) expect(words!.y).toBeGreaterThanOrEqual(show!.y + show!.height - 1)
  }

  // Show, with the keyboard: the focus is on the mark, clear of the app bar, and goes on from there.
  await line.getByRole('button', { name: 'Show what is new' }).focus()
  await page.keyboard.press('Enter')
  await expect(mark).toBeFocused()
  await expect(mark).toBeInViewport({ ratio: 1 })
  const bar = (await page.locator('header').first().boundingBox())!
  expect((await mark.boundingBox())!.y).toBeGreaterThanOrEqual(bar.y + bar.height)
  const [above, below] = await beside()
  expect(above).toContain('The bank’s test cards refuse a part payment.')
  expect(below).toContain('Wait for them.')
  if (test.info().project.name !== 'phone') {
    await page.keyboard.press('j')
    await expect(page.locator('[data-item]:focus')).toContainText('Wait for them.')
  }

  // What comes while the page is open is in Activity: the line and the mark stay as they are.
  await changeFocus(lead.web, (b) => ({ ...b, now: [], paused: [...(b.paused ?? []), { arc }] }))
  await expect(rows(page).last()).toContainText('lead paused the project')
  expect(await reads()).toMatch(NEW)
  expect(await beside()).toEqual([above, below])
  // Under a filter there is no mark: Show clears it.
  await page.getByTestId('stream').getByRole('radio', { name: /^Notes/ }).click()
  await expect(mark).toHaveCount(0)
  await line.getByRole('button').click()
  await expect(mark).toBeFocused()
  await expect(page.getByTestId('stream').getByRole('radio', { name: /^All/ })).toBeChecked()

  // It is there for one visit. What the reader does themselves is not news, and a first visit has none.
  await page.unroute('**/v1/read-markers')
  const noted = page.waitForResponse('**/v1/read-markers')
  await page.goto(`/t/${arc}`)
  await expect(line).toContainText('Paused by lead · 2 tickets finished')
  await noted
  await append(rae, arc, { type: 'note', body: 'I will ask the bank about the cards.' })
  for (const t of [arc, quiet]) {
    await page.goto(`/t/${t}`)
    await expect(rows(page).last()).toBeVisible()
    await page.waitForTimeout(500)
    await expect(line).toHaveCount(0)
    await expect(mark).toHaveCount(0)
  }
})

test('Show reads older entries up to where the new part begins, and the line counts at least those it knows @webkit', async ({ page, baton, lead }) => {
  test.setTimeout(120_000)
  const rae = await humanOn(lead.web, 'PA', 'rae', 'member', [], 'Rae Lind')
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const arc = await newArc(lead.web, 'Gift cards by mail', { summary: { goal: 'A shopper sends a gift card by mail.' } })
  await append(impl.session, arc, { type: 'note', body: 'Read before.' })
  await looks(rae, arc)
  // The reader's own is not new to them: the mark stands below it.
  await append(rae, arc, { type: 'note', body: 'Mine, after I looked.' })
  // More than the page reads at first.
  for (let i = 1; i <= 25; i++) await append(impl.session, arc, { type: 'note', body: `Week ${i} of the test.` })
  await page.context().addCookies([rae.browserCookie(baton.url)])
  await page.goto(`/t/${arc}`)
  await expect(page.getByTestId('arc-news')).toContainText('At least 20 new entries')
  await expect(page.getByTestId('stream')).not.toContainText('Week 5 of the test.')
  await page.getByTestId('arc-news').getByRole('button').click()
  const mark = page.getByTestId('stream-new')
  await expect(mark).toBeFocused()
  await expect(mark).toBeInViewport({ ratio: 1 })
  const around = page.locator('[data-testid="stream"] ol > li').filter({ has: mark })
  await expect(around.locator('xpath=preceding-sibling::li[1]')).toContainText('Mine, after I looked.')
  await expect(around.locator('xpath=following-sibling::li[1]')).toContainText('Week 1 of the test.')
  await expect(page.getByTestId('arc-news')).toContainText('At least 20 new entries')
})

test('a link to an entry of a project stays on it when the moves and what is new come in above it later @webkit', async ({ page, baton, lead }) => {
  test.setTimeout(120_000)
  const { arc, newest, rae } = await story(lead.web)
  await page.context().addCookies([rae.browserCookie(baton.url)])
  // A long history is read after the entries are drawn: hold it back.
  let go = () => {}
  const held = new Promise<void>((ok) => (go = ok))
  await page.route('**/events?**', async (route) => {
    const u = new URL(route.request().url())
    if (u.searchParams.get('ticket') === arc && !Number(u.searchParams.get('wait'))) await held
    await route.continue().catch(() => undefined)
  })
  await page.goto(`/t/${arc}#entry-${newest}`)
  const note = page.locator(`[data-item="${newest}"]`)
  await expect(note).toBeInViewport({ ratio: 0.9 })
  expect(await rows(page).count()).toBe(0)
  const before = (await note.boundingBox())!.y
  go()
  await expect(rows(page)).toHaveCount(TOLD.length)
  await expect(page.getByTestId('arc-news')).toHaveCount(1)
  await page.waitForTimeout(500)
  await expect(note).toBeInViewport({ ratio: 0.9 })
  expect(Math.abs((await note.boundingBox())!.y - before)).toBeLessThan(40)
  await page.unrouteAll({ behavior: 'ignoreErrors' })
})

test('a reader further down a project’s page stays where they are when what is new comes in above @webkit', async ({ page, baton, lead }) => {
  test.setTimeout(120_000)
  const { arc, rae } = await story(lead.web)
  await page.context().addCookies([rae.browserCookie(baton.url)])
  // Whom the entries are by is read last: the line waits for it, and comes in by itself.
  let go = () => {}
  const held = new Promise<void>((ok) => (go = ok))
  await page.route('**/v1/workspaces/PA/members**', async (route) => {
    await held
    await route.continue().catch(() => undefined)
  })
  await page.goto(`/t/${arc}`)
  const entry = (words: string) => page.getByTestId('stream').locator('[data-item]').filter({ hasText: words })
  const answer = entry('Wait for them.').last()
  await expect(answer).toBeVisible()
  await expect(rows(page)).toHaveCount(TOLD.length)
  // With the browser's own scroll anchoring off, only the page keeps the reader's place.
  await page.evaluate(() => [document.documentElement, document.body].forEach((e) => e.style.setProperty('overflow-anchor', 'none')))
  // The question's top is just out of view, so what is read is the answer below it.
  await entry('Do we wait').first().evaluate((e) => window.scrollBy(0, e.getBoundingClientRect().top + 5))
  await page.waitForTimeout(500)
  await expect(page.getByTestId('arc-news')).toHaveCount(0)
  const before = (await answer.boundingBox())!.y
  go()
  await expect(page.getByTestId('arc-news')).toHaveCount(1)
  await page.waitForTimeout(500)
  expect(Math.abs((await answer.boundingBox())!.y - before)).toBeLessThan(8)
  await page.unrouteAll({ behavior: 'ignoreErrors' })
})

test('a long project tells its last moves, says where its story begins, and reads further back when asked @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(180_000)
  const arc = await newArc(lead.web, 'Gift cards by mail', { summary: { goal: 'A shopper sends a gift card by mail.' } })
  // A year of notes: more than the history reads at once.
  let version = want(await lead.web.call('GET', `/v1/tickets/${arc}/summary`), 200, 'summary.get').summary.version
  for (let i = 0; i < 80; i++) version = want(await lead.web.call('PATCH', `/v1/tickets/${arc}/summary`, { expected_version: version, notes: `Week ${i}. ${'The post office takes cards. '.repeat(68)}` }), 200, 'summary.update').summary.version
  want(await move(lead.web, arc, 'to-shape'), 200, 'shape this')
  const asked: number[] = []
  page.on('request', (r) => {
    const u = new URL(r.url())
    if (u.pathname.endsWith('/events') && u.searchParams.get('ticket') === arc && !Number(u.searchParams.get('wait'))) asked.push(Date.now())
  })
  await page.goto(`/t/${arc}`)
  await expect(rows(page).last()).toContainText('asked for a plan')
  await expect(rows(page).first()).toContainText(/^Changes before .+ are not shown\. Show earlier changes$/)
  await expect(rows(page)).toHaveCount(2)
  expect(asked).toHaveLength(10)
  await expect(page.getByTestId('history-earlier')).toHaveText('Show earlier changes')
  await rows(page).first().getByRole('button', { name: 'Show earlier changes' }).click()
  await expect(rows(page).first()).toContainText('added the project')
  await expect(rows(page)).toHaveCount(2)
  await expect(rows(page).first()).toBeFocused()
  await expect(page.getByTestId('history-earlier')).toHaveCount(0)
})

test('the history of a project whose type has another name is read once', async ({ leadPage: page, lead }) => {
  const arc = await newArc(lead.web, 'Gift cards by mail', { summary: { goal: 'A shopper sends a gift card by mail.' } })
  // The workspace calls its projects efforts, and says so after the ticket is read.
  await page.route(/\/v1\/(workspaces\/PA\/config|tickets\/PA-\d+)(\?|$)/, async (route) => {
    const r = await route.fetch()
    if (route.request().url().includes('/config')) await new Promise((done) => setTimeout(done, 1500))
    await route.fulfill({ response: r, body: (await r.text()).replaceAll('"arc"', '"effort"').replace('"config":{', '"config":{"arc_type":"effort",') }).catch(() => undefined)
  })
  const asked: string[] = []
  page.on('request', (r) => {
    const u = new URL(r.url())
    if (u.pathname.endsWith('/events') && u.searchParams.get('ticket') === arc && !Number(u.searchParams.get('wait'))) asked.push(u.searchParams.get('types') ?? '')
  })
  await page.goto(`/t/${arc}`)
  await expect(rows(page).first()).toContainText('added the project')
  expect(asked).toEqual([expect.stringContaining('focus.changed')])
  await page.unrouteAll({ behavior: 'ignoreErrors' })
})

test('pictures of a project’s Activity and of what is new on it', async ({ browser, baton, lead }) => {
  const out = process.env.BATON_SCREENS
  test.skip(!out, 'BATON_SCREENS names no folder')
  test.setTimeout(300_000)
  mkdirSync(out!, { recursive: true })
  const { arc, quiet, rae, told, from } = await story(lead.web)
  for (const [size, width, scale] of [['wide', 1440, 1], ['phone', 390, 2]] as const) {
    const ctx = await browser.newContext({ viewport: { width, height: 5000 }, deviceScaleFactor: scale, isMobile: size === 'phone', colorScheme: 'dark', baseURL: baton.url })
    await ctx.addCookies([rae.browserCookie(baton.url)])
    const page = await ctx.newPage()
    await page.route('**/v1/**', async (route) => {
      // The look is not noted, so that each picture is of the same visit.
      if (route.request().url().endsWith('/v1/read-markers')) return route.fulfill({ status: 200, json: { scope: 'ticket', moved: false } })
      const r = await route.fetch({ timeout: 60_000 }).catch(() => undefined)
      if (!r) return route.abort().catch(() => undefined)
      if (!(r.headers()['content-type'] ?? '').includes('json')) return route.fulfill({ response: r }).catch(() => undefined)
      const body = (await r.text()).replace(/\b1[789]\d{11}\b/g, (n) => String(Number(n) < from ? n : told(Number(n))))
      await route.fulfill({ response: r, body }).catch(() => undefined)
    })
    for (const [name, t] of [['activity', arc], ['quiet-activity', quiet]] as const) {
      await page.goto(`/t/${t}`)
      await rows(page).last().waitFor()
      await page.getByTestId('composer-item').waitFor()
      const b = (await page.getByTestId('stream').boundingBox())!
      await page.screenshot({ path: join(out!, `${name}-${size}.png`), clip: { x: 0, y: b.y - 24, width, height: b.height + 48 } })
      if (t !== arc) continue
      const line = (await page.getByTestId('arc-news').boundingBox())!
      await page.screenshot({ path: join(out!, `top-${size}.png`), clip: { x: 0, y: 0, width, height: line.y + line.height + (size === 'wide' ? 260 : 200) } })
    }
    await ctx.unrouteAll({ behavior: 'ignoreErrors' })
    await ctx.close()
  }
})
