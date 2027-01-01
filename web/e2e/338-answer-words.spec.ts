// An answer says which words of the question it answers (BAT-326). Each way
// to answer on the page names the words that it shows, so an answer sent in
// the very moment of a correction is not taken: the page shows the words that
// hold, keeps what is typed, and the next press answers those. An answer
// given to words that hold no more shows which, to whoever reads it.
//
// Each test runs at 1280 and at 390 pixels. With BATON_SCREENS set, what it
// looks at is captured into that folder.
import { join } from 'node:path'
import AxeBuilder from '@axe-core/playwright'
import type { BrowserContext, Locator, Page } from '@playwright/test'
import { humanOn, want, type WebClient } from './support/api'
import { expect, test, type Lead } from './support/fixtures'
import { settled } from './support/settled'
import { append, newTicket, openTicket, scrollsSideways, setLook } from './support/ticket'

const out = process.env.BATON_SCREENS
const ASKED = 'Shall I send the October export on Tuesday?'
const THURSDAY = 'I mean Thursday: shall I send the October export then?'
const CHANGED = 'The question was corrected since you opened it.'
const AGAIN = `${CHANGED} Your answer is not sent yet: post it again to send it.`

const correct = (c: WebClient, t: string, target: string, body: string) => append(c, t, { type: 'correction', body, fields: { target } })
const read = async (c: WebClient, t: string, id: string) => want(await c.call('GET', `/v1/tickets/${t}/entries/${id}`), 200, 'entry.get').entry
async function takeBack(c: WebClient, t: string, id: string) {
  want(await c.call('POST', `/v1/tickets/${t}/entries/${id}/state`, { state: 'withdrawn', reason: 'Tuesday was right.', expected_version: (await read(c, t, id)).version }), 200, 'entry.set_state')
}

/** What shows, pictured as it is, whether or not it is as it should be. */
async function shot(page: Page, name: string) {
  await settled(page)
  if (out) await page.screenshot({ path: join(out, `${name}-${test.info().project.name}.png`), animations: 'disabled' })
}

/** What shows, pictured, inside the window, and without a fault that axe finds, in light and in dark. */
async function look(page: Page, who: Lead, name: string, within: Locator, css: string) {
  for (const theme of ['light', 'dark'] as const) {
    await setLook(who, theme)
    await page.evaluate((t) => document.documentElement.setAttribute('data-theme', t), theme)
    await within.scrollIntoViewIfNeeded()
    await settled(page)
    if (out) await page.screenshot({ path: join(out, `${name}-${test.info().project.name}-${theme}.png`), animations: 'disabled' })
    expect.soft((await new AxeBuilder({ page }).include(css).analyze()).violations, `${name} in ${theme}`).toEqual([])
  }
  expect.soft(await scrollsSideways(page), `${name} scrolls sideways`).toBe(false)
}

/** A row whose press was refused: what it says then covers none of the row's own words, which keep their width. */
async function clear(row: Locator) {
  const page = row.page()
  const was = page.viewportSize()!
  if (was.width > 700) await page.setViewportSize({ width: 768, height: was.height })
  const title = (await row.getByTestId('needs-row-link').boundingBox())!
  const moved = (await row.getByTestId('question-moved').boundingBox())!
  expect.soft(title.width, 'the width of the row’s words').toBeGreaterThan(200)
  expect.soft(moved.x >= title.x + title.width || moved.y >= title.y + title.height, 'beside or under the row’s words').toBe(true)
  await page.setViewportSize(was)
}

/** pat, a member, in the page's browser; the lead asks pat a question. */
async function asked(context: BrowserContext, lead: Lead) {
  const pat = await humanOn(lead.web, 'PA', 'pat', 'member')
  const t = await newTicket(lead.web, 'Refunds in the October export')
  const q = await append(lead.web, t, { type: 'question', body: ASKED, fields: { addressee: 'pat' } })
  await context.addCookies([pat.browserCookie(lead.web.baton.url)])
  return { pat, as: { ...lead, web: pat } as Lead, t, q, state: async () => (await read(pat, t, q)).state }
}

/**
 * The page's next write to `to` waits until the lead has corrected question q:
 * the correction lands between the press and the answer. `fix` is its id once
 * that is done, `sent` what each such write named as read.
 */
async function correctedAtThePress(page: Page, lead: Lead, t: string, q: string, to: RegExp) {
  const at = { fix: '', sent: [] as (string | undefined)[] }
  await page.route(to, async (r) => {
    if (r.request().method() !== 'POST') return r.fallback()
    const body = r.request().postDataJSON() as { as_read?: string; fields?: { as_read?: string } }
    at.sent.push(body.as_read ?? body.fields?.as_read)
    if (!at.fix) at.fix = await correct(lead.web, t, q, THURSDAY)
    await r.continue()
  })
  return at
}
const ENTRIES = /\/v1\/tickets\/[^/]+\/entries$/
const STATE = /\/v1\/tickets\/[^/]+\/entries\/[^/]+\/state$/

test('answered on the Dashboard in the moment of a correction: not sent, the box has the new words, the next press answers them', async ({ page, context, lead }) => {
  const { pat, as, t, q, state } = await asked(context, lead)
  await page.goto('/')
  const row = page.locator(`[data-testid="needs-section"][data-section="answer"] li[data-object="${q}"]`)
  await row.getByTestId('needs-row-link').click()
  const box = row.locator('textarea[name="body"]')
  await box.fill('Yes, do.')
  const press = await correctedAtThePress(page, lead, t, q, ENTRIES)
  const answered = page.waitForResponse((r) => ENTRIES.test(r.url()) && r.request().method() === 'POST')
  await row.getByTestId('composer-add').click()
  await answered
  await shot(page, 'pressed-dashboard')
  expect(await state()).toBe('open')
  await expect(row.getByTestId('composer-question-changed')).toHaveText(AGAIN)
  await expect(row.getByTestId('composer-question')).toContainText(THURSDAY)
  await expect(row.getByRole('alert')).toHaveCount(0)
  await expect(box).toHaveValue('Yes, do.')
  await look(page, as, 'refused-dashboard', row, '[data-testid="needs-section"][data-section="answer"]')
  await row.getByTestId('composer-add').click()
  await expect.poll(state).toBe('answered')
  expect(press.sent).toEqual([q, press.fix])
  const { entries } = want(await pat.call('GET', `/v1/tickets/${t}/entries?state=all&type=answer`), 200, 'entry.list') as unknown as { entries: { given_to?: unknown }[] }
  expect(entries.map((e) => e.given_to)).toEqual([undefined])
})

test('answered on the ticket page by the keyboard, its reads lost: the refusal itself brings the new words, in view', async ({ page, context, lead }) => {
  const { as, t, q, state } = await asked(context, lead)
  await openTicket(page, t)
  const box = page.getByTestId('composer-inline')
  const text = box.locator('textarea[name="body"]')
  const long = Array.from({ length: 70 }, (_, i) => `Line ${i} of the answer.`).join('\n')
  await text.fill(long)
  await expect(box.getByTestId('composer-question')).toContainText(ASKED)
  await page.route(/\/v1\/tickets\/[^/]+\/entries\?/, (r) => r.abort('internetdisconnected'))
  const press = await correctedAtThePress(page, lead, t, q, ENTRIES)
  await page.evaluate(() => scrollTo(0, 0))
  await text.evaluate((e: HTMLElement) => e.focus({ preventScroll: true }))
  await page.keyboard.press('ControlOrMeta+Enter')
  const changed = box.getByTestId('composer-question-changed')
  await expect(changed).toHaveText(AGAIN)
  await expect(changed).toBeInViewport()
  await expect(box.getByTestId('composer-question')).toContainText(THURSDAY)
  await expect(text).toHaveValue(long)
  expect(await state()).toBe('open')
  await look(page, as, 'refused-ticket', changed, '[data-testid="composer-inline"]')
  await page.keyboard.press('ControlOrMeta+Enter')
  await expect.poll(state).toBe('answered')
  expect(press.sent).toEqual([q, press.fix])
  // The question's line, its row read before the correction, has the words that were answered.
  await expect(page.locator(`[data-testid="collapsed-entry"][data-entry="${q}"]`)).toContainText(`Question corrected: ${THURSDAY}`)
})

test('Reply on the question: its box names the words it shows, and has the new ones after the refusal', async ({ page, context, lead }) => {
  const { as, t, q, state } = await asked(context, lead)
  await openTicket(page, t)
  await page.locator(`article[data-entry="${q}"]`).getByTestId('entry-reply').click()
  const box = page.getByRole('dialog')
  await expect(box.getByTestId('composer-target')).toContainText(ASKED)
  await box.locator('textarea[name="body"]').fill('Yes, do.')
  const press = await correctedAtThePress(page, lead, t, q, ENTRIES)
  await box.getByTestId('composer-add').click()
  await expect(box.getByTestId('composer-question-changed')).toHaveText(AGAIN)
  await expect(box.getByTestId('composer-target')).toContainText(THURSDAY)
  await expect(box.locator('textarea[name="body"]')).toHaveValue('Yes, do.')
  await expect(box.getByRole('alert')).toHaveCount(0)
  expect(await state()).toBe('open')
  await look(page, as, 'refused-reply', box, 'dialog[open]')
  await box.getByTestId('composer-add').click()
  await expect.poll(state).toBe('answered')
  expect(press.sent).toEqual([q, press.fix])
  // The answer quotes the question in the words that it was given to.
  await expect(page.getByTestId('entry-replying-to')).toContainText('“I mean Thursday')
})

test('This answers… and Mark answered… on the ticket: neither marks a question whose words changed in that moment', async ({ page, context, lead }) => {
  const { pat, as, t, q, state } = await asked(context, lead)
  const note = await append(pat, t, { type: 'note', body: 'Yes, it is ready.' })
  await openTicket(page, t)
  await page.locator(`article[data-entry="${note}"]`).getByTestId('entry-menu').click()
  const menu = page.getByRole('dialog')
  const item = menu.getByRole('button', { name: /This answers lead’s question/ }).or(menu.getByRole('option', { name: /This answers lead’s question/ }))
  await expect(item).toContainText(ASKED)
  const press = await correctedAtThePress(page, lead, t, q, STATE)
  await item.click()
  await expect(menu.getByTestId('question-moved')).toHaveText(`${CHANGED} Nothing is marked yet: choose it again if this entry answers what it says now.`)
  await expect(item).toContainText(THURSDAY)
  await expect(menu.getByRole('alert')).toHaveCount(0)
  expect(await state()).toBe('open')
  await look(page, as, 'refused-this-answers', menu, 'dialog[open]')
  await item.click()
  await expect.poll(state).toBe('answered')
  expect(press.sent).toEqual([q, press.fix])
  await page.unroute(STATE)

  const q2 = await append(lead.web, t, { type: 'question', body: ASKED, fields: { addressee: 'pat' } })
  await append(pat, t, { type: 'note', body: 'That is fine too.' })
  await page.reload()
  await page.locator(`article[data-entry="${q2}"]`).getByTestId('entry-menu').click()
  await menu.getByText('Mark answered…').click()
  await expect(menu.getByTestId('mark-subject')).toContainText(ASKED)
  const second = await correctedAtThePress(page, lead, t, q2, STATE)
  await menu.getByTestId('move-submit').click()
  await expect(menu.getByTestId('question-moved')).toHaveText(`${CHANGED} It says now: “${THURSDAY}” Nothing is marked yet: press Mark answered again if the entry answers that.`)
  await expect(menu.getByTestId('mark-subject')).toContainText(THURSDAY)
  await expect(menu.getByRole('alert')).toHaveCount(0)
  expect((await read(pat, t, q2)).state).toBe('open')
  await look(page, as, 'refused-mark', menu, 'dialog[open]')
  await menu.getByTestId('move-submit').click()
  await expect.poll(async () => (await read(pat, t, q2)).state).toBe('answered')
  expect(second.sent).toEqual([q2, second.fix])
})

test('Mark answered on the Dashboard and Accept in You asked name the words of their row', async ({ page, context, lead }) => {
  const { pat, as, t, q, state } = await asked(context, lead)
  await append(pat, t, { type: 'note', body: 'Yes, it is ready.' })
  await page.goto('/')
  const row = page.locator(`[data-testid="needs-section"][data-section="answer"] li[data-object="${q}"]`)
  const press = await correctedAtThePress(page, lead, t, q, STATE)
  await row.getByTestId('needs-mark-answered').click()
  const moved = row.getByTestId('question-moved')
  await expect(moved).toHaveText(`${CHANGED} It says now: “${THURSDAY}” Nothing is marked yet: press Mark answered again if your note answers that.`)
  await expect(row.getByRole('alert')).toHaveCount(0)
  expect(await state()).toBe('open')
  await look(page, as, 'refused-needs-mark', row, '[data-testid="needs-section"][data-section="answer"]')
  await clear(row)
  await row.getByTestId('needs-mark-answered').click()
  await expect.poll(state).toBe('answered')
  expect(press.sent).toEqual([q, press.fix])
  await page.unroute(STATE)

  // The lead's own question, corrected from another of the lead's windows.
  const mine = await append(pat, t, { type: 'question', body: ASKED, fields: { addressee: 'lead' } })
  await append(lead.web, t, { type: 'note', body: 'Yes, send it.', fields: { target: mine } })
  await page.goto('/')
  await page.getByTestId('needs-asked').click()
  const own = page.locator(`[data-testid="needs-asked-row"][data-object="${mine}"]`)
  await expect(own).toContainText(ASKED)
  const accept = await correctedAtThePress(page, as, t, mine, STATE)
  await own.getByTestId('needs-accept').click()
  await expect(own.getByTestId('question-moved')).toHaveText(`${CHANGED} It says now: “${THURSDAY}” Nothing is accepted yet: press Accept again if the reply answers that.`)
  expect((await read(pat, t, mine)).state).toBe('open')
  await shot(page, 'refused-accept')
  await clear(own)
  await own.getByTestId('needs-accept').click()
  await expect.poll(async () => (await read(pat, t, mine)).state).toBe('answered')
  expect(accept.sent).toEqual([mine, accept.fix])
})

test('an answer given before a correction says to which words, on the ticket and in You asked, and one given to those that hold says nothing', async ({ page, context, lead }) => {
  const { pat, t, q } = await asked(context, lead)
  await context.addCookies([lead.web.browserCookie(lead.web.baton.url)])
  const a = await append(pat, t, { type: 'answer', body: 'Yes, do.', fields: { target: q } })
  const at = page.locator(`article[data-entry="${a}"]`)
  const under = page.locator(`article[data-entry="${q}"]`).getByTestId('entry-replies')
  await openTicket(page, t)
  await expect(at).toContainText('Yes, do.')
  await expect(page.getByTestId('given-to')).toHaveCount(0)
  const fix = await correct(lead.web, t, q, THURSDAY)
  await page.reload()
  await expect(at).toContainText('Yes, do.')
  await at.scrollIntoViewIfNeeded()
  await shot(page, 'given-ticket')
  await expect(at.getByTestId('given-to')).toHaveText(`Written when the question still said: “${ASKED}”`)
  await expect(under.getByTestId('given-to')).toHaveText('Written before the correction.')
  // The answered question's card has the words that hold, then those it was asked in.
  const fixed = page.locator(`article[data-entry="${q}"]`).getByTestId('entry-corrected')
  await expect(fixed).toContainText(THURSDAY)
  await expect(fixed).toContainText('As it was asked:')
  await look(page, lead, 'given-ticket', at, 'main')

  // In You asked: a note of before the correction that pat marks as the answer after it.
  const q2 = await append(lead.web, t, { type: 'question', body: ASKED, fields: { addressee: 'pat' } })
  const note = await append(pat, t, { type: 'note', body: 'Yes, it is ready.' })
  const fix2 = await correct(lead.web, t, q2, THURSDAY)
  want(await pat.call('POST', `/v1/tickets/${t}/entries/${q2}/state`, { state: 'answered', answer: note, as_read: fix2, expected_version: (await read(pat, t, q2)).version }), 200, 'entry.set_state')
  const own = page.locator(`[data-testid="needs-section"][data-section="answer"] li[data-object="${q2}"]`)
  await page.goto('/')
  await expect(own).toContainText('Yes, it is ready.')
  await shot(page, 'given-asked')
  await expect(own.getByTestId('given-to')).toHaveText(`Written when the question still said: “${ASKED}”`)
  await look(page, lead, 'given-asked', own, 'main')

  // Taken back, the words that the answer was given to hold again.
  await takeBack(lead.web, t, fix)
  await openTicket(page, t)
  await expect(at).toContainText('Yes, do.')
  await expect(at.getByTestId('given-to').or(under.getByTestId('given-to')).or(fixed)).toHaveCount(0)
  // The one marked answered with a note is a collapsed line, in the words that hold.
  await expect(page.locator(`[data-testid="collapsed-entry"][data-entry="${q2}"]`)).toContainText(`Question corrected: ${THURSDAY}`)
})
