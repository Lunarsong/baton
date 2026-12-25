// Finished's row of a coordinator's approval names the move it made, and
// its Reopen works as the ticket page's (BAT-30, the C2 fold): a proposed
// Won't fix a coordinator approved reads "Approved PA-P1, moving PA-1 to
// won't fix", with the ticket's title and its state in Now, and offers
// Reopen…; the ticket has no goal, so Basic's reopen into ready asks for
// the reason and the goal by name, sends them, and the ticket reopens. A
// move past a full column names the guard it passed.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { agentOn, want, type WebClient } from './support/api'
import { config, propose } from './support/approve'
import { newArc } from './support/arcs'
import { move, ticketState, ticketVersion } from './support/decision'
import { expect, test } from './support/fixtures'
import { key as idemKey, newTicket } from './support/ticket'

test.use({ demo: false })

async function picture(page: Page, name: string, fullPage = true) {
  const dir = process.env.C65_SHOTS
  if (!dir) return
  mkdirSync(dir, { recursive: true })
  await page.evaluate(() => document.fonts.ready)
  await page.screenshot({ path: join(dir, `${name}-${page.viewportSize()!.width}.png`), animations: 'disabled', fullPage })
}

/** Another change to the ticket, its state as it was. */
async function retitle(c: WebClient, t: string, title: string) {
  want(await c.call('PATCH', `/v1/tickets/${t}`, { idempotency_key: idemKey('retitle'), expected_version: await ticketVersion(c, t), title }), 200, 'retitle ' + t)
}

test("an approved proposal's row names its move, and Reopen asks for the fields the move needs", async ({ lead, leadPage: page }) => {
  test.setTimeout(180_000)
  const phone = (page.viewportSize()?.width ?? 1280) < 700
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const coord = await agentOn(lead.web, 'PA', 'lead-coord', 'box-k', 'planner', ['read', 'write', 'claim', 'decide', 'propose'])
  const filer = await agentOn(lead.web, 'PA', 'filer-1', 'box-f', 'implementer', ['read', 'write', 'claim', 'propose'])
  const c = await config(lead.web)
  want(
    await lead.web.call('PUT', '/v1/workspaces/PA/config', {
      idempotency_key: idemKey('cfg'),
      expected_version: c.config_version,
      config: { ...c.config, coordinators: { agents: ['lead-coord'] }, columns: { 'in-progress': { wip: 1 } } },
    }),
    200,
    'config.change names lead-coord and a WIP limit of 1',
  )

  // A Won't fix proposed by an agent, approved by the coordinator; the ticket has no goal.
  const t = await newTicket(lead.web, 'Old export button flickers')
  const body = { to: 'wont-fix', expected_version: await ticketVersion(lead.web, t), fields: { wont_fix_reason: 'The export page is being replaced.' } }
  const p = await propose(filer.session, 'PA', 'ticket.transition', body, { key: t }, 'The export page is being replaced.')
  want(await coord.session.call('POST', `/v1/tickets/${t}/transition`, { ...body, proposal: p, idempotency_key: idemKey('approve') }), 200, 'the coordinator approves')

  // A move past the full column.
  const busy = await newTicket(lead.web, 'Already in progress', { goal: 'It ships.' })
  want(await move(lead.web, busy, 'ready'), 200, 'busy to ready')
  want(await move(lead.web, busy, 'in-progress'), 200, 'busy to in-progress')
  const full = await newTicket(lead.web, 'One too many in progress', { goal: 'It ships.' })
  want(await move(lead.web, full, 'ready'), 200, 'full to ready')
  want(await coord.session.call('POST', `/v1/tickets/${full}/claim`, { expected_version: await ticketVersion(lead.web, full) }), 200, 'the coordinator claims')
  expect((await move(coord.session, full, 'in-progress')).status).toBe(409)
  want(await move(coord.session, full, 'in-progress', { confirm_wip: true }), 200, 'the coordinator passes the full column')

  await page.goto('/?view=finished&by=coordinators')
  const list = page.getByTestId('finished')
  const row = list.locator(`[data-testid="finished-row"][data-key="${t}"]`)
  await expect(row).toHaveCount(1)
  await expect(row).toContainText('Old export button flickers')
  await expect(row.getByTestId('finished-line')).toContainText(`Approved ${p}, moving ${t} to won't fix: The export page is being replaced.`)
  if (!phone) await expect(row.getByTestId('finished-now')).toHaveText("won't fix")
  await expect(list.locator(`[data-testid="finished-row"][data-key="${full}"]`).getByTestId('finished-line')).toContainText('Moved to in progress past the full column')
  await picture(page, 'finished-fixed')

  // Reopen: the move's own dialog asks for the reason and the goal by name.
  await row.getByTestId('finished-row-reopen').click()
  const form = page.getByTestId('missing-fields')
  await expect(form).toBeVisible()
  await expect(form).toContainText('a reason')
  await expect(form).toContainText('goal')
  await picture(page, 'finished-reopen-fields')
  await form.getByLabel(/reason/i).fill('Still wanted on the old page.')
  await form.getByLabel(/goal/i).fill('The button stops flickering.')
  await page.getByRole('dialog').getByRole('button', { name: /^Move to/ }).click()
  await expect(form).toBeHidden()
  await expect.poll(() => ticketState(lead.web, t)).toBe('ready')

  // Reopened, the Won't fix no longer stands: the row opens the ticket.
  await expect(row.getByTestId('finished-row-open')).toHaveText(`Open ${t}`)
  if (!phone) await expect(row.getByTestId('finished-now')).toHaveText('ready')
  await picture(page, 'finished-after-reopen')
})

test('a Reopen whose ticket changed under the list says what changed, keeps what was typed and reads the list again', async ({ lead, leadPage: page }) => {
  test.setTimeout(180_000)
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const coord = await agentOn(lead.web, 'PA', 'lead-coord', 'box-k', 'planner', ['read', 'write', 'claim', 'decide'])
  const c = await config(lead.web)
  want(
    await lead.web.call('PUT', '/v1/workspaces/PA/config', { idempotency_key: idemKey('cfg'), expected_version: c.config_version, config: { ...c.config, coordinators: { agents: ['lead-coord'] } } }),
    200,
    'config.change names lead-coord',
  )
  const close = async (title: string) => {
    const t = await newTicket(lead.web, title, { goal: 'It ships.' })
    want(await move(coord.session, t, 'wont-fix', { fields: { wont_fix_reason: 'A duplicate.' } }), 200, 'the coordinator closes ' + t)
    return t
  }
  const edited = await close('Old export button flickers')
  const moved = await close('Export fails on leap days')
  // The list hears no live event, as on a dropped stream: it is stale until read again.
  await page.route('**/v1/events/stream**', (r) => r.abort('connectionreset'))
  await page.goto('/?view=finished&by=coordinators')
  const rowOf = (k: string) => page.locator(`[data-testid="finished-row"][data-key="${k}"]`)
  await expect(rowOf(edited)).toHaveCount(1)
  await expect(rowOf(moved)).toHaveCount(1)

  // Moved since the list was read: said before anything is asked or sent.
  want(await move(lead.web, moved, 'ready', { reason: 'Not a duplicate.' }), 200, 'lead reopens it elsewhere')
  const sent: string[] = []
  page.on('request', (r) => void (r.method() === 'POST' && r.url().includes(`/tickets/${moved}/`) && sent.push(r.url())))
  await rowOf(moved).getByTestId('finished-row-reopen').click()
  await expect(page.getByText(`${moved} changed since this list was read: it is in ready now.`)).toBeVisible()
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await expect(rowOf(moved).getByTestId('finished-row-open')).toBeVisible()
  expect(sent, 'no move sent for a ticket that moved').toEqual([])

  // Changed between the dialog's read and its send, first in the same state,
  // then moved: the dialog keeps what was typed and says who changed it;
  // nothing is sent until Move is pressed, nor once the ticket has moved.
  const posts: string[] = []
  page.on('request', (r) => void (r.method() === 'POST' && r.url().includes(`/tickets/${edited}/transition`) && posts.push(r.url())))
  await rowOf(edited).getByTestId('finished-row-reopen').click()
  const form = page.getByTestId('missing-fields')
  await expect(form).toBeVisible()
  posts.length = 0
  await retitle(lead.web, edited, 'Old export button flickers on hover')
  await form.getByLabel(/reason/i).fill('Still wanted on the old page.')
  const send = page.getByRole('dialog').getByRole('button', { name: /^Move to/ })
  await send.click()
  const conflict = page.getByTestId('move-conflict')
  await expect(conflict).toContainText(`${edited} changed since you loaded it: you, in another tab or an earlier request, edited it. It was not moved.`)
  await expect(form.getByLabel(/reason/i)).toHaveValue('Still wanted on the old page.')
  expect(posts).toHaveLength(1)
  await picture(page, 'finished-reopen-conflict', false)
  want(await move(lead.web, edited, 'ready', { reason: 'Still wanted.' }), 200, 'lead reopens it first')
  await send.click()
  await expect(conflict).toContainText('moved it. It is in Ready now, so this move was not made.')
  await expect(form.getByLabel(/reason/i)).toHaveValue('Still wanted on the old page.')
  await expect(send).toBeDisabled()
  expect(posts).toHaveLength(2)
  await expect(page.getByTestId('toast').filter({ hasText: edited })).toHaveCount(0)
  await picture(page, 'finished-reopen-conflict-moved', false)
  await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click()
  await expect(rowOf(edited).getByTestId('finished-row-open')).toBeVisible()
})

test('an approved proposal that moved no ticket says what it approved, and opens on its page', async ({ lead, leadPage: page }) => {
  test.setTimeout(180_000)
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const scopes: Parameters<typeof agentOn>[5] = ['read', 'write', 'claim', 'decide', 'propose', 'arcs']
  const coord = await agentOn(lead.web, 'PA', 'lead-coord', 'box-k', 'planner', scopes)
  const filer = await agentOn(lead.web, 'PA', 'filer-1', 'box-f', 'implementer', scopes)
  const c = await config(lead.web)
  want(
    await lead.web.call('PUT', '/v1/workspaces/PA/config', { idempotency_key: idemKey('cfg'), expected_version: c.config_version, config: { ...c.config, coordinators: { agents: ['lead-coord'] } } }),
    200,
    'config.change names lead-coord',
  )
  const arc = await newArc(lead.web, 'Gift cards at the till')
  const body = { expected_version: 0, next: [{ arc }] }
  const p = await propose(filer.session, 'PA', 'focus.change', body, {}, 'Next up.')
  want(await coord.session.call('PUT', '/v1/workspaces/PA/focus', { ...body, proposal: p, idempotency_key: idemKey('approve') }), 200, 'the coordinator approves')
  await page.goto('/?view=finished&by=coordinators')
  const row = page.locator(`[data-testid="finished-row"][data-key="${p}"]`)
  await expect(row.getByTestId('finished-line')).toContainText(`Approved ${p}: Set PA's focus: Now none; Next ${arc}; paused none`)
  await picture(page, 'finished-approved-focus')
  await row.getByTestId('finished-row-open').click()
  await expect(page).toHaveURL(new RegExp(`/p/${p}$`))
})
