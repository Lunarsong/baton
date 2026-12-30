// Playwright spec 240-needs-in-place (R471; design-work/readability/bat9,
// ask 1 option B): a row on the Dashboard opens its item in place, under its
// title. A decision shows its card with Send; Send leaves the row out of
// the list with a Sending line and Undo while the window runs, the next
// row opens, and the line says Sent only once the server has stored it. A
// weigh-in's leaning waits out the same window. A question shows its
// ticket's summary and the reply box; its Undo takes the question back to
// open, the answer staying. A ticket shows its summary and its approval
// call. Escape closes the row and the focus goes back to its title; K and
// J move between rows; a reply typed stays when its row closes and comes
// back when it opens again; the full page is one click away. Graphite dark
// and light, axe on each open state.
//
// W1_SHOTS names a folder for the pictures beside bat9's 1B, 1Bnext and
// 1Btkt (w1d-…), dark.
import AxeBuilder from '@axe-core/playwright'
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Locator, Page } from '@playwright/test'
import { humanOn, want } from './support/api'
import { commentBox, decision, undoWindow } from './support/decision'
import { expect, test } from './support/fixtures'
import { goalTicket, toApproval } from './support/needs'
import { readabilityWorld } from './support/readability'
import { key, setLook, type Theme } from './support/ticket'

// The world makes its own workspace PA, so no demo.
test.use({ demo: false })

const shots = process.env.W1_SHOTS
const APPROVE = 'Gift card codes at checkout'

async function shot(page: Page, name: string) {
  if (!shots) return
  mkdirSync(shots, { recursive: true })
  await page.evaluate(() => document.fonts.ready)
  const at = `${test.info().project.name}-${page.viewportSize()!.width}`
  await page.evaluate(() => window.scrollTo(0, 0))
  await page.screenshot({ path: join(shots, `w1d-${name}-${at}-first.png`), animations: 'disabled' })
  await page.screenshot({ path: join(shots, `w1d-${name}-${at}.png`), fullPage: true, animations: 'disabled' })
}

const rowOf = (page: Page, object: string) => page.locator(`li[data-object="${object}"]`)
const ticketRow = (page: Page, t: string) => page.locator(`li[data-ticket="${t}"][data-open-id]`)
const focusIn = (page: Page) => page.evaluate(() => !!document.activeElement?.closest('[data-testid="needs-open-item"]'))

async function axe(page: Page, where: string) {
  expect((await new AxeBuilder({ page }).include(where).analyze()).violations).toEqual([])
}

/** The first Decide row after Start here's: the one that opens after PA-D1 leaves. */
function firstDecide(page: Page): Promise<string> {
  return page.locator('[data-testid="needs-section"][data-section="decide"] li[data-open-id]').first().getAttribute('data-object') as Promise<string>
}

async function choose(open: Locator, option: string) {
  await open.locator(`[data-testid="option"][data-option="${option}"]`).click()
  await expect(open.locator(`[data-testid="option"][data-option="${option}"] input`)).toBeChecked()
}

test('a row opens its item in place: a decision’s card, a question’s summary and reply box, a ticket’s summary and approval; Escape, K and J; a reply typed kept while its row is closed; the full page; dark and light, axe on each @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(240_000)
  const w = await readabilityWorld(lead.web)
  const t = await goalTicket(lead.web, APPROVE)
  await toApproval(lead.web, t)
  const start = page.getByTestId('needs-start')
  for (const theme of ['dark', 'light'] as Theme[]) {
    await setLook(lead, { palette: 'graphite', theme }, { page, path: '/' })
    await expect(start.getByTestId('needs-start-row')).toHaveAttribute('data-object', w.D)

    // A decision: Start here's button opens its row there, with its card and Send.
    await start.getByTestId('needs-start-go').click()
    const open = start.getByTestId('needs-open-item')
    await expect(open.getByTestId('needs-open-place')).toHaveText(/^Decide · 1 of \d+$/)
    await expect(open.getByTestId('needs-open-page')).toHaveAttribute('href', `/d/${w.D}`)
    await expect(open.getByTestId('decision-card')).toContainText('Should a discount code come off before or after the gift card?')
    await expect(open.getByTestId('send')).toBeVisible()
    await expect.poll(() => focusIn(page)).toBe(true)
    await axe(page, '[data-testid="needs-start"]')
    if (theme === 'dark') await shot(page, '1B')

    // J opens the next row, K comes back; Escape closes it, the focus on its title.
    const next = await firstDecide(page)
    await start.getByTestId('needs-row-link').focus()
    await page.keyboard.press('j')
    await expect(rowOf(page, next)).toHaveAttribute('data-open', /.*/)
    await expect(rowOf(page, next).getByTestId('needs-open-decision')).toHaveAttribute('data-key', next)
    await expect(start.getByTestId('needs-open-item')).toHaveCount(0)
    await rowOf(page, next).getByTestId('needs-row-link').focus()
    await page.keyboard.press('k')
    await expect(start.getByTestId('needs-open-item')).toHaveCount(1)
    await page.keyboard.press('Escape')
    await expect(page.getByTestId('needs-open-item')).toHaveCount(0)
    await expect(start.getByTestId('needs-row-link')).toBeFocused()
    await expect(start.getByTestId('needs-start-go')).toBeVisible()

    // A question: its ticket's summary and the reply box, aimed at it.
    const q = ticketRow(page, w.r3)
    await q.getByTestId('needs-row-link').click()
    await expect(q.getByTestId('needs-open-place')).toHaveText(/^Answer · \d+ of \d+$/)
    await expect(q.getByTestId('needs-open-ticket')).toHaveAttribute('data-key', w.r3)
    await expect(q.getByTestId('needs-open-reply').getByTestId('composer-body')).toBeVisible()
    await expect.poll(() => focusIn(page)).toBe(true)
    await axe(page, `li[data-ticket="${w.r3}"]`)
    if (theme === 'dark') await shot(page, '1Btkt')

    // A ticket: its summary and its approval call; opening another row closes the question.
    const a = ticketRow(page, t)
    await a.getByTestId('needs-row-link').click()
    await expect(q.getByTestId('needs-open-item')).toHaveCount(0)
    await expect(a.getByTestId('needs-open-place')).toHaveText(/^Approve · \d+ of \d+$/)
    await expect(a.getByTestId('needs-open-ticket')).toContainText(`${APPROVE}: done as the ticket says.`)
    await expect(a.getByTestId('approval-review')).toBeVisible()
    await axe(page, `li[data-ticket="${t}"]`)
    await a.getByTestId('needs-open-close').click()
    await expect(a.getByTestId('needs-open-item')).toHaveCount(0)
    await expect(a.getByTestId('needs-row-link')).toBeFocused()
  }

  // A reply typed stays when its row closes by Close, another row's title,
  // J or K: opening the row again brings it back (R361).
  const q = ticketRow(page, w.r3)
  const reply = q.getByTestId('needs-open-reply').getByTestId('composer-body')
  const words = 'The discount comes off first, then the gift card.'
  await q.getByTestId('needs-row-link').click()
  await reply.fill(words)
  await q.getByTestId('needs-open-close').click()
  await expect(q.getByTestId('needs-open-item')).toBeHidden()
  await q.getByTestId('needs-row-link').click()
  await expect(reply).toHaveValue(words)
  await ticketRow(page, t).getByTestId('needs-row-link').click()
  await expect(q.getByTestId('needs-open-item')).toBeHidden()
  await q.getByTestId('needs-row-link').click()
  await expect(reply).toHaveValue(words)
  await q.getByTestId('needs-row-link').focus()
  await page.keyboard.press('j')
  await expect(q).not.toHaveAttribute('data-open', /.*/)
  await expect(q.getByTestId('needs-open-item')).toBeHidden()
  // The title of the row J opened has the focus while its item loads; once
  // loaded, the item leaves the focus where the person put it, so K is a key
  // and not a letter typed into the item.
  const title = page.locator('li[data-open] [data-testid="needs-row-link"]')
  await title.focus()
  await page.locator('li[data-open] [data-testid="needs-open-item"]').waitFor()
  await expect(title).toBeFocused()
  await page.keyboard.press('k')
  await expect(q).toHaveAttribute('data-open', /.*/)
  await expect(reply).toBeVisible()
  await expect(reply).toHaveValue(words)

  // The full page is one click away; the reply still typed in the other row is asked for first.
  await start.getByTestId('needs-start-go').click()
  await start.getByTestId('needs-open-item').getByTestId('needs-open-page').click()
  await page.getByTestId('leave-discard').getByRole('button', { name: 'Discard' }).click()
  await expect(page).toHaveURL(new RegExp(`/d/${w.D}$`))
})

test('Send leaves the row with a Sending line and Undo, the next opens, and Sent comes once stored; a question’s Undo opens it again, the answer staying @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(240_000)
  const w = await readabilityWorld(lead.web)
  await undoWindow(page, 8000)
  await setLook(lead, { palette: 'graphite', theme: 'dark' }, { page, path: '/' })
  const start = page.getByTestId('needs-start')
  const line = page.getByTestId('needs-sent')
  const next = await firstDecide(page)
  // The item each read of the Dashboard starts with.
  const starts: string[] = []
  page.on('response', async (r) => {
    if (!/\/v1\/needs(\?|$)/.test(r.url())) return
    const j = (await r.json().catch(() => undefined)) as { start?: { row?: { object?: string } } } | undefined
    if (j?.start?.row?.object) starts.push(j.start.row.object)
  })

  // Send: the row leaves, the line says Sending with Undo, the next opens with the focus.
  await start.getByTestId('needs-start-go').click()
  await choose(start.getByTestId('needs-open-item'), 'A')
  await start.getByTestId('send').click()
  await expect(line).toContainText(`Sending ${w.D} in`)
  await expect(start).toBeHidden()
  await expect(rowOf(page, next).getByTestId('needs-open-decision')).toHaveAttribute('data-key', next)
  await expect.poll(() => focusIn(page)).toBe(true)
  await shot(page, '1Bnext')
  await axe(page, `li[data-object="${next}"]`)

  // Undo stops it: nothing sent, the row back and open.
  await line.getByTestId('needs-sent-undo').click()
  await expect(line).toHaveText(`Not sent: ${w.D} is back in the list.`)
  await expect(start).toBeVisible()
  await expect(start.getByTestId('needs-open-item')).toHaveCount(1)
  expect((await decision(lead.web, w.D)).state).toBe('open')

  // Send again; on the next card Cmd or Ctrl+Enter starts its own window, and u stops it.
  await start.getByTestId('send').click()
  await expect(line).toContainText(`Sending ${w.D} in`)
  const second = rowOf(page, next).getByTestId('needs-open-item')
  await choose(second, 'A')
  await page.keyboard.press('ControlOrMeta+Enter')
  await expect(line).toContainText(`Sending ${next} in`)
  await expect(rowOf(page, next)).toBeHidden()
  await page.keyboard.press('u')
  await expect(line).toHaveText(`Not sent: ${next} is back in the list.`)
  await expect(rowOf(page, next)).toBeVisible()
  // PA-D1's window runs out and it is sent; the second is not.
  await expect.poll(async () => (await decision(lead.web, w.D)).state, { timeout: 20_000 }).not.toBe('open')
  expect((await decision(lead.web, next)).state).toBe('open')

  // With PA-D1 answered the read's Start here is the second; nothing moves
  // under the open row (R175, R471): it stays in Decide, open, A still
  // chosen, and Start here takes it only once the row closes.
  await expect.poll(() => starts.includes(next), { timeout: 20_000 }).toBe(true)
  await page.waitForTimeout(500)
  const inDecide = page.locator(`[data-testid="needs-section"][data-section="decide"] li[data-object="${next}"]`)
  await expect(inDecide.locator(`[data-testid="option"][data-option="A"] input`)).toBeChecked()
  await expect(start).toBeHidden()
  await inDecide.getByTestId('needs-open-close').click()
  await expect(start.getByTestId('needs-start-row')).toHaveAttribute('data-object', next)
  await expect(inDecide).toHaveCount(0)

  // Sent for real: the line says Sent only once the server has it.
  await start.getByTestId('needs-start-go').click()
  await choose(rowOf(page, next).getByTestId('needs-open-item'), 'A')
  await rowOf(page, next).getByTestId('send').click()
  await expect(line).toContainText(`Sending ${next} in`)
  await expect(line).toContainText(`Sent: ${next},`, { timeout: 20_000 })
  expect((await decision(lead.web, next)).state).not.toBe('open')
  // Out of the list: while the next row is open, Start here keeps its card, hidden.
  await expect(rowOf(page, next)).toBeHidden()

  // A question answered in place: it leaves the list; Undo takes it back to open and the answer stays.
  const q = ticketRow(page, w.r3)
  await q.getByTestId('needs-row-link').click()
  const body = q.getByTestId('needs-open-reply').getByTestId('composer-body')
  await body.fill('Plain text, like the email.')
  // Escape in the box leaves it for the row's title, the draft kept and the row open.
  await body.press('Escape')
  await expect(q.getByTestId('needs-row-link')).toBeFocused()
  await expect(q.getByTestId('needs-open-item')).toHaveCount(1)
  await expect(body).toHaveValue('Plain text, like the email.')
  await body.press('ControlOrMeta+Enter')
  await expect(line).toContainText(`Sent: your answer to plan-1’s question on ${w.r3}. It left the list.`)
  await expect(q).toBeHidden()
  await line.getByTestId('needs-sent-undo').click()
  await expect(line).toHaveText(`plan-1’s question on ${w.r3} is open again; your answer stays on ${w.r3}.`)
  await expect(q).toBeVisible()
  await expect(q.getByTestId('needs-open-item')).toHaveCount(1)
  const entries = want(await lead.web.call('GET', `/v1/tickets/${w.r3}/entries?limit=200`), 200, 'entries').entries as { type: string; state?: string; body?: string }[]
  expect(entries.find((e) => e.type === 'question')?.state).toBe('open')
  expect(JSON.stringify(entries)).toContain('Plain text, like the email.')
})

test('a weigh-in leans in its row, held for the window so Undo stops it; dark and light, axe on it @webkit', async ({ leadPage: page, lead, baton, context }) => {
  test.setTimeout(240_000)
  const w = await readabilityWorld(lead.web)
  const ines = await humanOn(lead.web, 'PA', 'ines', 'member', ['designer'])
  const d = await decision(lead.web, w.D3)
  want(await lead.web.call('POST', `/v1/decisions/${w.D3}/share`, { expected_version: d.version, to: ['ines'], level: 'weigh_in', idempotency_key: key('share') }), 200, 'decision.share')
  await undoWindow(page, 8000)
  await context.clearCookies()
  await context.addCookies([ines.browserCookie(baton.url)])
  const row = rowOf(page, w.D3)
  const line = page.getByTestId('needs-sent')
  for (const theme of ['dark', 'light'] as Theme[]) {
    await setLook({ web: ines } as never, { palette: 'graphite', theme }, { page, path: '/' })
    await row.getByTestId('needs-row-link').click()
    await expect(row.getByTestId('weigh-ask')).toContainText('lead asked your view.')
    await expect(row.getByTestId('lean-bar')).toBeVisible()
    await axe(page, `li[data-object="${w.D3}"]`)
    await page.keyboard.press('Escape')
  }

  await row.getByTestId('needs-row-link').click()
  const open = row.getByTestId('needs-open-item')
  await choose(open, 'B')
  await (await commentBox(open)).fill('The money stays a gift.')
  await open.getByTestId('lean-send').click()
  await expect(line).toContainText(`Sending your leaning on ${w.D3} in`)
  await expect(row).toBeHidden()
  await line.getByTestId('needs-sent-undo').click()
  await expect(line).toHaveText(`Not sent: ${w.D3} is back in the list.`)
  await expect(row).toBeVisible()
  expect((await decision(lead.web, w.D3)).leanings ?? []).toEqual([])

  await open.getByTestId('lean-send').click()
  // Her only row: the line stays over the empty page.
  await expect(line).toContainText(`Sent: your leaning on ${w.D3}, B`, { timeout: 20_000 })
  await expect(page.getByTestId('needs-nothing')).toBeVisible()
  expect((await decision(lead.web, w.D3)).leanings).toEqual([expect.objectContaining({ by: 'ines' })])
})
