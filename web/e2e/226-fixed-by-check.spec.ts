// Playwright test 226 (find-step plan, sections 6 and 9): a ticket another
// ticket's work may have fixed. An agent links a ticket fixed-by its own,
// with the reason it gives; when the fixer reaches done, the fixed ticket's
// person (here the workspace's admin, as the ticket has no assignee) has a
// Check row in the Dashboard, "PA-7 is done and may have fixed PA-12", with
// Close… and Not fixed. Not fixed removes the link, and its note's Undo adds
// it back with the agent's reason; Close… opens the move
// dialog with its reason set to "Fixed by PA-7", and the move carries it.
// The links line reads "fixed by PA-7" on the fixed ticket and "fixes
// PA-12" on its fixer. Three tickets of one fixer are one line, "PA-7 is
// done and may have fixed 3 tickets", whose Show lists each with its own
// Close… and Not fixed. Real server, no page.route; desktop and phone.
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { agentOn, want, type WebClient } from './support/api'
import { move, ticketState } from './support/decision'
import { expect, test } from './support/fixtures'
import { needs } from './support/needs'
import { key, newTicket, scrollsSideways } from './support/ticket'

/** PA's workflow with a move from backlog to done that needs nothing, so a fixer reaches done in one move. */
async function doneInOneMove(web: WebClient) {
  const cfg = want(await web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  const c = structuredClone(cfg.config)
  for (const st of c.workflow.states) {
    if (st.name !== 'done') continue
    delete st.required_fields
    delete st.required_one_of
  }
  c.workflow.transitions.push({ from: ['backlog'], to: 'done' })
  want(await web.call('PUT', '/v1/workspaces/PA/config', { idempotency_key: key('config'), expected_version: cfg.config_version, config: c }), 200, 'config.change')
}

const WHY = 'It writes the last row the export dropped.'

/** impl-1 links n new tickets fixed-by a new fixer, each with its reason; then the fixer moves to done. */
async function fixedBy(web: WebClient, n: number): Promise<{ fixer: string; fixed: string[] }> {
  await doneInOneMove(web)
  const impl = await agentOn(web, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write'])
  const fixer = await newTicket(web, 'Export: write every row, the last one too')
  const fixed: string[] = []
  for (let i = 0; i < n; i++) {
    const t = await newTicket(web, `Report ${i + 1}: the export misses its last row`)
    want(await impl.session.call('POST', `/v1/tickets/${t}/links`, { kind: 'fixed-by', target: fixer, reason: WHY, idempotency_key: key('fixed-by') }), 201, 'link.add fixed-by by impl-1')
    fixed.push(t)
  }
  want(await move(web, fixer, 'done'), 200, 'ticket.transition to done')
  return { fixer, fixed }
}

/** The Dashboard's Check rows of source fixed_by: a ticket's row, or a fixer's line with data-group. */
function fixedRows(page: Page) {
  return page.locator('[data-testid="needs-section"][data-section="check"] [data-testid="needs-check-row"][data-source="fixed_by"]')
}

test('an agent links fixed-by with a reason; once the fixer is done, the fixed ticket’s person has the Check row, and Not fixed removes the link', async ({ leadPage: page, lead }) => {
  const { fixer, fixed } = await fixedBy(lead.web, 1)
  const t = fixed[0]
  const added = want(await lead.web.call('GET', `/v1/workspaces/PA/events?ticket=${t}&types=link.added&full=true`), 200, 'event.read')
  expect(added.events.some((e: any) => e.data?.kind === 'fixed-by' && e.data?.reason === WHY)).toBe(true)
  const link = (want(await lead.web.call('GET', `/v1/tickets/${t}/links`), 200, 'link.list').links ?? []).find((l: any) => l.ticket === fixer)
  // The server's row first, so a missing row is told apart from a page that drops it.
  const check = ((await needs(lead.web)).sections ?? []).find((s: { section: string }) => s.section === 'check')
  expect((check?.checks ?? []).some((r: any) => r.source === 'fixed_by' && r.ticket === t && r.target === fixer && r.object === link?.id)).toBe(true)

  await page.goto('/')
  const row = fixedRows(page)
  await expect(row).toHaveCount(1)
  await expect(row).toContainText(`${fixer} is done and may have fixed ${t}`)
  await expect(row.getByRole('link').first()).toHaveAttribute('href', `/t/${t}`)
  await expect(row.getByTestId('needs-fixed-close')).toBeVisible()
  await expect(row.getByTestId('needs-fixed-not')).toBeVisible()
  expect(await scrollsSideways(page)).toBe(false)
  expect((await new AxeBuilder({ page }).include('[data-testid="needs-check-row"][data-source="fixed_by"]').analyze()).violations).toEqual([])

  await row.getByTestId('needs-fixed-not').click()
  await expect(page.getByText(`${t} is not linked as fixed by ${fixer} now.`)).toBeVisible()
  await expect(row).toHaveCount(0)
  const left = want(await lead.web.call('GET', `/v1/tickets/${t}/links`), 200, 'link.list').links ?? []
  expect(left.filter((l: any) => !l.removed && l.ticket === fixer)).toEqual([])
  expect(await ticketState(lead.web, t)).toBe('backlog')

  // The note's Undo adds the link back, with the reason impl-1 gave.
  await page.getByTestId('toast-undo').click()
  await expect(page.getByText(`${t} is linked as fixed by ${fixer} again.`)).toBeVisible()
  const back = want(await lead.web.call('GET', `/v1/tickets/${t}/links`), 200, 'link.list').links ?? []
  expect(back.filter((l: any) => !l.removed && l.ticket === fixer && l.kind === 'fixed-by')).toHaveLength(1)
  const again = want(await lead.web.call('GET', `/v1/workspaces/PA/events?ticket=${t}&types=link.added&full=true`), 200, 'event.read')
  expect(again.events.filter((e: any) => e.data?.kind === 'fixed-by' && e.data?.reason === WHY)).toHaveLength(2)
})

test('the links line reads “fixed by” on the fixed ticket and “fixes” on its fixer; Close… opens the move dialog with “Fixed by …”, and the move carries it', async ({ leadPage: page, lead }) => {
  const { fixer, fixed } = await fixedBy(lead.web, 1)
  const t = fixed[0]
  await page.goto(`/t/${t}`)
  await expect(page.getByTestId('links-line').locator('[data-testid="link-ticket"][data-kind="fixed-by"]')).toHaveText(`fixed by ${fixer}`)
  await page.goto(`/t/${fixer}`)
  await expect(page.getByTestId('links-line').locator('[data-testid="link-ticket"][data-kind="fixed-by"]')).toHaveText(`fixes ${t}`)

  await page.goto('/')
  const row = fixedRows(page)
  await row.getByTestId('needs-fixed-close').click()
  const dialog = page.locator('dialog[open]').filter({ hasText: `Move ${t}` })
  await expect(dialog.getByTestId('move-reason')).toHaveValue(`Fixed by ${fixer}`)
  await expect(dialog.locator('[data-item="done"]')).toBeFocused()
  expect(await scrollsSideways(page)).toBe(false)
  await dialog.locator('[data-item="done"]').click()
  await expect(dialog).toHaveCount(0)
  await expect.poll(() => ticketState(lead.web, t)).toBe('done')
  const moved = want(await lead.web.call('GET', `/v1/workspaces/PA/events?ticket=${t}&types=ticket.transitioned&full=true`), 200, 'event.read')
  expect(moved.events.some((e: any) => e.data?.to === 'done' && e.data?.reason === `Fixed by ${fixer}`)).toBe(true)
  // A done fixed ticket's row leaves.
  await expect(row).toHaveCount(0)
})

test('three tickets of one done fixer are one line, and Show lists each with Close… and Not fixed', async ({ leadPage: page, lead }) => {
  const { fixer, fixed } = await fixedBy(lead.web, 3)
  await page.goto('/')
  const line = fixedRows(page).and(page.locator('[data-group]'))
  await expect(line).toHaveCount(1)
  await expect(line).toContainText(`${fixer} is done and may have fixed 3 tickets`)
  await line.getByTestId('needs-group-show').click()
  const rows = page.getByTestId('needs-group-tickets').getByTestId('needs-group-ticket')
  await expect(rows).toHaveCount(3)
  expect((await rows.evaluateAll((els) => els.map((e) => e.getAttribute('data-key')))).sort()).toEqual([...fixed].sort())
  for (const t of fixed) {
    const r = rows.and(page.locator(`[data-key="${t}"]`))
    await expect(r).toContainText(`${fixer} is done and may have fixed ${t}`)
    await expect(r.getByTestId('needs-fixed-close')).toBeVisible()
    await expect(r.getByTestId('needs-fixed-not')).toBeVisible()
  }
  expect(await scrollsSideways(page)).toBe(false)

  // Not fixed on one: the line stands for the other two.
  await rows.and(page.locator(`[data-key="${fixed[1]}"]`)).getByTestId('needs-fixed-not').click()
  await expect(line).toContainText(`${fixer} is done and may have fixed 2 tickets`)
})
