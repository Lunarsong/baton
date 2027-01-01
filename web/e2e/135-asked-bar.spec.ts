// An answer that waits on its asker gets the bar at the top of the ticket
// and the mark on the answer itself, for the asker alone, while You asked
// counts it (R277, BAT-D73's A with B, BAT-77). Lead asked impl-2; impl-2
// answered with a note and marked the question answered with it; later
// notes follow, and the answer is older than 14 days, so for anyone else it
// collapses as aged. Lead sees, under the header, "impl-2 answered your
// question", the question's first words and the answer's time, with Accept
// (the primary), Reply, Reopen and Show answer; the answer is drawn whole,
// never collapsed, with the accent border, the tint and "Waits on you" above
// its Accept, Reply and Reopen. Show answer reaches it, opens it whole and
// marks it, as You asked's link does. Accept, Reopen or a posted reply ends
// both with the count, and the answer is an ordinary entry again. Two
// waiting answers show two bars; three show two and "1 more answer waits on
// you", which opens the rest. ana, a member who did not ask, sees neither.
// An answer that arrives while lead has the ticket open gets its bar and
// its mark, also while another answer already waits on lead. While the
// approval call shows, its Review is the page's one primary and the bar's
// Accept is a plain button. The bar's time is when the answer was written:
// the aged answer's day.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { agentOn, humanOn, want } from './support/api'
import { expect, test } from './support/fixtures'
import type { Lead } from './support/fixtures'
import { counts, toApproval } from './support/needs'
import { postsReply } from './support/reply'
import type { Baton } from './support/server'
import { LOOKS, ageEntry, append, key as idemKey, lookName, newTicket, setLook } from './support/ticket'

const Q = 'Did October’s export include refunds? The accounts close the month on Friday.'
const A = ['Yes. Refunds are rows with a negative total: 214 of them, in the same file as the sales.', 'The two together match the bank’s statement to the cent.'].join('\n\n')
const LATER = ['Started on November’s export.', 'Chargebacks have their own file, as before.', 'Checked October’s file against the bank’s statement: it matches.']

// Lead's question, impl-2's note marking it answered, later notes by impl-2 (three, or more), the answer aged.
async function answeredLongAgo(lead: Lead, baton: Baton, more = 0) {
  const impl = await agentOn(lead.web, 'PA', 'impl-2', 'box-b', 'implementer')
  const t = await newTicket(lead.web, 'Export last month’s orders', { goal: 'October’s orders exported for the accounts, with refunds and chargebacks.' })
  const q = await append(lead.web, t, { type: 'question', body: Q, fields: { addressee: 'impl-2' } })
  const a = await append(impl.session, t, { type: 'note', body: A })
  const { entry } = want(await impl.session.call('GET', `/v1/tickets/${t}/entries/${q}`), 200, 'entry.get') as { entry: { version: number } }
  want(await impl.session.call('POST', `/v1/tickets/${t}/entries/${q}/state`, { state: 'answered', answer: a, expected_version: entry.version, idempotency_key: idemKey('answered') }), 200, 'entry.set_state')
  for (const body of LATER) await append(impl.session, t, { type: 'note', body })
  for (let i = 1; i <= more; i++) await append(impl.session, t, { type: 'note', body: `Checked November’s batch ${i} of ${more}.` })
  await ageEntry(baton, a)
  return { t, q, a, impl }
}

// Three questions of lead's on one ticket, then impl-2's answer to each
// (an entry of lead's after an answer would end that answer's wait).
const THREE = ['Did October’s export include refunds?', 'Are the chargebacks in a file of their own?', 'Does the totals line match the bank?']
async function threeAnswered(lead: Lead, host = 'box-b') {
  const impl = await agentOn(lead.web, 'PA', 'impl-2', host, 'implementer')
  const t = await newTicket(lead.web, 'Export last month’s orders')
  const qs: string[] = []
  for (const body of THREE) qs.push(await append(lead.web, t, { type: 'question', body, fields: { addressee: 'impl-2' } }))
  const out: { q: string; a: string }[] = []
  for (const [i, q] of qs.entries()) out.push({ q, a: await append(impl.session, t, { type: 'answer', body: `Yes: ${THREE[i].toLowerCase()}`, fields: { target: q } }) })
  return { t, out }
}

const bars = (page: Page) => page.getByTestId('asked-bar')
const barFor = (page: Page, a: string) => page.locator(`[data-testid="asked-bar"][data-entry="${a}"]`)

/** The answer drawn whole and marked: a card, never a collapsed line, with "Waits on you" above Accept, Reply and Reopen. */
async function marked(page: Page, a: string) {
  const card = page.locator(`#entry-${a}`)
  await expect(card).toHaveAttribute('data-testid', 'entry')
  await expect(card).toHaveAttribute('data-waits', '')
  await expect(card.getByText('The two together match the bank’s statement to the cent.')).toBeAttached()
  // Read whole, its two paragraphs apart, as its collapsed line would open.
  await expect(card.getByTestId('entry-body').locator('p')).toHaveCount(2)
  await expect(card.getByTestId('waits-on')).toHaveText('Waits on you')
  const acts = card.getByTestId('ticket-asked')
  await expect(acts.getByTestId('needs-accept')).toBeAttached()
  await expect(acts.getByTestId('needs-reply')).toBeAttached()
  await expect(acts.getByTestId('needs-reopen')).toBeAttached()
  await expect(card).toHaveCSS('border-left-width', '3px')
  return card
}

/** Neither the bar nor the mark: the aged answer an ordinary collapsed line. */
async function ordinary(page: Page, a: string) {
  await expect(bars(page)).toHaveCount(0)
  await expect(page.locator('[data-waits]')).toHaveCount(0)
  await expect(page.getByTestId('waits-on')).toHaveCount(0)
  await expect(page.locator(`#entry-${a}`)).toHaveAttribute('data-testid', 'collapsed-entry')
}

test('lead sees the bar under the header and the aged answer drawn whole and marked', async ({ leadPage: page, lead, baton }) => {
  const { t, a } = await answeredLongAgo(lead, baton)
  await page.goto(`/t/${t}`)
  const bar = barFor(page, a)
  await expect(bar).toHaveCount(1)
  await expect(bars(page)).toHaveCount(1)
  await expect(bar.getByRole('heading', { level: 2 })).toHaveText('impl-2 answered your question')
  // When the answer was written, 15 days ago: its day ("22 Oct", with its year in January), kept on one line, not a bare clock time.
  await expect(bar.getByTestId('asked-bar-line')).toHaveText(/^“Did October’s export include refunds\?”\s·\s\d{1,2}\s[A-Z][a-z]{2}(\s\d{4})?$/)
  await expect(bar.getByTestId('needs-accept')).toHaveAttribute('data-variant', 'primary')
  for (const id of ['needs-reply', 'needs-reopen', 'asked-show']) await expect(bar.getByTestId(id)).toBeVisible()
  // Under the header, above the summary and the activity.
  const barBox = (await bar.boundingBox())!
  const head = (await page.getByTestId('ticket-head').boundingBox())!
  const top = (await page.getByTestId('top-screen').boundingBox())!
  expect(barBox.y).toBeGreaterThanOrEqual(head.y + head.height)
  expect(barBox.y + barBox.height).toBeLessThanOrEqual(top.y)
  // The answer itself, older than 14 days: drawn whole, never collapsed, and marked.
  await marked(page, a)
})

test('Show answer reaches the answer past the first page, opens it whole and marks it', async ({ leadPage: page, lead, baton }) => {
  const { t, q, a } = await answeredLongAgo(lead, baton, 40)
  await page.goto(`/t/${t}`)
  await expect(page.locator(`#entry-${a}`)).toHaveCount(0)
  await barFor(page, a).getByTestId('asked-show').click()
  const card = await marked(page, a)
  await expect(card.getByText('The two together match the bank’s statement to the cent.')).toBeInViewport()
  await expect(card).toBeFocused()
  await expect(card).toHaveCSS('outline-style', 'solid')
  await expect(page.locator(`#entry-${q}`)).toBeAttached()
  await expect(page.getByRole('dialog')).toHaveCount(0)
})

test('Accept on the bar clears the bar, the mark and You asked’s count', async ({ leadPage: page, lead, baton }) => {
  const { t, a } = await answeredLongAgo(lead, baton)
  expect((await counts(lead.web)).answers).toBe(1)
  await page.goto(`/t/${t}`)
  await marked(page, a)
  await barFor(page, a).getByTestId('needs-accept').click()
  await expect(page.getByRole('status').filter({ hasText: `You accepted impl-2’s answer on ${t}.` })).toBeVisible()
  await ordinary(page, a)
  expect((await counts(lead.web)).answers).toBe(0)
})

test('Reply on the bar posts lead’s note to impl-2 and clears the bar and the mark', async ({ leadPage: page, lead, baton }) => {
  const { t, q, a, impl } = await answeredLongAgo(lead, baton)
  await page.goto(`/t/${t}`)
  await marked(page, a)
  await barFor(page, a).getByTestId('needs-reply').click()
  await postsReply(page, lead.web, impl, t, q, a)
  await ordinary(page, a)
})

test('three waiting answers show two bars and “1 more answer waits on you”, which opens the third; Reopen leaves two bars', async ({ leadPage: page, lead }) => {
  const { t, out } = await threeAnswered(lead)
  await page.goto(`/t/${t}`)
  await expect(bars(page)).toHaveCount(2)
  const more = page.getByTestId('asked-more')
  await expect(more).toHaveText('1 more answer waits on you')
  await expect(more).toHaveAttribute('aria-expanded', 'false')
  await more.click()
  await expect(more).toHaveAttribute('aria-expanded', 'true')
  await expect(bars(page)).toHaveCount(3)
  // One primary on the page: the first bar's Accept; the others' Accept is a plain button.
  await expect(bars(page).getByTestId('needs-accept')).toHaveCount(3)
  await expect(bars(page).first().getByTestId('needs-accept')).toHaveAttribute('data-variant', 'primary')
  await expect(page.getByTestId('asked-bars').locator('[data-variant="primary"]')).toHaveCount(1)
  for (const { a } of out) {
    await expect(barFor(page, a)).toHaveCount(1)
    await expect(page.locator(`#entry-${a}`)).toHaveAttribute('data-waits', '')
  }
  // Reopen on one: its bar and its mark leave with the count; two bars, no more line.
  const first = bars(page).first()
  const gone = (await first.getAttribute('data-entry'))!
  await first.getByTestId('needs-reopen').click()
  await expect(page.getByRole('status').filter({ hasText: `Your question on ${t} is open again.` })).toBeVisible()
  await expect(bars(page)).toHaveCount(2)
  await expect(barFor(page, gone)).toHaveCount(0)
  await expect(page.locator(`#entry-${gone}`)).not.toHaveAttribute('data-waits', '')
  await expect(more).toHaveCount(0)
  expect((await counts(lead.web)).answers).toBe(2)
})

// While another answer already waits on lead, the ticket reads You asked
// as it opens; the answer that arrives later is read for again.
for (const other of [false, true]) {
  test(`an answer that arrives while lead has the ticket open gets its bar and its mark${other ? ', while another answer already waits on lead' : ''}`, async ({ leadPage: page, lead }) => {
    const impl = await agentOn(lead.web, 'PA', 'impl-2', 'box-b', 'implementer')
    if (other) {
      const t1 = await newTicket(lead.web, 'Import the bank’s statement')
      const q1 = await append(lead.web, t1, { type: 'question', body: 'Is the statement for October out?', fields: { addressee: 'impl-2' } })
      await append(impl.session, t1, { type: 'answer', body: 'Yes, since Monday.', fields: { target: q1 } })
      expect((await counts(lead.web)).answers).toBe(1)
    }
    const t = await newTicket(lead.web, 'Export last month’s orders')
    const q = await append(lead.web, t, { type: 'question', body: Q, fields: { addressee: 'impl-2' } })
    await page.goto(`/t/${t}`)
    await expect(page.locator(`#entry-${q}`)).toBeAttached()
    await expect(bars(page)).toHaveCount(0)
    const a = await append(impl.session, t, { type: 'answer', body: 'Yes, as rows with a negative total.', fields: { target: q } })
    await expect(page.locator(`#entry-${a}`)).toBeAttached()
    await expect(barFor(page, a)).toHaveCount(1)
    await expect(page.locator(`#entry-${a}`)).toHaveAttribute('data-waits', '')
  })
}

test('while the approval call shows, its Review is the one primary and the bar’s Accept is a plain button', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-2', 'box-b', 'implementer')
  const t = await newTicket(lead.web, 'Export last month’s orders', { goal: 'October’s orders exported for the accounts, with refunds and chargebacks.' })
  // The move to awaiting-approval follows a READY review (R226).
  await toApproval(lead.web, t)
  const q = await append(lead.web, t, { type: 'question', body: Q, fields: { addressee: 'impl-2' } })
  const a = await append(impl.session, t, { type: 'answer', body: 'Yes, as rows with a negative total.', fields: { target: q } })
  await page.goto(`/t/${t}`)
  await expect(page.getByTestId('approval-call')).toBeVisible()
  await expect(barFor(page, a)).toHaveCount(1)
  await expect(page.getByTestId('approval-review')).toHaveAttribute('data-variant', 'primary')
  await expect(barFor(page, a).getByTestId('needs-accept')).toHaveAttribute('data-variant', 'secondary')
  await expect(page.locator('[data-testid="approval-call"] [data-variant="primary"], [data-testid="asked-bars"] [data-variant="primary"]')).toHaveCount(1)
})

test('ana, who did not ask, sees neither the bar nor the mark', async ({ leadPage: page, lead, baton, context }) => {
  const { t, a } = await answeredLongAgo(lead, baton)
  await page.goto(`/t/${t}`)
  await expect(barFor(page, a)).toHaveCount(1)
  const ana = await humanOn(lead.web, 'PA', 'ana', 'member', ['implementer'])
  await context.clearCookies()
  await context.addCookies([ana.browserCookie(baton.url)])
  await page.goto(`/t/${t}`)
  await expect(page.getByTestId('top-screen')).toBeVisible()
  await expect(page.locator(`#entry-${a}`)).toBeAttached()
  await ordinary(page, a)
  await expect(page.getByTestId('ticket-asked')).toHaveCount(0)
})

// The owner's pictures (R277): lead's view in Project A, beside
// asked-prominence.html's A and B; with BATON_SCREENS only.
const out = process.env.BATON_SCREENS
for (const look of LOOKS.filter((l) => lookName(l) === 'slate-light' || lookName(l) === 'graphite-dark')) {
  const theme = lookName(look)
  test(`asked bar screens, ${theme}`, async ({ leadPage: page, lead, baton, context }, info) => {
    test.skip(!out, 'captures run with BATON_SCREENS')
    test.setTimeout(180_000)
    const dir = join(out!, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    const shot = async (file: string, full = false) => {
      await page.waitForTimeout(400)
      await page.screenshot({ path: join(dir, `${file}.png`), fullPage: full })
    }
    const { t, a, impl } = await answeredLongAgo(lead, baton)
    await setLook(lead, look, { page, path: `/t/${t}` })
    await expect(barFor(page, a)).toBeVisible()
    await marked(page, a)
    await shot('01-lead-bar-top')
    await page.locator(`#entry-${a}`).evaluate((el) => el.scrollIntoView({ block: 'center' }))
    await shot('02-lead-answer-marked')
    await shot('03-lead-whole-page', true)
    if (info.project.name !== 'desktop' || theme !== 'slate-light') return
    const three = await threeAnswered(lead, 'box-c')
    await page.goto(`/t/${three.t}`)
    await expect(bars(page)).toHaveCount(2)
    await shot('04-lead-three-waiting')
    await page.getByTestId('asked-more').click()
    await expect(bars(page)).toHaveCount(3)
    await shot('05-lead-three-opened')
    // ana on the same ticket, while lead's answer waits.
    const ana = await humanOn(lead.web, 'PA', 'ana', 'member', ['implementer'])
    await context.clearCookies()
    await context.addCookies([ana.browserCookie(baton.url)])
    await page.goto(`/t/${t}`)
    await expect(page.locator(`#entry-${a}`)).toBeAttached()
    await ordinary(page, a)
    await shot('06-ana-other-viewer')
    await page.locator(`#entry-${a}`).evaluate((el) => el.scrollIntoView({ block: 'center' }))
    await shot('07-ana-other-viewer-answer')
    await context.clearCookies()
    await context.addCookies([lead.web.browserCookie(baton.url)])
    await page.goto(`/t/${t}`)
    await barFor(page, a).getByTestId('needs-accept').click()
    await ordinary(page, a)
    await shot('08-lead-after-accept')
    await page.locator(`#entry-${a}`).evaluate((el) => el.scrollIntoView({ block: 'center' }))
    await shot('09-lead-after-accept-answer')
    // A long answer that waits: a card cut at 8 lines with Show all right
    // under the words, then Waits on you and its actions; Show answer opens
    // it whole.
    const long = Array.from({ length: 14 }, (_, i) => `Line ${i + 1} of the long answer about October’s refunds and the bank’s statement.`).join('\n\n')
    const lt = await newTicket(lead.web, 'Reconcile October’s refunds')
    const lq = await append(lead.web, lt, { type: 'question', body: Q, fields: { addressee: 'impl-2' } })
    const la = await append(impl.session, lt, { type: 'note', body: long })
    const { entry } = want(await impl.session.call('GET', `/v1/tickets/${lt}/entries/${lq}`), 200, 'entry.get') as { entry: { version: number } }
    want(await impl.session.call('POST', `/v1/tickets/${lt}/entries/${lq}/state`, { state: 'answered', answer: la, expected_version: entry.version, idempotency_key: idemKey('answered-long') }), 200, 'entry.set_state')
    for (const body of LATER) await append(impl.session, lt, { type: 'note', body })
    await ageEntry(baton, la)
    await page.goto(`/t/${lt}`)
    const card = page.locator(`#entry-${la}`)
    await expect(card.getByTestId('show-all')).toHaveAttribute('aria-expanded', 'false')
    await card.evaluate((el) => el.scrollIntoView({ block: 'center' }))
    await shot('10-lead-long-answer-cut')
    await page.evaluate(() => window.scrollTo(0, 0))
    await barFor(page, la).getByTestId('asked-show').click()
    await expect(card.getByTestId('show-all')).toHaveAttribute('aria-expanded', 'true')
    await expect(card.getByText('Line 14 of the long answer')).toBeVisible()
    await shot('11-lead-long-answer-opened')
  })
}
