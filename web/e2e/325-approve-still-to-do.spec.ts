// The approve step's "Still to do after this?" (BAT-187): the approver's own
// lines of the last day with a tick each, and one line to write. Ticked and
// written they are the ticket's open items, impl-1's, from the approval on;
// the step says so before it is sent and after. With nothing of theirs the
// step is as short as ever: one quiet line, and Approve is one press. Where
// the approval closes the ticket the step asks nothing. From the approval on
// the ticket's card, its page and the board's panel say "1 to do" until it
// is done, which tells it from an approved ticket with nothing left.
import AxeBuilder from '@axe-core/playwright'
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { agentOn, humanOn, want } from './support/api'
import { config } from './support/approve'
import { claimMove, move, ticketState, TO_APPROVAL } from './support/decision'
import { expect, test } from './support/fixtures'
import { append, key as idemKey, newTicket, setLook, summaryVersion, writeDb } from './support/ticket'

type Client = Parameters<typeof append>[0]

test.use({ demo: false })

const SHOTS = process.env.TODO_SHOTS

async function shot(page: Page, name: string) {
  if (!SHOTS) return
  mkdirSync(SHOTS, { recursive: true })
  await page.evaluate(() => document.fonts.ready)
  await page.screenshot({ path: join(SHOTS, `${name}-${page.viewportSize()!.width}.png`), animations: 'disabled' })
}

/** Takes a ticket to awaiting-approval, impl making the moves. */
async function toApproval(impl: Client, t: string) {
  for (const [to, extra] of TO_APPROVAL) {
    if (to === 'in-progress') want(await claimMove(impl, t, to), 200, `${t} to ${to}`)
    else want(await move(impl, t, to, to === 'in-review' ? { ...extra, summary: { expected_version: await summaryVersion(impl, t), status: 'Built; ready for review.' } } : extra), 200, `${t} to ${to}`)
  }
  want(await impl.call('POST', `/v1/tickets/${t}/claim/release`, { idempotency_key: idemKey('release') }), 200, `${t} released`)
}

const items = async (c: Client, t: string) => (want(await c.call('GET', `/v1/tickets/${t}/items?state=open`), 200, 'item.list') as { items: { text: string; owner: string }[] }).items

test('@webkit what the approver ticks and writes is still to do after the approval', async ({ lead, leadPage: page, baton }) => {
  test.setTimeout(180_000)
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const impl = (await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'claim', 'propose'])).session
  const other = await humanOn(lead.web, 'PA', 'pat', 'member')
  const t = await newTicket(lead.web, 'Gift card codes in the order email', { goal: 'The order email shows no whole code.' })
  const plain = await newTicket(lead.web, 'Round the order total once', { goal: 'Totals add up.' })
  const q = await append(impl, t, { type: 'question', body: 'May the email keep the last four characters?', fields: { addressee: 'lead' } } as never)
  const answer = await append(lead.web, t, { type: 'answer', body: 'Yes, keep the last four characters.', fields: { target: q } } as never)
  const old = await append(lead.web, t, { type: 'note', body: 'The sender needs a name.' })
  await append(other, t, { type: 'note', body: 'The footer is out of date.' })
  await toApproval(impl, t)
  await toApproval(impl, plain)
  await append(impl, t, { type: 'note', body: '**Built.** The HTML email masks the code; the plain-text one does not yet.' })
  const note = await append(lead.web, t, { type: 'note', body: 'Can the plain-text email hide the code too?' })
  const at = (id: string, minutes: number) => writeDb(baton, `UPDATE entry SET created_at = created_at - ${minutes * 60_000} WHERE id = '${id}'`)
  await at(note, 20)
  await at(answer, 65)
  await at(old, 25 * 60)

  await page.goto(`/t/${t}?review=1`)
  const sheet = page.getByTestId('review-sheet')
  const step = sheet.getByTestId('to-do-step')
  const approve = sheet.getByTestId('review-approve')
  const lines = step.getByTestId('to-do-line')
  await expect(lines).toHaveCount(2)
  await expect(step.getByRole('listitem').nth(0)).toHaveText('“Can the plain-text email hide the code too?”Your note, 20 minutes ago')
  await expect(step.getByRole('listitem').nth(1)).toHaveText('“Yes, keep the last four characters.”Your answer to impl-1, 1 hour ago')
  await expect(step).toContainText('impl-1 is told, and the ticket shows it until it is done.')
  await expect(approve).toHaveText('Approve')
  await lines.nth(0).check()
  await expect(approve).toHaveText('Approve, 1 to do')
  for (const theme of ['light', 'dark'] as const) {
    await setLook(lead, theme, { page, path: `/t/${t}?review=1` })
    await expect(lines).toHaveCount(2)
    await lines.nth(0).check()
    expect((await new AxeBuilder({ page }).include('[data-testid="review-sheet"]').analyze()).violations).toEqual([])
    await shot(page, `ticked-${theme}`)
  }
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)
  await expect(approve).toBeInViewport({ ratio: 1 })

  // A line typed is asked about before the step closes; a tick alone is not.
  await step.getByTestId('to-do-text').fill('Name the sender')
  await expect(approve).toHaveText('Approve, 2 to do')
  await page.keyboard.press('Escape')
  const keep = page.getByRole('button', { name: /keep/i })
  await expect(keep).toBeVisible()
  await keep.click()
  await expect(step.getByTestId('to-do-text')).toHaveValue('Name the sender')

  await approve.click()
  await expect(sheet.getByTestId('review-done')).toContainText(`Approved · ${t} moved to Approved, with 2 to do.`)
  expect(await items(lead.web, t)).toMatchObject([
    { text: 'Can the plain-text email hide the code too?', owner: 'impl-1' },
    { text: 'Name the sender', owner: 'impl-1' },
  ])

  // With nothing of theirs on it: one quiet line, and one press approves.
  await sheet.getByTestId('review-next').click()
  await expect(sheet.getByTestId('review-title')).toHaveText('Round the order total once')
  const quiet = sheet.getByTestId('to-do-open')
  await expect(quiet).toBeVisible()
  await expect(step).toHaveCount(0)
  expect((await quiet.boundingBox())!.height).toBeLessThanOrEqual(44)
  await shot(page, 'quiet')
  await quiet.click()
  await expect(step.getByTestId('to-do-text')).toBeFocused()
  await expect(step.getByTestId('to-do-text')).toHaveValue('')
  await expect(approve).toHaveText('Approve')
  await approve.click()
  await expect(sheet.getByTestId('review-done')).toContainText(`Approved · ${plain} moved to Approved.`)
  expect(await items(lead.web, plain)).toEqual([])
})

test('lines that come late move no button and no row', async ({ lead, leadPage: page }) => {
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const impl = (await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'claim', 'propose'])).session
  const t = await newTicket(lead.web, 'Gift card codes in the order email', { goal: 'The order email shows no whole code.' })
  await toApproval(impl, t)
  const note = await append(lead.web, t, { type: 'note', body: 'Can the plain-text email hide the code too?' })
  let asked = false
  let release = () => {}
  const held = new Promise<void>((ok) => (release = ok))
  await page.route(/\/entries\?.*type=note.*limit=50/, async (route) => {
    asked = true
    await held
    await route.continue()
  })
  await page.goto(`/t/${t}?review=1`)
  const sheet = page.getByTestId('review-sheet')
  const approve = sheet.getByTestId('review-approve')
  await expect(sheet.getByTestId('to-do-open')).toBeVisible()
  await expect(approve).toBeEnabled()
  await expect.poll(() => asked).toBe(true)
  const places = () => Promise.all([approve, sheet.getByTestId('review-reject'), sheet.getByTestId('review-send-text')].map((x) => x.boundingBox()))
  const before = await places()
  release()
  await expect(sheet.getByTestId('to-do-line')).toHaveCount(1)
  expect(await places()).toEqual(before)
  // No key pressed in the field sends the approval.
  const text = sheet.getByTestId('to-do-text')
  await text.fill('Name the sender')
  for (const k of ['Enter', 'ControlOrMeta+Enter']) await text.press(k)
  await text.pressSequentially(' a')
  await expect(sheet.getByTestId('review-done')).toHaveCount(0)
  expect(await ticketState(lead.web, t)).toBe('awaiting-approval')
  // A line taken back meanwhile: nothing is approved, the step says why, and the tick goes with the line.
  await sheet.getByTestId('to-do-line').check()
  await expect(approve).toHaveText('Approve, 2 to do')
  want(await lead.web.call('POST', `/v1/tickets/${t}/entries/${note}/state`, { idempotency_key: idemKey('back'), expected_version: 1, state: 'withdrawn' }), 200, 'the note taken back')
  await approve.click()
  await expect(sheet).toContainText('or you took it back or replaced it since')
  expect(await ticketState(lead.web, t)).toBe('awaiting-approval')
  await expect(sheet.getByTestId('to-do-line')).toHaveCount(0)
  await expect(text).toHaveValue('Name the sender a')
  await expect(approve).toHaveText('Approve, 1 to do')
  await approve.click()
  await expect(sheet.getByTestId('review-done')).toContainText('with 1 to do.')
  expect((await items(lead.web, t)).map((i) => i.text)).toEqual(['Name the sender a'])
})

test('@webkit an approved ticket with something still to do says so on its card, its page and in the panel', async ({ lead, leadPage: page }) => {
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const impl = (await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'claim', 'propose'])).session
  const clear = await newTicket(lead.web, 'Show the gift card balance on the account page', { goal: 'The balance is on the page.' })
  const owing = await newTicket(lead.web, 'Gift card codes in the order email', { goal: 'The order email shows no whole code.' })
  for (const [t, asks] of [[clear, undefined], [owing, [{ text: 'Hide the code in the plain-text email too' }]]] as const) {
    await toApproval(impl, t)
    want(await move(lead.web, t, 'approved', asks ? { asks } : {}), 200, `${t} approved`)
  }
  const wide = page.viewportSize()!.width >= 700
  const card = (t: string) => page.locator(`[data-testid="card"][data-key="${t}"]`)
  const accessible = async (what: string) => expect((await new AxeBuilder({ page }).include(what).analyze()).violations).toEqual([])
  for (const look of [
    { theme: 'light', palette: 'graphite' },
    { theme: 'dark', palette: 'graphite' },
  ] as const) {
    await setLook(lead, look, { page, path: '/w/PA/board' })
    if (!wide) await page.getByRole('tablist', { name: 'States' }).getByRole('tab', { name: /^Approved/ }).click()
    await expect(card(owing).getByTestId('card-to-do')).toHaveText('1 to do')
    await expect(card(clear)).toBeVisible()
    await expect(card(clear).getByTestId('card-to-do')).toHaveCount(0)
    await accessible('main')
    await card(owing).scrollIntoViewIfNeeded()
    await shot(page, `board-${look.theme}`)

    await page.goto(`/w/PA/board?peek=${owing}`)
    const peek = page.getByTestId('ticket-peek')
    await expect(peek.getByTestId('ticket-to-do')).toHaveText('1 to do')
    await accessible('[data-testid="ticket-peek"]')
    await shot(page, `peek-${look.theme}`)

    await page.goto(`/t/${owing}`)
    await expect(page.getByTestId('header-meta').getByTestId('ticket-to-do')).toHaveText('1 to do')
    await accessible('[data-testid="facts-row"]')
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)
    await shot(page, `ticket-${look.theme}`)
  }

  // Done, it is said nowhere: the ticket waits only to be closed.
  const [item] = (want(await lead.web.call('GET', `/v1/tickets/${owing}/items?state=open`), 200, 'item.list') as { items: { id: string; version: number }[] }).items
  want(await lead.web.call('PATCH', `/v1/tickets/${owing}/items/${item!.id}`, { expected_version: item!.version, state: 'done' }), 200, 'item done')
  await expect(page.getByTestId('ticket-to-do')).toHaveCount(0)
})

test('a dialog over the step keeps what was ticked and written, and sends it', async ({ lead, leadPage: page }) => {
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const impl = (await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'claim', 'propose'])).session
  const c = await config(lead.web)
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { idempotency_key: idemKey('cfg'), expected_version: c.config_version, config: { ...c.config, columns: { ...c.config.columns, approved: { wip: 1 } } } }), 200, 'one approved at a time')
  const first = await newTicket(lead.web, 'Round the order total once', { goal: 'Totals add up.' })
  const t = await newTicket(lead.web, 'Gift card codes in the order email', { goal: 'The order email shows no whole code.' })
  await toApproval(impl, first)
  want(await move(lead.web, first, 'approved'), 200, `${first} approved`)
  await toApproval(impl, t)
  await append(lead.web, t, { type: 'note', body: 'Can the plain-text email hide the code too?' })
  await page.goto(`/t/${t}?review=1`)
  const sheet = page.getByTestId('review-sheet')
  const approve = sheet.getByTestId('review-approve')
  await sheet.getByTestId('to-do-line').check()
  await sheet.getByTestId('to-do-text').fill('Name the sender')
  await approve.click()
  const anyway = page.getByRole('button', { name: 'Move anyway' })
  await expect(anyway).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(anyway).toHaveCount(0)
  await expect(approve).toHaveText('Approve, 2 to do')
  await expect(sheet.getByTestId('to-do-line')).toBeChecked()
  await expect(sheet.getByTestId('to-do-text')).toHaveValue('Name the sender')
  await approve.click()
  await anyway.click()
  await expect(sheet.getByTestId('review-done')).toContainText('with 2 to do.')
  expect((await items(lead.web, t)).map((i) => i.text)).toEqual(['Can the plain-text email hide the code too?', 'Name the sender'])
})

test('an approval that closes the ticket asks for nothing more', async ({ lead, leadPage: page }) => {
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const impl = (await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'claim', 'propose'])).session
  const c = await config(lead.web)
  const wf = c.config.workflow
  const transitions = wf.transitions
    .filter((e: { from: string[] }) => !e.from.every((f) => f === 'approved'))
    .map((e: { from: string[]; to: string; label?: string }) => ({ ...e, from: e.from.filter((f) => f !== 'approved'), to: e.label === 'approve' ? 'done' : e.to }))
  const states = wf.states.filter((x: { name: string }) => x.name !== 'approved').map((x: { name: string }) => (x.name === 'done' ? { ...x, required_one_of: undefined } : x))
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { idempotency_key: idemKey('cfg'), expected_version: c.config_version, config: { ...c.config, workflow: { ...wf, states, transitions } } }), 200, 'approve leads to done')
  const t = await newTicket(lead.web, 'Gift card codes in the order email', { goal: 'The order email shows no whole code.' })
  await toApproval(impl, t)
  await append(lead.web, t, { type: 'note', body: 'Can the plain-text email hide the code too?' })
  await page.goto(`/t/${t}?review=1`)
  const sheet = page.getByTestId('review-sheet')
  await expect(sheet.getByTestId('review-approve')).toBeVisible()
  await expect(sheet.getByTestId('to-do-step').or(sheet.getByTestId('to-do-open'))).toHaveCount(0)
  await sheet.getByTestId('review-approve').click()
  await expect(sheet.getByTestId('review-done')).toBeVisible()
  expect(await ticketState(lead.web, t)).toBe('done')
})
