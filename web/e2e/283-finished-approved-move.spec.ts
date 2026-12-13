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
import { agentOn, want } from './support/api'
import { config, propose } from './support/approve'
import { move, ticketState, ticketVersion } from './support/decision'
import { expect, test } from './support/fixtures'
import { key as idemKey, newTicket } from './support/ticket'

test.use({ demo: false })

async function picture(page: Page, name: string) {
  const dir = process.env.C2FOLD_SHOTS
  if (!dir) return
  mkdirSync(dir, { recursive: true })
  await page.evaluate(() => document.fonts.ready)
  await page.screenshot({ path: join(dir, `${name}-${page.viewportSize()!.width}.png`), animations: 'disabled', fullPage: true })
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
