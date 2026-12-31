// A corrected question (BAT-325): whoever has it to answer reads the words
// that hold now, first, where they answer it: its row in Answer, the box open
// in that row, the ticket page's own box and the question's card; with the
// words it was asked in struck or below. Corrected while the box is open, the
// box says so and keeps what is typed. A correction taken back gives the
// words before it back everywhere, and the ticket page no longer says that
// the entry is corrected. Its asker and whoever answered it are told too.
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

const correct = (c: WebClient, t: string, target: string, body: string) => append(c, t, { type: 'correction', body, fields: { target } })
async function takeBack(c: WebClient, t: string, id: string) {
  const { version } = want(await c.call('GET', `/v1/tickets/${t}/entries/${id}`), 200, 'entry.get').entry
  want(await c.call('POST', `/v1/tickets/${t}/entries/${id}/state`, { state: 'withdrawn', reason: 'Tuesday was right.', expected_version: version }), 200, 'entry.set_state')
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

/** pat, a member, in the page's browser; the lead asks pat a question. */
async function asked(page: Page, context: BrowserContext, lead: Lead) {
  const pat = await humanOn(lead.web, 'PA', 'pat', 'member')
  const t = await newTicket(lead.web, 'Refunds in the October export')
  const q = await append(lead.web, t, { type: 'question', body: ASKED, fields: { addressee: 'pat' } })
  await context.addCookies([pat.browserCookie(lead.web.baton.url)])
  return { pat, as: { ...lead, web: pat } as Lead, t, q, row: page.locator(`[data-testid="needs-section"][data-section="answer"] li[data-object="${q}"]`) }
}

test('corrected while its box is open: the row and the box say the new words, and what is typed stays', async ({ page, context, lead }) => {
  const { pat, as, t, q, row } = await asked(page, context, lead)
  await page.goto('/')
  await row.getByTestId('needs-row-link').click()
  const box = row.locator('textarea[name="body"]')
  await box.fill('Yes, do.')
  const line = row.getByTestId('composer-question')
  await expect(line).toContainText(ASKED)
  await expect(row.getByTestId('composer-question-changed')).toHaveCount(0)

  const fix = await correct(lead.web, t, q, THURSDAY)
  await expect(row.getByTestId('needs-row-link')).toContainText(THURSDAY)
  await look(page, as, 'box-corrected-while-open', row, '[data-testid="needs-section"][data-section="answer"]')
  await expect.soft(row.getByTestId('needs-row-meta').first()).toContainText(/corrected \d\d:\d\d/)
  await expect.soft(line.locator('b')).toHaveText(/^Answers lead’s question of \d\d:\d\d, corrected \d\d:\d\d:$/)
  await expect.soft(line).toContainText(THURSDAY)
  await expect.soft(line.locator('del')).toHaveText(ASKED)
  await expect.soft(row.getByTestId('composer-question-changed')).toHaveText('The question was corrected since you opened it.')
  await expect(box).toHaveValue('Yes, do.')

  await takeBack(lead.web, t, fix)
  await expect(row.getByTestId('needs-row-link')).toContainText(ASKED)
  await expect.soft(row.getByTestId('needs-row-meta').first()).toContainText(/correction taken back \d\d:\d\d/)
  await expect.soft(line).toContainText(ASKED)
  await expect.soft(line).not.toContainText('Thursday')
  await expect.soft(row.getByTestId('composer-question-changed')).toHaveCount(0)
  await expect(box).toHaveValue('Yes, do.')
  await box.press('ControlOrMeta+Enter')
  await expect(row).toBeHidden()
  await expect.poll(async () => want(await pat.call('GET', `/v1/tickets/${t}/entries/${q}`), 200, 'entry.get').entry.state).toBe('answered')
})

test('corrected while other news waits behind "1 new": the box says the new words all the same', async ({ page, context, lead }) => {
  const { t, q, row } = await asked(page, context, lead)
  await page.goto('/')
  await row.getByTestId('needs-row-link').click()
  await row.locator('textarea[name="body"]').fill('Yes, do.')
  await append(lead.web, t, { type: 'question', body: 'And to whom does it go?', fields: { addressee: 'pat' } })
  await expect(page.getByTestId('needs-new')).toBeVisible()
  await correct(lead.web, t, q, THURSDAY)
  await expect(row.getByTestId('composer-question')).toContainText(THURSDAY)
  await expect(row.getByTestId('composer-question-changed')).toHaveText('The question was corrected since you opened it.')
  await expect(row.locator('textarea[name="body"]')).toHaveValue('Yes, do.')
})

test('sent by the keyboard with what changed out of sight: the first press shows it, the second sends', async ({ page, context, lead }) => {
  const { pat, t, q } = await asked(page, context, lead)
  await openTicket(page, t)
  const box = page.getByTestId('composer-inline')
  const text = box.locator('textarea[name="body"]')
  await text.fill(Array.from({ length: 70 }, (_, i) => `Line ${i} of the answer.`).join('\n'))
  await correct(lead.web, t, q, THURSDAY)
  const changed = box.getByTestId('composer-question-changed')
  await expect(changed).toHaveText('The question was corrected since you opened it.')
  await page.evaluate(() => scrollTo(0, 0))
  await expect(changed).not.toBeInViewport()
  const state = async () => want(await pat.call('GET', `/v1/tickets/${t}/entries/${q}`), 200, 'entry.get').entry.state
  await text.evaluate((e: HTMLElement) => e.focus({ preventScroll: true }))
  await page.keyboard.press('ControlOrMeta+Enter')
  await expect(changed).toContainText('Your answer is not sent yet: post it again to send it.')
  await expect(changed).toBeInViewport()
  expect(await state()).toBe('open')
  await page.keyboard.press('ControlOrMeta+Enter')
  await expect.poll(state).toBe('answered')
})

test('the ticket page after a lost connection: its box has the words that hold', async ({ page, context, lead }) => {
  const { t, q } = await asked(page, context, lead)
  await openTicket(page, t)
  const box = page.getByTestId('composer-inline')
  await box.locator('textarea[name="body"]').fill('Yes, do.')
  await expect(box.getByTestId('composer-question')).toContainText(ASKED)
  // The event comes on the stream that is open; what the page reads for it is lost.
  const lost = page.waitForEvent('requestfailed', (r) => /\/entries\?/.test(r.url()))
  await page.route(/\/v1\/tickets\/[^/]+\/entries\?/, (r) => r.abort('internetdisconnected'))
  await correct(lead.web, t, q, THURSDAY)
  await lost
  await page.unroute(/\/v1\/tickets\/[^/]+\/entries\?/)
  await expect(box.getByTestId('composer-question')).toContainText(THURSDAY)
  await expect(box.getByTestId('composer-question-changed')).toBeVisible()
})

test('corrected before its row opens: the box reads as corrected, and once it is taken back says so', async ({ page, context, lead }) => {
  const { as, t, q, row } = await asked(page, context, lead)
  const fix = await correct(lead.web, t, q, THURSDAY)
  await page.goto('/')
  await expect(row.getByTestId('needs-row-link')).toContainText(THURSDAY)
  await row.getByTestId('needs-row-link').click()
  await row.locator('textarea[name="body"]').fill('Yes, do.')
  const line = row.getByTestId('composer-question')
  await look(page, as, 'box-corrected-before', row, '[data-testid="needs-section"][data-section="answer"]')
  await expect.soft(line).toContainText(THURSDAY)
  await expect.soft(line.locator('del')).toHaveText(ASKED)
  await expect.soft(row.getByTestId('composer-question-changed')).toHaveCount(0)
  await takeBack(lead.web, t, fix)
  await expect.soft(row.getByTestId('composer-question-changed')).toHaveText('The question’s correction was taken back since you opened it.')
  await expect.soft(line).toContainText(ASKED)
  await expect.soft(line).not.toContainText('Thursday')
})

test('the ticket page: its box and the question’s card say the words that hold', async ({ page, context, lead }) => {
  const { as, t, q } = await asked(page, context, lead)
  await openTicket(page, t)
  const box = page.getByTestId('composer-inline').locator('textarea[name="body"]')
  await box.fill('Yes, do.')
  const line = page.getByTestId('composer-question')
  await expect(line).toContainText(ASKED)
  const fix = await correct(lead.web, t, q, THURSDAY)
  // Somebody else's entry waits above the reader until they ask for it.
  await page.getByTestId('new-entries').click()
  await expect(page.locator(`[data-entry="${fix}"]`)).toBeAttached()
  await look(page, as, 'ticket-box', page.getByTestId('composer-inline'), '[data-testid="composer-inline"]')
  const card = page.locator(`article[data-entry="${q}"]`)
  await look(page, as, 'ticket-card', card, `article[data-entry="${q}"]`)
  await expect.soft(line).toContainText(THURSDAY)
  await expect.soft(line.locator('del')).toHaveText(ASKED)
  await expect.soft(page.getByTestId('composer-question-changed')).toHaveText('The question was corrected since you opened it.')
  await expect.soft(card.getByTestId('entry-corrected')).toContainText(THURSDAY)
  await expect.soft(card.getByTestId('entry-corrected').getByRole('link')).toHaveAttribute('href', new RegExp(`#entry-${fix}$`))
  await expect(box).toHaveValue('Yes, do.')
  await takeBack(lead.web, t, fix)
  await expect.soft(line).toContainText(ASKED)
  await expect.soft(line).not.toContainText('Thursday')
  await expect.soft(card.getByTestId('entry-corrected')).toHaveCount(0)
})

test('the asker sees their own corrected words; whoever answered is told, and that it was taken back', async ({ page, context, lead }) => {
  const { pat, as, t, q } = await asked(page, context, lead)
  const mine = await append(pat, t, { type: 'question', body: 'Who signs it off?', fields: { addressee: 'lead' } })
  await correct(pat, t, mine, 'Who signs off the export for October?')
  await append(pat, t, { type: 'answer', body: 'Yes, do.', fields: { target: q } })
  const fix = await correct(lead.web, t, q, THURSDAY)
  await page.goto('/')
  await page.getByTestId('needs-asked').click()
  const own = page.locator(`[data-testid="needs-asked-row"][data-object="${mine}"]`)
  await expect(own).toContainText('Who signs off the export for October?')
  await expect.soft(own.getByTestId('needs-row-meta')).toContainText(/corrected \d\d:\d\d/)
  const fyi = page.locator('[data-testid="needs-fyi-row"][data-source="replied"]')
  await expect(fyi.getByTestId('needs-reply-words')).toHaveText(`lead’s correction:${THURSDAY}`)
  await look(page, as, 'told-corrected', fyi, 'main')
  await expect.soft(fyi.getByTestId('needs-row-meta')).toContainText(/corrected a question you answered at \d\d:\d\d$/)
  await takeBack(lead.web, t, fix)
  // To a reader who has scrolled down, "1 new" brings it.
  const back = fyi.getByTestId('needs-reply-words').filter({ hasText: ASKED })
  await expect(back.or(page.getByTestId('needs-new')).first()).toBeVisible()
  if (await page.getByTestId('needs-new').isVisible()) await page.getByTestId('needs-new').click()
  await expect(fyi.getByTestId('needs-reply-words')).toHaveText(`This holds again:${ASKED}`)
  await expect.soft(fyi.getByTestId('needs-row-meta')).toContainText(/lead took back a correction of a question you answered at \d\d:\d\d$/)
  // Where the line wraps, as on a phone, no line of it begins with a dot in view.
  const led = await fyi.getByTestId('needs-row-meta').evaluate((m) => {
    const cut = Number(/ (\d+)px\)$/.exec(getComputedStyle(m).clipPath)?.[1] ?? 0)
    const from = m.getBoundingClientRect().left
    return Array.from(m.children).filter((part) => part.getBoundingClientRect().left <= from + 1 && (part.querySelector('[data-meta-dot]')?.getBoundingClientRect().left ?? -1) >= from + cut).length
  })
  expect.soft(led, 'lines led by a dot').toBe(0)
  await look(page, as, 'told-taken-back', fyi, 'main')
})

test('a note whose correction is taken back no longer reads as corrected on the ticket page', async ({ page, context, lead }) => {
  const { as, t } = await asked(page, context, lead)
  const n = await append(lead.web, t, { type: 'note', body: 'The export is ready on Tuesday.' })
  const fix = await correct(lead.web, t, n, 'It is ready on Thursday.')
  const at = page.locator(`[data-entry="${n}"]`)
  await openTicket(page, t)
  await expect(at.getByTestId('collapsed-why')).toContainText('corrected by')
  await takeBack(lead.web, t, fix)
  await expect(page.locator(`[data-entry="${fix}"][data-state="current"]`)).toHaveCount(0)
  await look(page, as, 'ticket-note-taken-back', at.first(), 'main')
  for (const when of ['live', 'after a reload']) {
    await expect.soft(page.locator(`article[data-entry="${n}"]`), when).toContainText('The export is ready on Tuesday.')
    await expect.soft(at.getByTestId('collapsed-why'), when).toHaveCount(0)
    await expect.soft(at.getByTestId('entry-state'), when).toHaveCount(0)
    await page.reload()
    await expect(page.getByTestId('stream-skeleton')).toHaveCount(0)
  }
})
