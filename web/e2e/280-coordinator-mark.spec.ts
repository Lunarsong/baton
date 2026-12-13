// Playwright test 280: the coordinator's mark on the people's side (the
// owner's BAT-D55 A and D56 B). PA names lead-coord its coordinator.
// - Decide and Approve rows it may take carry the quiet line "lead-coord
//   may answer this too", with the grey chip.
// - Its answer carries the chip on the decision's page, and the bell draws
//   the chip after its name.
// - Team gives it the grey chip.
// - A project it dropped shows the band under the state strip: who, when
//   and why, Restore to the state it was dropped from, and Restore
//   elsewhere for people.
//
// L3B_SHOTS names a folder for the pictures, at 1280 and 390.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { agentOn, humanOn, want } from './support/api'
import { config } from './support/approve'
import { newArc } from './support/arcs'
import { answer, claimMove, move, raise } from './support/decision'
import { expect, test } from './support/fixtures'
import { goalTicket, toApproval } from './support/needs'
import { key as idemKey } from './support/ticket'

test.use({ demo: false })

async function picture(page: Page, name: string) {
  const dir = process.env.L3B_SHOTS
  if (!dir) return
  mkdirSync(dir, { recursive: true })
  await page.evaluate(() => document.fonts.ready)
  await page.screenshot({ path: join(dir, `${name}-${page.viewportSize()!.width}.png`), animations: 'disabled' })
}

test('a coordinator is marked where it may act and where it acted for people', async ({ lead, leadPage: page, baton, context }) => {
  test.setTimeout(240_000)
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'decide'])
  const coord = await agentOn(lead.web, 'PA', 'lead-coord', 'box-k', 'planner', ['read', 'write', 'claim', 'decide', 'arcs'])
  const c = await config(lead.web)
  want(
    await lead.web.call('PUT', '/v1/workspaces/PA/config', { idempotency_key: idemKey('cfg'), expected_version: c.config_version, config: { ...c.config, coordinators: { agents: ['lead-coord'] } } }),
    200,
    'config.change names lead-coord',
  )

  // Decide and Approve: the quiet line on rows it may take.
  const asked = await raise(impl.session, { question: 'Which currency does the balance show abroad?', addressee: 'lead', kind: 'scope' })
  const second = await raise(impl.session, { question: 'Should a partial refund go back to the gift card first?', addressee: 'lead', kind: 'scope' })
  const t = await goalTicket(lead.web, 'Checkout flow: fit the payment step on small screens')
  await toApproval(lead.web, t)
  await page.goto('/')
  const decide = page.getByTestId('needs-row').filter({ hasText: 'Should a partial refund' })
  await expect(decide.getByTestId('needs-may-take')).toHaveText('coordinator lead-coord may answer this too')
  await expect(page.getByTestId('needs-row').filter({ hasText: 'fit the payment step' }).getByTestId('needs-may-take')).toHaveText('coordinator lead-coord may approve this too')
  await picture(page, 'dash')

  // Its answer for people: the chip on the decision's page and in the bell.
  want(await answer(coord.session, asked.key, { kind: 'option', option: 'B' }), 201, 'the coordinator answers')
  await page.goto(`/d/${asked.key}`)
  const ans = page.getByTestId('decision-answers')
  await expect(ans.getByTestId('answer-coord')).toHaveText('coordinator')
  await expect(ans.getByTestId('answer-coord-line')).toContainText('A coordinator answered in your place')
  await picture(page, 'decision')
  // A viewer the page offers no override sees the chip, never the line.
  const vic = await humanOn(lead.web, 'PA', 'vic', 'viewer')
  await context.clearCookies()
  await context.addCookies([vic.browserCookie(baton.url)])
  await page.goto(`/d/${asked.key}`)
  await expect(ans.getByTestId('answer-coord')).toHaveText('coordinator')
  await expect.soft(ans.getByTestId('answer-coord-line')).toHaveCount(0)
  await context.clearCookies()
  await context.addCookies([lead.web.browserCookie(baton.url)])
  await page.goto(`/d/${asked.key}`)
  await expect(ans.getByTestId('answer-coord-line')).toBeVisible()
  await page.getByTestId('bell').click()
  const row = page.getByTestId('bell-row').filter({ hasText: asked.key })
  await expect(row.getByTestId('coord-chip')).toHaveText('coordinator')
  await expect(row).not.toContainText('(coordinator)')
  await picture(page, 'bell')
  await page.keyboard.press('Escape')
  void second

  // Team: the grey chip on its row.
  await page.goto('/team')
  await expect(page.getByRole('row').filter({ hasText: 'lead-coord' }).getByTestId('coord-chip')).toBeVisible()
  // An agent holding Admin: the amber chip; a coordinator without Admin has none.
  want(await lead.web.call('POST', '/v1/agents', { handle: 'ops-bot' }), 201, 'agent.create ops-bot')
  want(await lead.web.call('POST', '/v1/workspaces/PA/members', { handle: 'ops-bot', access: 'admin', roles: ['planner'] }), 201, 'member.add ops-bot as admin')
  await page.reload()
  await expect.soft(page.getByRole('row').filter({ hasText: 'ops-bot' }).getByTestId('admin-chip')).toHaveText('Admin')
  await expect(page.getByRole('row').filter({ hasText: 'lead-coord' }).getByTestId('admin-chip')).toHaveCount(0)
  await picture(page, 'team')

  // A project it dropped from Shaping: the band and its way back.
  const arc = await newArc(lead.web, 'Search that forgives typos')
  want(await move(lead.web, arc, 'to-shape'), 200, 'shape this')
  want(await claimMove(coord.session, arc, 'shaping'), 200, 'claim and shape')
  want(await move(coord.session, arc, 'dropped', { reason: 'no budget this quarter' }), 200, 'the coordinator drops it')
  await page.goto(`/t/${arc}`)
  const band = page.getByTestId('arc-dropped-band')
  await expect(band.getByTestId('arc-dropped-title')).toHaveText(/^Dropped .+ by lead-coord \(coordinator\): no budget this quarter$/)
  await expect(band.getByTestId('arc-restore')).toHaveText(/Restore to Shaping/)
  await expect(band.getByTestId("arc-restore-elsewhere")).toBeVisible()
  await expect(band.getByText("people only", { exact: true })).toBeVisible()
  await picture(page, 'arc')
  await band.getByTestId('arc-restore').click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toContainText(`Restore ${arc} to Shaping?`)
  await expect(dialog).toContainText('stay ended')
  await picture(page, 'dialog')
})
