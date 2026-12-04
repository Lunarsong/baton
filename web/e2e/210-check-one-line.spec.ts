// Playwright test 210 (hotfix batch 37a, BAT-181, R403): Check shows one
// line per ticket, then per agent and situation. impl-1, lead's agent,
// handed off and released five tickets assigned to it, left in In
// progress, as a workspace whose release moves nothing back (its
// release_moves_back off) leaves them; docs-1, lead's too, left one more
// alone there. The world is
// shifted back 26 hours in the database, since both the hand-off's and the
// stale wait are a day: impl-1's five are one line, with Show and its own
// Acknowledge, and docs-1's one ticket is its own row, "nobody is working
// on it". On a phone Show and Acknowledge sit under the line's words.
import type { Page } from '@playwright/test'
import { want, agentOn, type WebClient } from './support/api'
import { config } from './support/approve'
import { heldTicket } from './support/claims'
import { move } from './support/decision'
import { expect, test } from './support/fixtures'
import { assign } from './support/needs'
import type { Baton } from './support/server'
import { newTicket, writeDb } from './support/ticket'

test.use({ demo: false })

const IMPL = ['Retry failed uploads once', 'Show the export’s progress', 'Round invoice totals per line', 'Let support void a gift card', 'Email a receipt after a refund']
const SHIFT = 26 * 3600_000

/** Project A: impl-1's five hand-offs and docs-1's one ticket left alone, all 26 h ago. */
async function world(lead: WebClient, baton: Baton) {
  want(await lead.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const cfg = await config(lead)
  want(await lead.call('PUT', '/v1/workspaces/PA/config', { expected_version: cfg.config_version, config: { ...cfg.config, release_moves_back: false } }), 200, 'config.change release_moves_back off')
  const impl = await agentOn(lead, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'claim'])
  await agentOn(lead, 'PA', 'docs-1', 'box-b', 'implementer', ['read', 'write', 'claim'])
  const keys: string[] = []
  for (const [i, t] of IMPL.entries()) {
    const k = await heldTicket(lead, impl, t, ['impl-1'])
    const r = await impl.session.call('POST', `/v1/tickets/${k}/handoff`, { stopped_at: `Stopped after the first pass at ${t.toLowerCase()}.`, release: true, idempotency_key: `ho-${i}` })
    if (![200, 201].includes(r.status)) throw new Error(`handoff.write ${k}: ${r.status} ${JSON.stringify(r.body)}`)
    keys.push(k)
  }
  const other = await newTicket(lead, 'Tidy the onboarding copy', { goal: 'The copy reads well to new users.' })
  await assign(lead, other, ['docs-1'])
  want(await move(lead, other, 'ready'), 200, 'ticket.transition ready')
  want(await move(lead, other, 'in-progress'), 200, 'ticket.transition in-progress')
  const W = `(SELECT id FROM workspace WHERE key = 'PA')`
  const D = SHIFT
  await writeDb(
    baton,
    [
      `UPDATE ticket SET state_entered_at = state_entered_at - ${D}, created_at = created_at - ${D}, updated_at = updated_at - ${D} WHERE workspace_id = ${W};`,
      `UPDATE entry SET created_at = created_at - ${D}, updated_at = updated_at - ${D} WHERE workspace_id = ${W};`,
      `UPDATE summary SET edited_at = edited_at - ${D}, created_at = created_at - ${D}, updated_at = updated_at - ${D} WHERE workspace_id = ${W};`,
      `UPDATE claim SET taken_at = taken_at - ${D}, renewed_at = renewed_at - ${D}, expires_at = expires_at - ${D}, ended_at = ended_at - ${D}, progress_at = progress_at - ${D} WHERE workspace_id = ${W};`,
    ].join('\n'),
  )
  return { keys, other }
}

const check = (page: Page) => page.locator('[data-testid="needs-section"][data-section="check"]')

test('impl-1’s five hand-offs are one Check line: Show opens them, and acknowledging it leaves docs-1’s row', async ({ lead, leadPage: page, baton }, info) => {
  const { keys, other } = await world(lead.web, baton)
  await page.goto('/')
  const sec = check(page)
  await expect(sec).toHaveAttribute('data-count', '2')
  await expect(sec.getByTestId('needs-section-count')).toHaveText('2')
  const rows = sec.getByTestId('needs-check-row')
  await expect(rows).toHaveCount(2)
  await expect(sec.getByTestId('needs-more')).toHaveCount(0)

  const line = rows.filter({ hasText: 'impl-1 handed off 5 tickets that nobody picked up' })
  await expect(line).toHaveAttribute('data-count', '5')
  await expect(line.getByTestId('needs-row-why')).toHaveText('Not moved for a day; nobody is working on them')
  await expect(line).toContainText('you can pick them up, move them or reassign them')
  await expect(line).not.toContainText('5 times')
  const alone = rows.filter({ has: page.getByRole('link', { name: `${other} ${other} has not changed in 1 day` }) })
  await expect(alone.getByTestId('needs-row-why')).toHaveText('assigned to docs-1, and nobody is working on it')
  await expect(alone).toContainText(`you can ask docs-1 or pick it up, on ${other}`)

  // Show and Acknowledge: right of the words at 1280, under them on a phone.
  const show = line.getByRole('button', { name: 'Show the 5 tickets' })
  const ack = line.getByRole('button', { name: 'Acknowledge the 5 tickets' })
  // Show is the design's plain muted words, not an underlined link.
  await expect(show).toHaveCSS('text-decoration-line', 'none')
  const why = (await line.getByTestId('needs-row-why').boundingBox())!
  const at = (await ack.boundingBox())!
  if (info.project.name === 'phone') expect(at.y).toBeGreaterThan(why.y + why.height - 1)
  else expect(at.x).toBeGreaterThan(why.x + why.width)

  await show.click()
  const tickets = sec.getByTestId('needs-group-ticket')
  await expect(tickets).toHaveCount(5)
  for (const [i, k] of keys.entries()) {
    const t = tickets.nth(i)
    await expect(t).toHaveAttribute('data-key', k)
    await expect(t.getByRole('link')).toHaveText(`${k}${IMPL[i]}`)
    await expect(t.getByTestId('needs-row-meta')).toHaveText('In progresshanded off a day ago')
  }
  await expect(line.getByRole('button', { name: 'Hide the 5 tickets' })).toHaveAttribute('aria-expanded', 'true')
  await tickets.nth(0).getByRole('link').click()
  await expect(page).toHaveURL(new RegExp(`/t/${keys[0]}$`))
  await page.goBack()

  // Acknowledging the line leaves docs-1's row, and the count says 1.
  await sec.getByTestId('needs-check-row').filter({ hasText: 'impl-1 handed off 5 tickets' }).getByRole('button', { name: 'Acknowledge the 5 tickets' }).click()
  await expect(sec).toHaveAttribute('data-count', '1')
  await expect(sec.getByTestId('needs-check-row')).toHaveCount(1)
  await expect(sec.getByTestId('needs-check-row')).toContainText(`${other} has not changed in 1 day`)
  // The focus moves to the line before it, docs-1's, and the page's status
  // region says what was acknowledged.
  await expect(sec.getByTestId('needs-check-row').locator(':focus')).toHaveCount(1)
  await expect(page.getByTestId('needs-said')).toHaveText('Acknowledged: impl-1 handed off 5 tickets that nobody picked up.')
  await page.reload()
  await expect(check(page)).toHaveAttribute('data-count', '1')
})
