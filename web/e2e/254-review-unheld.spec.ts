// Playwright spec 254-review-unheld (BAT-167): a ticket in review whose
// review edge names the auditor role, which nobody holds, reaches no one,
// so an admin reads on its page whom to give the role, with a link to
// Team. Once a person holds it the line is gone. With four roles nobody
// holds, the line names three and counts the fourth. Graphite dark and
// light, axe on the line.
//
// B167_SHOTS names a folder for the pictures (b167-…), dark.
import AxeBuilder from '@axe-core/playwright'
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { humanOn, want } from './support/api'
import { move } from './support/decision'
import { expect, test } from './support/fixtures'
import { newTicket, setLook, type Theme } from './support/ticket'
import { withReviewByOther } from './support/workflow'

const shots = process.env.B167_SHOTS

async function shot(page: Page, name: string) {
  if (!shots) return
  mkdirSync(shots, { recursive: true })
  await page.evaluate(() => document.fonts.ready)
  const at = `${test.info().project.name}-${page.viewportSize()!.width}`
  await page.screenshot({ path: join(shots, `b167-${name}-${at}.png`), animations: 'disabled' })
}

test('a review whose role nobody holds: the admin reads whom to give it, linked to Team, until someone holds it @webkit', async ({ leadPage: page, lead }) => {
  const cfg = want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  const edged = withReviewByOther(cfg.config)
  for (const e of edged.workflow.transitions) if (e.guards?.review_by_other) e.guards = { ...e.guards, allowed_roles: ['auditor'] }
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: cfg.config_version, config: edged }), 200, 'config.change')
  const t = await newTicket(lead.web, 'Voucher totals round to the cent', { goal: 'Voucher totals are rounded to the cent.' })
  for (const to of ['ready', 'in-progress']) want(await move(lead.web, t, to), 200, `ticket.transition to ${to}`)
  const fields = { head_revision: '5c81d2e', verification: [{ check: 'unit tests', result: 'pass', evidence: '9 of 9 passed' }] }
  want(await move(lead.web, t, 'in-review', { fields }), 200, 'ticket.transition to in-review')

  const line = page.getByTestId('review-unheld')
  for (const theme of ['dark', 'light'] as Theme[]) {
    await setLook(lead, { palette: 'graphite', theme }, { page, path: `/t/${t}` })
    await expect(page.getByTestId('ticket-state')).toContainText('review')
    if (theme === 'dark') await shot(page, 'unheld')
    await expect(line).toHaveText(
      'Nobody who can review holds the auditor role, so this review reaches no one. Give it to a person, or to an agent whose connection holds write: Team',
    )
    await expect(line.getByRole('link', { name: 'Team' })).toHaveAttribute('href', '/team?ws=PA')
    expect((await new AxeBuilder({ page }).include('[data-testid="review-unheld"]').analyze()).violations).toEqual([])
  }

  await humanOn(lead.web, 'PA', 'ann', 'member', ['auditor'])
  await page.reload()
  await expect(page.getByTestId('ticket-title')).toBeVisible()
  await expect(line).toHaveCount(0)

  const four = want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  for (const e of four.config.workflow.transitions) if (e.guards?.review_by_other) e.guards = { ...e.guards, allowed_roles: ['r1', 'r2', 'r3', 'r4'] }
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: four.config_version, config: four.config }), 200, 'config.change')
  await setLook(lead, { palette: 'graphite', theme: 'dark' }, { page, path: `/t/${t}` })
  await expect(line).toContainText('Nobody who can review holds the r1, r2, r3 or 1 more role, so this review reaches no one. Give one of them')
  await shot(page, 'unheld-more')
})
