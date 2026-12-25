// The hand-off composer (slice 2d plan, sections 6 and 7; R170;
// docs/design/blend/ticket-2d.html, "handing off" and "a hand-off refused"):
// one handoff.write settles the writer's own open items, edits the summary
// and moves the ticket, with other people's open items listed under Also
// move to… as information; a row refused names its item and nothing is
// stored; the ticket menu's Copy agent snapshot; the line under the newest
// hand-off saying who picks the ticket up. With BATON_SCREENS set, each
// view is captured in each look beside the drawn page.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import type { Locator, Page } from '@playwright/test'
import { agentOn, want, type WebClient } from './support/api'
import { config } from './support/approve'
import { claimAndRelease } from './support/decision'
import { card as boardCard, expect, test } from './support/fixtures'
import { addItem, assign, goalTicket, moveTo } from './support/needs'
import { append, LOOKS, lookName, newTicket, openTicket, setLook } from './support/ticket'

const ITEMS = { done: 'Check the email in a dark mail client', move: 'Ask support which refunds pay back a card', other: 'Name the card’s last four digits in the email' }

/** A ready ticket assigned to lead and impl-1, with two of lead's open items and one of impl-1's; and an open ticket to move an item to. */
async function world(lead: { web: WebClient }) {
  const agent = await agentOn(lead.web, 'PA', 'impl-1', 'box-72', 'implementer', ['read', 'write', 'claim'])
  const t = await goalTicket(lead.web, 'Word the refund email')
  await moveTo(lead.web, t, 'ready')
  await assign(lead.web, t, ['lead', 'impl-1'])
  const done = await addItem(lead.web, t, { text: ITEMS.done, owner: 'lead' })
  const moved = await addItem(lead.web, t, { text: ITEMS.move, owner: 'lead' })
  const other = await addItem(lead.web, t, { text: ITEMS.other, owner: 'impl-1' })
  const open = await newTicket(lead.web, 'Refunds to a card')
  return { agent, t, open, ids: { done: done.id, moved: moved.id, other: other.id } }
}

const items = async (c: WebClient, t: string): Promise<any[]> => want(await c.call('GET', `/v1/tickets/${t}/items?state=all&limit=50`), 200, 'item.list').items ?? []
const view = async (c: WebClient, t: string) => want(await c.call('GET', `/v1/tickets/${t}?view=current`), 200, 'ticket.get')
const status = async (c: WebClient, t: string): Promise<string> => want(await c.call('GET', `/v1/tickets/${t}/summary`), 200, 'summary.get').summary.status ?? ''

/** Opens the ticket's inline composer as a hand-off; the card. */
async function handOff(page: Page, t: string): Promise<Locator> {
  await openTicket(page, t)
  await page.getByTestId('composer-inline').getByLabel('Type').selectOption('handoff')
  const card = page.getByTestId('composer-inline')
  await expect(card.getByText(`Hand off ${t}`, { exact: true })).toBeVisible()
  return card
}

const row = (card: Locator, text: string) => card.getByTestId('handoff-item').filter({ hasText: text })

/** Picks the ticket an item moves to in its row's picker, in place of the one picked before. */
async function pick(r: Locator, key: string) {
  if (await r.getByTestId('picked').count()) await r.getByRole('button', { name: /^Remove / }).click()
  const box = r.getByRole('textbox', { name: 'The ticket it moves to' })
  await box.fill(key)
  await box.press('Enter')
  await expect(r.getByTestId('picked')).toHaveAttribute('data-key', key)
}

/** Fills the card: Stopped at, one item Done, one moved to `to`, the summary's status, and the move to in-progress. */
async function fill(card: Locator, t: string, to: string) {
  await card.getByLabel('Stopped at').fill('The wording is final and reads well in a dark mail client.')
  await card.getByLabel('Next steps (optional)').fill('Send it to support for a last read')
  await row(card, ITEMS.done).getByRole('radio', { name: 'Done' }).check()
  const m = row(card, ITEMS.move)
  await m.getByRole('radio', { name: 'Move' }).check()
  await pick(m, to)
  await m.getByLabel('Why').fill('Refunds have a ticket of their own.')
  await card.getByTestId('handoff-summary-on').check()
  await card.getByLabel('Status').fill('Wording final; support reads it next.')
  await card.getByTestId('handoff-move-on').check()
  await card.getByRole('combobox', { name: `Move ${t} to` }).selectOption('in-progress')
}

test('one hand-off settles the writer’s items, edits the summary and moves the ticket, and says who picks it up', async ({ leadPage: page, lead }) => {
  const w = await world(lead)
  const card = await handOff(page, w.t)
  // The writer's own items, with Keep, Done, Drop and Move; impl-1's only as information.
  await expect(card.getByTestId('handoff-items').getByTestId('handoff-item')).toHaveCount(2)
  await expect(row(card, ITEMS.done).locator('label')).toHaveText(['Keep', 'Done', 'Drop', 'Move'])
  await expect(row(card, ITEMS.other)).toHaveCount(0)
  await fill(card, w.t, w.open)
  await expect(card.getByTestId('handoff-others')).toContainText(`“${ITEMS.other}”, impl-1’s`)
  await expect(card.getByTestId('handoff-others')).toContainText('never block the move')
  // The ticket picked, by its key and title, as the drawn card shows it.
  await expect(row(card, ITEMS.move).getByTestId('picked')).toContainText(`${w.open}Refunds to a card`)
  await card.getByTestId('composer-add').click()
  await expect(page.getByTestId('toast').filter({ hasText: `Handed off ${w.t}: 2 items settled, the summary edited, moved to` })).toBeVisible()
  // All of it stored by the one command.
  const after = await items(lead.web, w.t)
  expect(after.find((i) => i.id === w.ids.done)?.state).toBe('done')
  expect(after.find((i) => i.id === w.ids.moved)?.state).not.toBe('open')
  expect(after.find((i) => i.id === w.ids.other)?.state).toBe('open')
  expect((await items(lead.web, w.open)).filter((i) => i.state === 'open').map((i) => i.text)).toContain(ITEMS.move)
  expect(await status(lead.web, w.t)).toBe('Wording final; support reads it next.')
  const v = await view(lead.web, w.t)
  expect(v.ticket.state).toBe('in-progress')
  expect(v.current.last_handoff).toBeTruthy()
  // Under the newest hand-off: who picks the ticket up, without a reload.
  const ready = page.getByTestId('ready-line')
  await expect(ready).toContainText('Who picks it up:')
  await expect(ready).toContainText(/(impl-1 and lead|lead and impl-1), assigned/)
  await expect(ready).toContainText('lead sees it on the board as theirs')
})

test('Also move to… asks for the fields the move needs and sends them with the hand-off', async ({ leadPage: page, lead }) => {
  // Basic's in-progress to in-review needs head_revision and verification.
  const t = await goalTicket(lead.web, 'Show the refund on the receipt')
  await moveTo(lead.web, t, 'ready')
  await moveTo(lead.web, t, 'in-progress')
  const card = await handOff(page, t)
  await card.getByLabel('Stopped at').fill('The receipt shows the refund on a line of its own.')
  await card.getByTestId('handoff-move-on').check()
  const select = card.getByRole('combobox', { name: `Move ${t} to` })
  // Each move by its state's label alone, human only ones marked, as the drawn select reads.
  await expect(select.locator('option[value="in-review"]')).toHaveText('In review')
  await expect(select.locator('option[value="wont-fix"]')).toHaveText("Won't fix · human only")
  await select.selectOption('in-review')
  const fields = card.getByTestId('handoff-move-fields')
  // Checked before sending, as the move dialog checks them.
  await fields.getByLabel('Head revision').fill('not-hex')
  await fields.getByLabel('Check, row 1').fill('unit tests')
  await fields.getByLabel('Result, row 1').fill('pass')
  await fields.getByLabel('Evidence, row 1').fill('go test ./... ok')
  await card.getByTestId('composer-add').click()
  await expect(fields).toContainText('7 to 40 hexadecimal characters.')
  expect((await view(lead.web, t)).current.last_handoff).toBeFalsy()
  await fields.getByLabel('Head revision').fill('a1b2c3d4')
  await card.getByTestId('composer-add').click()
  await expect(page.getByTestId('toast').filter({ hasText: `Handed off ${t}` })).toBeVisible()
  const after = (await lead.web.call('GET', `/v1/tickets/${t}`, undefined, { full: true })).body.ticket
  expect(after.state).toBe('in-review')
  expect(after.fields).toMatchObject({ head_revision: 'a1b2c3d4', verification: [{ check: 'unit tests', result: 'pass', evidence: 'go test ./... ok' }] })
})

test('a row refused names its item, and nothing of the hand-off is stored', async ({ leadPage: page, lead }) => {
  const w = await world(lead)
  const closed = await newTicket(lead.web, 'Refunds, the old way')
  await moveTo(lead.web, closed, 'wont-fix', { fields: { wont_fix_reason: 'Support answers it by hand.' } })
  const before = await view(lead.web, w.t)
  const card = await handOff(page, w.t)
  await fill(card, w.t, closed)
  await card.getByTestId('composer-add').click()
  // The notice says nothing was handed off; the row at fault is marked with the refusal's words, the other row is not.
  await expect(card.getByRole('alert').first()).toContainText('Nothing was handed off. What you wrote is kept, to send again.')
  const bad = row(card, ITEMS.move)
  await expect(bad.getByTestId('handoff-item-error')).toContainText(`${closed} is Won't fix`)
  await expect(row(card, ITEMS.done).getByTestId('handoff-item-error')).toHaveCount(0)
  await expect(bad.getByRole('group', { name: 'Move it to' })).toHaveAttribute('aria-invalid', 'true')
  // What was written stays in the form to send again.
  await expect(card.getByLabel('Stopped at')).toHaveValue('The wording is final and reads well in a dark mail client.')
  await expect(card.getByLabel('Status')).toHaveValue('Wording final; support reads it next.')
  // Nothing stored: items open, summary, state and hand-off as they were.
  for (const i of await items(lead.web, w.t)) expect(i.state, i.text).toBe('open')
  expect(await status(lead.web, w.t)).toBe('')
  const v = await view(lead.web, w.t)
  expect(v.ticket.state).toBe('ready')
  expect(v.ticket.version).toBe(before.ticket.version)
  expect(v.current.last_handoff ?? null).toBeNull()
})

test('the move dialog lists other people’s open items as information, never the mover’s own', async ({ leadPage: page, lead }) => {
  const w = await world(lead)
  await openTicket(page, w.t)
  await page.getByTestId('move-ticket').click()
  const others = page.getByRole('dialog', { name: `Move ${w.t}` }).getByTestId('move-others')
  await expect(others).toContainText(`Also open on ${w.t}, for your information: “${ITEMS.other}”, impl-1’s`)
  await expect(others).toContainText('never block the move')
  await expect(others).not.toContainText(ITEMS.done)
})

test('the items block keeps a cut row whole once the hand-off reads the same items (R367, BAT-142) @desktop', async ({ leadPage: page, lead }) => {
  // 190 characters each: item.list cuts the row's Done when to fit; both readers of the ticket's items read it whole.
  const words = ' the refund email names the order, the card and the amount, and reads well in a dark mail client'
  const text = ('Send the refund email' + words + words).slice(0, 190)
  const doneWhen = ('A buyer refunded to a card' + words + words).slice(0, 190)
  const t = await goalTicket(lead.web, 'Refund email for a card')
  await addItem(lead.web, t, { text, done_when: doneWhen })
  const block = page.getByTestId('items-block')
  await openTicket(page, t)
  await expect(block.getByText(doneWhen)).toBeVisible()
  const listed = page.waitForResponse((r) => new URL(r.url()).pathname === `/v1/tickets/${t}/items`)
  await page.getByTestId('composer-inline').getByLabel('Type').selectOption('handoff')
  await listed
  await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))))
  await expect(block.getByText(doneWhen)).toBeVisible()
})

test('Copy agent snapshot puts the ticket’s snapshot on the clipboard and says its size', async ({ leadPage: page, lead, browserName }) => {
  test.skip(browserName !== 'chromium', 'clipboard permissions are Chromium’s')
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write'])
  const w = await world(lead)
  await openTicket(page, w.t)
  await page.getByTestId('ticket-menu').click()
  await page.getByTestId('ticket-copy-snapshot').click()
  await expect(page.getByTestId('toast').filter({ hasText: new RegExp(`Copied ${w.t}’s agent snapshot: [0-9.]+ KB of \\d+, as of event \\d+\\.`) })).toBeVisible()
  const copied = await page.evaluate(() => navigator.clipboard.readText())
  expect(copied).toContain(w.t)
  expect(copied).toContain(ITEMS.other)
})

const out = process.env.BATON_SCREENS
const mock = (look: { palette: string; theme: string }) => `file://${fileURLToPath(new URL('../../docs/design/blend/ticket-2d.html', import.meta.url))}?p=${look.palette === 'graphite' ? 'b' : 'c'}&t=${look.theme}`

for (const look of LOOKS) {
  const theme = lookName(look)
  test(`hand-off screens beside the drawn page, ${theme} @webkit`, async ({ leadPage: page, lead, browser }, info) => {
    test.skip(!out, 'captures run with BATON_SCREENS')
    test.setTimeout(120_000)
    const dir = join(out!, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    // A part of the page, cut from the whole page at the top, so the sticky header never lies over it.
    const shot = async (name: string, what: Locator) => {
      await page.evaluate(() => window.scrollTo(0, 0))
      await page.waitForTimeout(200)
      await page.screenshot({ path: join(dir, `${name}.png`), fullPage: true, clip: (await what.boundingBox())! })
    }
    const phone = info.project.name.includes('phone')
    const drawn = await browser.newPage({ viewport: page.viewportSize()!, deviceScaleFactor: phone ? 3 : 1 })
    await drawn.goto(mock(look))
    await drawn.waitForTimeout(300)
    await drawn.screenshot({ path: join(dir, '20-mock-ticket.png'), fullPage: true })
    const frames = [["the ticket menu's Copy agent snapshot", 'menu'], ['handing off', 'handoff'], ['a hand-off refused', 'refused'], ['not moved, on the board and the ticket', 'not-moved']]
    for (const [label, name] of frames) await drawn.locator(`section[aria-label="Mock-up: ${label}"]`).screenshot({ path: join(dir, `20-mock-${name}.png`) })
    await drawn.close()
    const w = await world(lead)
    const closed = await newTicket(lead.web, 'Refunds, the old way')
    await moveTo(lead.web, closed, 'wont-fix', { fields: { wont_fix_reason: 'Support answers it by hand.' } })
    // Not moved: impl-1, having held its claim in ready, worked on the ticket
    // and has not moved it since (R386).
    await claimAndRelease(w.agent.session, w.t)
    await append(w.agent.session, w.t, { type: 'note', body: 'Drafted the refund wording.' })
    await setLook(lead, look)
    if (!phone) {
      await page.goto('/w/PA/board')
      // The board says it in one line in its head; the card carries no badge (BAT-163).
      await expect(page.getByTestId('board-not-moved')).toBeVisible()
      await expect(boardCard(page, w.t)).not.toContainText('Not moved')
      await shot('25-not-moved-board', page.getByTestId('board-toolbar'))
    }
    await openTicket(page, w.t)
    await expect(page.getByText('Not moved').first()).toBeVisible()
    await page.screenshot({ path: join(dir, '26-not-moved-ticket.png') })
    // The move dialog, with other people's open items as information.
    await page.getByTestId('move-ticket').click()
    await expect(page.getByTestId('move-others')).toBeVisible()
    await page.waitForTimeout(200)
    await page.screenshot({ path: join(dir, '27-move-others.png') })
    await page.keyboard.press('Escape')
    // From here the move to in-progress needs summary.status, which the card asks for (R189).
    const c = await config(lead.web)
    const states = c.config.workflow.states.map((st: { name: string; required_fields?: string[] }) => (st.name === 'in-progress' ? { ...st, required_fields: [...(st.required_fields ?? []), 'summary.status'] } : st))
    want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: c.config_version, config: { ...c.config, workflow: { ...c.config.workflow, states } } }), 200, 'config.change')
    await openTicket(page, w.t)
    const card = await handOff(page, w.t)
    await fill(card, w.t, closed)
    await shot('21-handoff', card)
    // Also edit the summary ticked, with a next step and no status: its status stands for the move's, so the card asks for it there.
    await card.getByLabel('Status').fill('')
    await card.getByLabel('Next step', { exact: true }).fill('Support reads the wording.')
    await card.getByTestId('composer-add').click()
    await expect(card.getByText('The move needs the status. Write it here.')).toBeVisible()
    await shot('31-handoff-summary-need', card)
    await card.getByLabel('Status').fill('Wording final; support reads it next.')
    await card.getByTestId('composer-add').click()
    await expect(row(card, ITEMS.move).getByTestId('handoff-item-error')).toBeVisible()
    await shot('22-refused', card)
    await pick(row(card, ITEMS.move), w.open)
    await page.getByTestId('ticket-menu').click()
    await expect(page.getByTestId('ticket-copy-snapshot')).toBeVisible()
    await page.waitForTimeout(200)
    await page.screenshot({ path: join(dir, '23-menu.png') })
    await page.keyboard.press('Escape')
    await card.getByTestId('composer-add').click()
    await expect(page.getByTestId('ready-line')).toBeVisible()
    await page.getByTestId('ready-line').scrollIntoViewIfNeeded()
    await page.waitForTimeout(200)
    await page.screenshot({ path: join(dir, '24-ready-line.png') })
  })
}
