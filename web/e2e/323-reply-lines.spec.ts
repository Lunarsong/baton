// Replies on a ticket (BAT-78): under an entry a line for each of its
// replies, which leads to the reply; at a reply's top what it answers, which
// leads there. A line's words end at a word at every width, and nothing in
// view moves when a reply comes in or the earlier ones open.
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { agentOn, want, type BearerClient, type WebClient } from './support/api'
import { expect, test } from './support/fixtures'
import { append, appendAll, key, newTicket, openTicket, scrollsSideways, setLook, type EntryInput } from './support/ticket'

type Client = WebClient | BearerClient
const LONG = 'implementer-of-the-exports-2'
const onPhone = () => test.info().project.name === 'phone'
const item = (page: Page, id: string) => page.locator(`#entry-${id}`)
const line = (page: Page, id: string) => page.locator(`[data-reply="${id}"]`)
const note = (c: Client, t: string, body: string, to?: string) => append(c, t, { type: 'note', body, ...(to ? { fields: { target: to } } : {}) })
/** Where an entry's top is in the window, once it stays there. */
async function topOf(page: Page, id: string): Promise<number> {
  const at = () => item(page, id).evaluate((e) => e.getBoundingClientRect().top)
  let was = NaN
  await expect.poll(async () => was === (was = await at())).toBe(true)
  return was
}
const appBar = (page: Page) => page.evaluate(() => document.querySelector('header')!.getBoundingClientRect().bottom)
/** Reached: the entry holds the focus, its top in view under the app bar. */
async function reached(page: Page, id: string) {
  await expect(item(page, id)).toBeFocused()
  const top = await topOf(page, id)
  expect(top, 'under the app bar').toBeGreaterThanOrEqual((await appBar(page)) - 1)
  expect(top, 'in view').toBeLessThan(page.viewportSize()!.height - 40)
}
async function setState(c: Client, t: string, id: string, state: string) {
  const e = want(await c.call('GET', `/v1/tickets/${t}/entries/${id}`), 200, 'entry.get').entry
  want(await c.call('POST', `/v1/tickets/${t}/entries/${id}/state`, { state, reason: 'set by the test', expected_version: e.version, idempotency_key: key(state) }), 200, state)
}

test('a line leads to its reply and the reply back to what it answers @webkit', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const rev = await agentOn(lead.web, 'PA', 'rev-1', 'box-b', 'reviewer')
  const t = await newTicket(lead.web, 'The October export leaves out refunds')
  const q = await append(impl.session, t, { type: 'question', body: 'Which day does a refund count on?', fields: { addressee: 'lead' } })
  const f = await append(rev.session, t, { type: 'finding', body: 'The refund test fails on an order that was refunded twice.', fields: { severity: 'major' } })
  const a = await append(lead.web, t, { type: 'answer', body: 'The day the money went back.', fields: { target: q } })
  const r1 = await note(impl.session, t, 'Reproduced with order 1048: the export keeps one refund for each order.', f)
  const r2 = await note(lead.web, t, 'Good catch. It is fixed in this ticket.', f)
  const last = await appendAll(impl.session, t, Array.from({ length: 6 }, (_, i): EntryInput => ({ type: 'note', body: `Run ${i + 1} of the export is under way.` })), 1)
  await openTicket(page, t)

  // Both ends say who and what.
  await expect(item(page, f).getByTestId('reply-line')).toHaveCount(2)
  await expect(line(page, r1)).toContainText('impl-1')
  await expect(line(page, r1)).toContainText('Reproduced with order')
  await expect(item(page, r1).getByTestId('entry-replying-to')).toContainText(/^Replying to rev-1: “The refund test/)
  await expect(item(page, a).getByTestId('entry-replying-to')).toContainText(/^Answering impl-1: “Which day/)
  await expect(item(page, q).getByRole('list', { name: '1 answer' }).getByRole('link')).toContainText(/^lead\s*The day the money/)
  if (onPhone()) for (const l of [line(page, r1), item(page, r1).getByTestId('entry-replying-to')]) expect((await l.boundingBox())!.height, 'a 44-pixel target on touch').toBeGreaterThanOrEqual(44)

  // There, on from there by key, and back.
  await line(page, r2).click()
  await reached(page, r2)
  if (!onPhone()) {
    await page.keyboard.press('j')
    await expect(item(page, last[0]!)).toBeFocused()
    await page.keyboard.press('k')
    await expect(item(page, r2)).toBeFocused()
  }
  await item(page, r2).getByTestId('entry-replying-to').click()
  await reached(page, f)
  await line(page, a).click()
  await reached(page, a)
  await item(page, a).getByTestId('entry-replying-to').click()
  await reached(page, q)

  // A type that leaves the reply out keeps its line, which opens it in the dialog.
  await page.getByTestId('filters-chips').getByText('Findings').click()
  await expect(item(page, r1)).toHaveCount(0)
  await line(page, r1).click()
  await expect(page.getByRole('dialog')).toContainText('the export keeps one refund for each order')
  await page.keyboard.press('Escape')
  await page.getByTestId('filters-chips').getByText('All').click()

  // Reply sends the entry. As another type it says so, and nothing written is lost.
  await item(page, r1).getByTestId('entry-reply-to').click()
  const box = page.getByRole('dialog', { name: `Reply to impl-1 on ${t}` })
  await expect(box.getByTestId('composer-target')).toContainText('Replying to')
  await expect(box.getByLabel('Text')).toBeFocused()
  await page.keyboard.type('One row for each refund, please.')
  await page.getByRole('dialog').getByLabel('Type').selectOption('status')
  await expect(page.getByTestId('composer-not-reply')).toContainText('impl-1 isn’t told of it')
  await page.getByRole('dialog').getByLabel('Type').selectOption('note')
  await expect(box.getByLabel('Text')).toHaveValue('One row for each refund, please.')
  await box.getByTestId('composer-add').click()
  await expect(box).toBeHidden()
  const mine = item(page, r1).getByTestId('reply-line')
  await expect(mine).toContainText('One row for each refund, please.')
  const id = (await mine.getAttribute('data-reply'))!
  expect(want(await lead.web.call('GET', `/v1/tickets/${t}/entries/${id}`), 200, 'entry.get').entry.fields?.target).toBe(r1)
  await expect(item(page, id).getByTestId('entry-replying-to')).toContainText('impl-1')
})

test('five replies: the newest three, the earlier ones in place, and what became of each @webkit', async ({ leadPage: page, lead }) => {
  const long = await agentOn(lead.web, 'PA', LONG, 'box-a', 'implementer')
  const rev = await agentOn(lead.web, 'PA', 'rev-1', 'box-b', 'reviewer')
  const t = await newTicket(lead.web, 'The October export leaves out refunds')
  const f = await append(rev.session, t, { type: 'finding', body: 'The refund test fails on an order that was refunded twice.', fields: { severity: 'major' } })
  const r: string[] = []
  for (const [i, c] of [long.session, lead.web, rev.session, long.session, lead.web].entries()) r.push(await note(c, t, `Reply ${i + 1}. ${'The sheet looks an order up by its number, so two refunds give two rows. '.repeat(5)}`, f))
  await openTicket(page, t)

  const card = item(page, f)
  const shown = () => card.getByTestId('reply-line').evaluateAll((ls) => ls.map((l) => l.getAttribute('data-reply')))
  expect(await shown()).toEqual(r.slice(2))
  const more = card.getByTestId('earlier-replies')
  await expect(more).toHaveText('2 earlier replies')
  await more.evaluate((e) => e.scrollIntoView({ block: 'center' }))
  const at = async () => Math.round((await more.boundingBox())!.y)
  const was = await at()
  await more.focus()
  await page.keyboard.press('Enter')
  await expect(more).toHaveText('Hide 2 earlier replies')
  expect(await shown()).toEqual(r)
  await expect(more).toBeFocused()
  expect(await at(), 'the button stays where it was').toBe(was)
  // An earlier line names its writer whole, though a list's row cuts the handle.
  await expect(line(page, r[0]!).locator('b')).toHaveText(LONG)
  expect(await scrollsSideways(page)).toBe(false)
  await page.keyboard.press('Enter')
  await expect(more).toHaveText('2 earlier replies')
  expect(await shown()).toEqual(r.slice(2))
  await expect(more).toBeFocused()
  expect(await at(), 'and stays when they hide').toBe(was)
  // Replies that a filter leaves out are read when they are asked for.
  await page.getByTestId('filters-chips').getByText('Findings').click()
  await expect(item(page, r[4]!)).toHaveCount(0)
  expect(await shown()).toEqual(r.slice(2))
  await more.click()
  await expect(more).toHaveText('Hide 2 earlier replies')
  expect(await shown()).toEqual(r)
  await expect(line(page, r[0]!).locator('b')).toHaveText(LONG)
  await page.getByTestId('filters-chips').getByText('All').click()
  await expect(item(page, r[4]!)).toHaveCount(1)

  // Live, a withdrawn and a corrected reply say so, the first without a word of its own.
  await setState(long.session, t, r[3]!, 'withdrawn')
  await expect(line(page, r[3]!)).toContainText('Withdrawn')
  await expect(line(page, r[3]!)).not.toContainText('Reply 4')
  await append(rev.session, t, { type: 'correction', body: 'Reply 3, put right.', fields: { target: r[2]! } })
  await expect(line(page, r[2]!)).toContainText('Corrected')
  const targets = [{ object: 'entry', id: r[4]!, field: 'body' }]
  const plan = want(await lead.web.call('POST', '/v1/workspaces/PA/redactions/plan', { targets }), 200, 'redaction.plan')
  want(await lead.web.call('POST', '/v1/workspaces/PA/redactions', { targets, reason: 'a token in it', as_of_seq: plan.as_of_seq, idempotency_key: key('redact') }), 201, 'redaction.apply')

  // Folded, the entry says how many it has; its lines come with it, and lead to a folded reply opened.
  await setState(lead.web, t, f, 'declined')
  await page.reload()
  await expect(card.getByTestId('collapsed-replies')).toHaveText('5 replies')
  await card.getByTestId('expand').click()
  await expect(line(page, r[2]!)).toContainText('Corrected')
  await expect(line(page, r[3]!)).toContainText('Withdrawn')
  await expect(line(page, r[4]!)).toContainText('Redacted')
  await expect(line(page, r[4]!)).not.toContainText('Reply 5')
  await line(page, r[2]!).click()
  await expect(item(page, r[2]!)).toBeFocused()
  await expect(item(page, r[2]!).getByTestId('expand')).toHaveAttribute('aria-expanded', 'true')

  // Folded and opened, its earlier lines shown, in both themes.
  for (const theme of ['dark', 'light'] as const) {
    await setLook(lead, theme, { page })
    await card.getByTestId('expand').click()
    await page.getByTestId('earlier-replies').click()
    await expect(page.getByTestId('reply-line')).toHaveCount(5)
    const axe = await new AxeBuilder({ page }).include('[data-testid="stream"]').analyze()
    expect(axe.violations.map((v) => `${theme} ${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join(', ')}`)).toEqual([])
  }
})

test('a line’s words end at a word at every width, and once the font lands @webkit', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const t = await newTicket(lead.web, 'The October export leaves out refunds')
  const words: Record<string, string> = {}
  const f = await note(impl.session, t, 'Which day does a refund count on, the day the shopper asked or the day the money went back to the card that paid?')
  for (const body of ['Reproduced with order 1048: the export keeps one refund for each order, and I will write one row for each refund instead.', 'Good catch.', 'The refund test passes with the change, and order 1048 is right; an order refunded three times still has no test of its own.']) words[await note(lead.web, t, body, f)] = body
  const cuts = () => page.locator('[data-cut-words]').evaluateAll((es) => es.map((e) => ({ id: e.closest('[data-reply]')?.getAttribute('data-reply') ?? '', says: e.textContent!, over: e.scrollWidth - e.clientWidth })))
  /**
   * One look at the six lines, once each fits its box and the look before it
   * found the same: as the page takes a width or reads its entries again, its
   * lines go, come back, and stand whole for a moment before they are cut.
   */
  const settled = async (when: string) => {
    let cs: Awaited<ReturnType<typeof cuts>> = []
    await expect
      .poll(
        async () => {
          await page.evaluate(() => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))))
          const was = JSON.stringify(cs)
          cs = await cuts()
          return { lines: cs.length, over: cs.filter((c) => c.over > 0).map((c) => c.says), still: JSON.stringify(cs) === was }
        },
        { message: `${when}: every line fits` },
      )
      .toEqual({ lines: 6, over: [], still: true })
    return cs
  }

  // The first load gets its fonts only once the page is drawn.
  let land = () => {}
  const held = new Promise<void>((ok) => (land = ok))
  await page.route('**/*.woff2', async (route) => (await held, route.continue()))
  await page.goto(`/t/${t}`, { waitUntil: 'commit' })
  await expect(page.getByTestId('reply-line')).toHaveCount(3)
  const before = await settled('before the font')
  land()
  await expect.poll(() => page.evaluate(() => document.fonts.status === 'loaded' && Array.from(document.fonts as unknown as Iterable<FontFace>).some((f) => f.status === 'loaded'))).toBe(true)
  await page.waitForTimeout(200)
  const after = await settled('once the font lands')
  await page.unrouteAll({ behavior: 'wait' })
  await openTicket(page, t)
  await page.evaluate(() => document.fonts.ready)
  await expect.poll(cuts, 'cut as a page whose fonts were there').toEqual(after)
  if (!onPhone()) expect(after, 'the late font changed where they are cut').not.toEqual(before)

  for (const width of onPhone() ? [430, 390, 320] : [1440, 1280, 1000, 720, 390]) {
    await page.setViewportSize({ width, height: 800 })
    const cs = await settled(`${width}`)
    for (const c of cs) {
      const all = words[c.id]
      if (!all) continue
      const said = c.says.replace(/…$/, '')
      expect(all.startsWith(said), `${width}: ${c.says}`).toBe(true)
      if (c.says !== all) expect(all.slice(said.length), `${width}: “${c.says}” ends at a word`).toMatch(/^[,;:.]?\s/)
    }
    expect(cs.some((c) => c.says === 'Good catch.'), 'words that fit are whole').toBe(true)
    if (width <= 430) expect(cs.filter((c) => c.says.includes('…')).length).toBeGreaterThanOrEqual(5)
  }
})

test('beside “Corrected” a line holds no part of a word @webkit', async ({ leadPage: page, lead }) => {
  const long = await agentOn(lead.web, 'PA', LONG, 'box-a', 'implementer')
  const t = await newTicket(lead.web, 'The October export leaves out refunds')
  const f = await note(lead.web, t, 'The refund test fails.')
  const r = await note(lead.web, t, 'Reproducibility is not the matter here: the sheet adds up every row of an order.', f)
  await note(long.session, t, 'It is fixed.', f)
  await append(lead.web, t, { type: 'correction', body: 'It is.', fields: { target: r } })
  await openTicket(page, t)
  for (const width of [430, 390, 320]) {
    await page.setViewportSize({ width, height: 800 })
    await expect.poll(() => line(page, r).locator('[data-cut-words]').textContent(), `${width}`).toMatch(/^(Reproducibility.*)?…$/)
  }
})

for (const linked of [false, true]) test(`what somebody writes before the entries come stays where it is as they come in above it${linked ? ', an entry the address names among them' : ''} @webkit`, async ({ leadPage: page, lead }) => {
  const t = await newTicket(lead.web, 'The October export leaves out refunds')
  const ids = await appendAll(lead.web, t, Array.from({ length: 14 }, (_, i): EntryInput => ({ type: 'note', body: `Run ${i + 1} of the export is under way.` })), 1)
  let release: () => void = () => {}
  const held = new Promise<void>((r) => (release = r))
  await page.route(`**/v1/tickets/${t}/entries?*`, async (r) => {
    await held
    await r.continue()
  })
  await page.goto(`/t/${t}${linked ? `#entry-${ids[2]}` : ''}`)
  const area = page.getByTestId('composer-item').locator('textarea[name="body"]')
  await area.click()
  await area.pressSequentially('The refunds')
  const top = () => area.evaluate((e) => e.getBoundingClientRect().top)
  let was = NaN
  await expect.poll(async () => was === (was = await top())).toBe(true)
  release()
  await expect(page.getByTestId('stream-count')).toContainText('14')
  await page.waitForTimeout(300)
  expect(Math.abs((await top()) - was), 'the box').toBeLessThan(1)
  await expect(area).toBeFocused()
  await expect(area).toHaveValue('The refunds')
})

test('nothing in view moves when a reply comes in @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  const long = await agentOn(lead.web, 'PA', LONG, 'box-a', 'implementer')
  const rev = await agentOn(lead.web, 'PA', 'rev-1', 'box-b', 'reviewer')
  const t = await newTicket(lead.web, 'The October export leaves out refunds')
  const say = 'The sheet adds up every row of an order, so two refunds give the right sum. '
  const first = await append(rev.session, t, { type: 'finding', body: 'The refund test fails on an order that was refunded twice.', fields: { severity: 'major' } })
  const n = await appendAll(rev.session, t, Array.from({ length: 24 }, (_, i): EntryInput => ({ type: 'note', body: `Note ${i + 1}. ${say.repeat(4)}` })), 1)
  const [above, next, read] = [n[9]!, n[10]!, n[15]!]
  await openTicket(page, t)
  await expect(page.getByTestId('stream-count')).toContainText('Showing 20 of 25')
  const put = (id: string, y: number) => item(page, id).evaluate((e, at) => scrollBy({ top: e.getBoundingClientRect().top - at, behavior: 'instant' }), y)

  // The reader is in the timeline: the reply waits, and is let in without a move.
  await put(read, 260)
  await item(page, read).evaluate((e: HTMLElement) => e.focus({ preventScroll: true }))
  let was = await topOf(page, read)
  const r1 = await note(rev.session, t, `The first. ${say}`, above)
  await expect(page.getByTestId('new-entries')).toHaveText('1 new entry: show')
  await expect(line(page, r1)).toHaveCount(0)
  expect(await topOf(page, read), 'while it waits').toBe(was)
  await page.getByTestId('new-entries').evaluate((e: HTMLElement) => e.click())
  await expect(line(page, r1)).toHaveCount(1)
  expect(Math.abs((await topOf(page, read)) - was), 'let in').toBeLessThan(1)

  // The reader is elsewhere: it comes in at once, and what is in view stays.
  await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur())
  if (!onPhone()) await page.mouse.move(0, 0)
  was = await topOf(page, read)
  const r2 = await note(long.session, t, `The second. ${say}`, above)
  await expect(line(page, r2)).toHaveCount(1)
  expect(Math.abs((await topOf(page, read)) - was), 'at once').toBeLessThan(1)

  // Only the foot of the entry that gains the line is in view: the next one, which is read, stays.
  await put(next, (await appBar(page)) + 40)
  was = await topOf(page, next)
  const r3 = await note(rev.session, t, `The third. ${say}`, above)
  await expect(line(page, r3)).toHaveCount(1)
  expect(Math.abs((await topOf(page, next)) - was), 'below a foot').toBeLessThan(1)

  // An answered entry of an older page is reached in place by its reply; the page keeps the older rows, and a reply's line there names its writer whole.
  const r4 = await note(long.session, t, `The fourth. ${say.repeat(5)}`, first)
  await expect(item(page, r4)).toHaveCount(1)
  await item(page, r4).getByTestId('entry-replying-to').click()
  await reached(page, first)
  await expect(line(page, r4).locator('b')).toHaveText(LONG)
  const r5 = await note(long.session, t, `The fifth. ${say.repeat(5)}`, first)
  await page.getByTestId('new-entries').evaluate((e: HTMLElement) => e.click())
  await expect(line(page, r5).locator('b')).toHaveText(LONG)
  await expect(item(page, first)).toBeVisible()
})

test('a ticket opens at its top though its entries come late, and stays there as they are read again @webkit', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const t = await newTicket(lead.web, 'The October export leaves out refunds')
  const first = await note(impl.session, t, 'Run 0 of the export is under way.')
  await appendAll(impl.session, t, Array.from({ length: 12 }, (_, i): EntryInput => ({ type: 'note', body: `Run ${i + 1} of the export is under way.` })), 1)
  const y = () => page.evaluate(() => window.scrollY)
  // The composer is drawn before them, in the same list.
  await page.route(`**/v1/tickets/${t}/entries?*`, async (r) => {
    await expect(page.getByTestId('composer-item')).toBeAttached()
    await r.continue()
  })
  await page.goto(`/t/${t}`)
  await expect(item(page, first)).toBeAttached()
  await page.waitForTimeout(300)
  expect(await y(), 'as it opens').toBe(0)

  // Read again as the first is answered: its line comes in, and the ticket's head stays.
  const said = await note(impl.session, t, 'That was the run of 1 October.', first)
  await expect(line(page, said)).toBeAttached({ timeout: 15_000 })
  expect(await y(), 'as an entry comes in').toBe(0)
})
