// A project whose every ticket is closed while it is being built (BAT-283):
// the Dashboard's line tells its person to move it to Checking, and the page
// it opens has the button for that, beside Send back to shaping…, on a phone
// pinned at the foot. One press moves it, with focus on its step, and the
// outcome's own call is next. It comes and goes as tickets close and open,
// with the page open. While an agent holds the project it has the same button,
// and says whose claim the press ends. Where the workflow's move asks for a
// reason, the press opens the move's dialog, and closing that leaves the
// project where it is. On a phone a decision open on the page has its Send bar at
// the foot, and the project's buttons are in their place until it closes (BAT-290).
// BUILT_SHOTS names a folder for the record's pictures.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { agentOn, want, type WebClient } from './support/api'
import { config } from './support/approve'
import { newArc, shape } from './support/arcs'
import { move, raise, ticketState } from './support/decision'
import { expect, test } from './support/fixtures'
import { key } from './support/ticket'

test.use({ demo: false })

const shots = process.env.BUILT_SHOTS

/** plan-1 shaped the project into one step, lead approved it, and its one ticket is open; nobody holds the project. */
async function world(lead: WebClient): Promise<{ arc: string; ticket: string; plan: Awaited<ReturnType<typeof agentOn>> }> {
  want(await lead.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const plan = await agentOn(lead, 'PA', 'plan-1', 'box-p', 'planner')
  const arc = await newArc(lead, 'Gift cards at checkout')
  await shape(lead, plan, arc, ['Shoppers pay with a gift card'])
  want(await move(lead, arc, 'building'), 200, 'approve plan')
  const step = want(await lead.call('GET', `/v1/tickets/${arc}/items`), 200, 'item.list').items[0].id
  const t = want(
    await lead.call('POST', '/v1/workspaces/PA/tickets', { type: 'task', title: 'Take a card number at checkout', priority: 'normal', parent: arc, fields: { from_item: step }, summary: { goal: 'Checkout takes a card number.' }, idempotency_key: key('from') }),
    201,
    'ticket.create from the step',
  )
  return { arc, ticket: t.ticket.key, plan }
}

const close = async (lead: WebClient, t: string) => want(await move(lead, t, 'wont-fix', { fields: { wont_fix_reason: 'Covered by another.' } }), 200, 'close the ticket')

async function pictures(page: Page, name: string) {
  if (!shots) return
  mkdirSync(shots, { recursive: true })
  for (const theme of ['light', 'dark']) {
    await page.evaluate((t) => document.documentElement.setAttribute('data-theme', t), theme)
    await page.evaluate(() => document.fonts.ready)
    await page.screenshot({ path: join(shots, `${name}-${page.viewportSize()!.width}-${theme}.png`), animations: 'disabled' })
  }
}

test('the Dashboard’s line of a project whose tickets are closed opens a page that moves it to Checking', async ({ lead, leadPage: page }, info) => {
  const phone = info.project.name === 'phone'
  const { arc, ticket } = await world(lead.web)
  await close(lead.web, ticket)
  await page.goto('/')
  const line = page.locator('[data-source="tickets_closed"]')
  await expect(line).toContainText('every ticket is closed · move it to Checking')
  await line.getByTestId('needs-arc-show').click()
  await expect(page).toHaveURL(new RegExp(`/t/${arc}`))
  await expect(page.getByTestId('arc-send-back')).toBeVisible()
  await expect(page.getByText('Shoppers pay with a gift card').first()).toBeAttached()
  await pictures(page, 'building')

  const call = page.getByTestId('arc-call')
  await expect(call.getByRole('heading')).toHaveText('Every ticket is closed')
  await expect(call.getByTestId('arc-call-line')).toHaveText('Move it to Checking, where its outcome is accepted or sent back.')
  await expect(page.getByTestId('arc-send-back')).toHaveCount(1)
  const go = call.getByRole('button', { name: 'Move to Checking' })
  const back = call.getByRole('button', { name: phone ? 'Send back…' : 'Send back to shaping…' })
  const width = page.viewportSize()!.width
  for (const b of [go, back]) {
    const at = (await b.boundingBox())!
    expect(at.x).toBeGreaterThanOrEqual(0)
    expect(at.x + at.width).toBeLessThanOrEqual(width)
    if (phone) expect(at.height).toBeGreaterThanOrEqual(44)
  }
  if (phone) {
    // Pinned at the foot, under the question, side by side as the other calls' are.
    expect((await go.boundingBox())!.y).toBe((await back.boundingBox())!.y)
    const acts = (await call.getByTestId('arc-call-acts').boundingBox())!
    expect(Math.round(acts.y + acts.height)).toBe(page.viewportSize()!.height)
    await expect(call.getByTestId('arc-call-acts')).toContainText('Move to Checking?')
  }
  expect(await page.evaluate(() => document.documentElement.scrollWidth), 'the page’s width').toBeLessThanOrEqual(width)

  // A ticket opened meanwhile takes the call away, and its close brings it back, with the page open.
  const more = want(await lead.web.call('POST', '/v1/workspaces/PA/tickets', { type: 'task', title: 'Show the balance left', priority: 'normal', parent: arc, idempotency_key: key('more') }), 201, 'ticket.create').ticket.key as string
  await expect(call).toHaveCount(0)
  await expect(page.getByTestId('arc-send-back')).toHaveCount(1)
  await close(lead.web, more)
  await expect(go).toBeVisible()

  await go.click()
  await expect(page.getByTestId('arc-approve')).toBeVisible()
  expect(await ticketState(lead.web, arc)).toBe('checking')
  await expect(page.getByTestId('arc-landed')).toHaveText(`${arc} moved to Checking`)
  await expect(page.locator(':focus')).toHaveText(/Checking/)
  await expect(page.getByText(`${arc} moved to Checking.`)).toBeVisible()
  await expect(page.getByTestId('arc-built-move')).toHaveCount(0)
  await pictures(page, 'checking')
})

test('where the move to Checking asks for a reason, the button opens the move’s dialog; a long state’s name keeps the buttons in one row', async ({ lead, leadPage: page }, info) => {
  const { arc, ticket } = await world(lead.web)
  const c = (await config(lead.web)) as Awaited<ReturnType<typeof config>> & { arc_workflow_effective: any }
  const wf = structuredClone(c.arc_workflow_effective)
  const label = 'Waiting for the people who asked for it'
  for (const x of wf.states) if (x.name === 'checking') x.label = label
  for (const e of wf.transitions) if (e.from.includes('building') && e.to === 'checking') e.guards = { ...e.guards, requires_reason: true }
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: c.config_version, config: { ...c.config, arc_workflow: wf } }), 200, 'config.change')
  await close(lead.web, ticket)
  await page.goto(`/t/${arc}`)
  const go = page.getByTestId('arc-built-move')
  await expect(go).toHaveText(`Move to ${label}`)
  const [at, back] = [(await go.boundingBox())!, (await page.getByTestId('arc-send-back').boundingBox())!]
  expect(at.y, 'one row').toBe(back.y)
  expect(at.x + at.width).toBeLessThanOrEqual(page.viewportSize()!.width - (info.project.name === 'phone' ? 16 : 0))
  if (info.project.name === 'phone') {
    // The page keeps the room that the bar takes, whatever its button says.
    const bar = Math.round((await page.getByTestId('arc-call-acts').boundingBox())!.height)
    await expect.poll(() => page.evaluate(() => getComputedStyle(document.body).paddingBottom)).toBe(`${bar}px`)
  }
  await pictures(page, 'long')
  await go.click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toBeVisible()
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(dialog).toHaveCount(0)
  expect(await ticketState(lead.web, arc)).toBe('building')

  await go.click()
  await dialog.getByRole('textbox').fill('Every piece is in.')
  await dialog.locator('button[type="submit"], [form="move-fields"]').first().click()
  await expect(page.getByTestId('arc-approve')).toBeVisible()
  expect(await ticketState(lead.web, arc)).toBe('checking')
  await expect(page.getByTestId('arc-landed')).toHaveText(`${arc} moved to ${label}`)
  await expect(page.getByText(`${arc} moved to ${label}.`)).toBeVisible()
})

test('a project that its planner holds has the button too, and says whose claim the press ends', async ({ lead, leadPage: page }, info) => {
  const { arc, ticket, plan } = await world(lead.web)
  want(await plan.session.call('POST', `/v1/tickets/${arc}/claim`, { idempotency_key: key('hold') }), 200, 'claim.take')
  await close(lead.web, ticket)
  await page.goto('/')
  await page.locator('[data-source="tickets_closed"]').getByTestId('needs-arc-show').click()
  await expect(page.getByTestId('hold-holder')).toContainText('Held by plan-1')
  await expect(page.getByTestId('arc-call-line')).toHaveText('Move it to Checking, where its outcome is accepted or sent back. This ends plan-1’s claim.')
  // On a phone the button is pinned over the page, so the question beside it says so too.
  if (info.project.name === 'phone') await expect(page.getByTestId('arc-call-acts')).toContainText('Move to Checking?This ends plan-1’s claim')
  await pictures(page, 'held')

  await page.getByTestId('arc-built-move').click()
  await expect(page.getByTestId('arc-landed')).toHaveText(`${arc} moved to Checking`)
  await expect(page.getByTestId('hold-line')).toHaveCount(0)
  expect(await ticketState(lead.web, arc)).toBe('checking')
  expect(want(await lead.web.call('GET', `/v1/tickets/${arc}/snapshot`), 200, 'snapshot.get').claim.active ?? null).toBeNull()
})

test('@phone a decision open on the page pins its Send bar, and the project’s buttons go back to their place', async ({ lead, leadPage: page }) => {
  const { arc, ticket, plan } = await world(lead.web)
  await close(lead.web, ticket)
  await raise(plan.session, { addressee: 'lead', blocks: [arc] })
  await page.goto(`/t/${arc}`)
  const acts = page.getByTestId('arc-call-acts')
  const pinned = () => acts.evaluate((el) => getComputedStyle(el).position)
  await expect.poll(pinned).toBe('fixed')
  await page.getByRole('button', { name: /^Decisions/ }).first().click()
  const answer = page.getByTestId('block-answer').first()
  await answer.scrollIntoViewIfNeeded()
  const at = async () => (await answer.boundingBox())!.y
  const y = await at()
  await answer.click()
  const send = page.getByTestId('send-bar')
  await expect(send).toBeVisible()
  await expect.poll(pinned).toBe('static')
  await expect(page.locator('[data-sticky-bar]')).toHaveCount(1)
  await expect.poll(at, 'what was pressed stays under the finger').toBe(y)
  await pictures(page, 'answering')
  // The project's own button is in reach, whole and pressable, and nothing is under the bar at the page's end.
  await page.getByTestId('arc-built-move').click({ trial: true })
  await pictures(page, 'answering-call')
  await answer.scrollIntoViewIfNeeded()
  const again = await at()
  await answer.click()
  await expect(send).toHaveCount(0)
  await expect.poll(pinned).toBe('fixed')
  await expect.poll(at).toBe(again)
})
