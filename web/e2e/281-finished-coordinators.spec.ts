// Finished lists what coordinators did in the viewer's place (the owner's
// BAT-D54 C, l3/shots/C-finished-*): one list by day with the filter All /
// Approved by review / By coordinators (by= in the URL), a Done by column
// with the coordinator's chip, each row's what-and-why, and each row's own
// undo. Restore sends the arc page's dialog and the project lands where it
// was dropped from (restore_to); Override opens the decision.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { config } from './support/approve'
import { newArc } from './support/arcs'
import { answer, claimMove, move, raise, ticketState } from './support/decision'
import { expect, test } from './support/fixtures'
import { key as idemKey } from './support/ticket'

test.use({ demo: false })

async function picture(page: Page, name: string) {
  const dir = process.env.L3B_SHOTS
  if (!dir) return
  mkdirSync(dir, { recursive: true })
  await page.evaluate(() => document.fonts.ready)
  await page.screenshot({ path: join(dir, `${name}-${page.viewportSize()!.width}.png`), animations: 'disabled', fullPage: true })
}

test("Finished lists a coordinator's acts with their own undo, and Restore lands in restore_to", async ({ lead, leadPage: page }) => {
  test.setTimeout(240_000)
  const phone = (page.viewportSize()?.width ?? 1280) < 700
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'decide'])
  const coord = await agentOn(lead.web, 'PA', 'lead-coord', 'box-k', 'planner', ['read', 'write', 'claim', 'decide', 'arcs'])
  const c = await config(lead.web)
  want(
    await lead.web.call('PUT', '/v1/workspaces/PA/config', { idempotency_key: idemKey('cfg'), expected_version: c.config_version, config: { ...c.config, coordinators: { agents: ['lead-coord'] } } }),
    200,
    'config.change names lead-coord',
  )
  const asked = await raise(impl.session, { question: 'Which currency does the balance show abroad?', addressee: 'lead', kind: 'scope' })
  want(await answer(coord.session, asked.key, { kind: 'option', option: 'B' }), 201, 'the coordinator answers')
  const arc = await newArc(lead.web, 'Search that forgives typos')
  want(await move(lead.web, arc, 'to-shape'), 200, 'shape this')
  want(await claimMove(coord.session, arc, 'shaping'), 200, 'claim and shape')
  want(await move(coord.session, arc, 'dropped', { reason: 'no budget this quarter' }), 200, 'the coordinator drops it')

  await page.goto('/?view=finished&by=coordinators')
  const list = page.getByTestId('finished')
  await expect(list.getByTestId('finished-filter').getByRole('tab', { selected: true })).toHaveText(/By coordinators\s*2/)
  const dropped = list.getByTestId('finished-row').filter({ hasText: arc })
  await expect(dropped.getByTestId('finished-line')).toContainText('Dropped: no budget this quarter')
  if (!phone) await expect(dropped.getByTestId('finished-by')).toHaveText(/lead-coord\s*coordinator/)
  else await expect(dropped.getByTestId('coord-chip')).toBeVisible()
  const decided = list.getByTestId('finished-row').filter({ hasText: asked.key })
  await expect(decided.getByTestId('finished-line')).toContainText('Answered: Option B, Gift card first')
  await expect(decided.getByTestId('finished-row-override')).toHaveAttribute('href', `/d/${asked.key}`)
  await picture(page, 'finished')

  // Approved by review keeps none of them; All keeps both.
  await list.getByTestId('finished-filter').getByRole('tab', { name: /Approved by review/ }).click()
  await expect(page).toHaveURL(/by=review/)
  await expect(list.getByTestId('finished-row')).toHaveCount(0)
  await list.getByTestId('finished-filter').getByRole('tab', { name: /^All/ }).click()
  await expect(list.getByTestId('finished-row')).toHaveCount(2)

  // Restore: the arc page's dialog, sent; the project lands in Shaping.
  await dropped.getByTestId('finished-row-restore').click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toContainText(`Restore ${arc} to Shaping?`)
  await picture(page, 'finished-dialog')
  await dialog.locator('textarea').fill('The budget came back.')
  await dialog.getByTestId('arc-move-confirm').click()
  await expect(dialog).toBeHidden()
  await expect.poll(() => ticketState(lead.web, arc)).toBe('shaping')
  // The row stays, its undo now Open: what the drop did no longer stands.
  await expect(dropped.getByTestId('finished-row-open')).toHaveText(`Open ${arc}`)
})
