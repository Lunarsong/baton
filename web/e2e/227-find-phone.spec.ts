// Playwright test 227 (R439; find-step plan, sections 9 and 12): the find
// step on a phone, against the real server. New ticket's Similar line under
// the title, the ticket page's Similar section, Mark as duplicate of…'s
// dialog and the duplicate's banner each fit 390 pixels with nothing
// scrolling sideways; an agent's merge is a Check row in the Dashboard, and its
// Undo… unmerges the ticket, with a reason, back to ready. On both projects:
// where the workflow has no duplicate state, the merge is refused
// duplicate_state_missing, Open Config carries the prepared change to
// Config's workflow card, Apply saves it, and the merge then goes through.
// The demo's indexed tickets are the rows: the tickets take PA-5's title.
import type { Page } from '@playwright/test'
import { agentOn, want, type WebClient } from './support/api'
import { heldTicket } from './support/claims'
import { ticketState, ticketVersion } from './support/decision'
import { expect, test } from './support/fixtures'
import { needs } from './support/needs'
import { key, newTicket, scrollsSideways } from './support/ticket'

/** PA-5's title in the demo, and a goal like its own: a ticket with both matches PA-5 strongly. */
const TAX = 'Checkout flow: apply the tax after discounts, not before'
const GOAL = { goal: 'Tax is worked out on the discounted total, and the receipt shows it so.' }

/** The element lies within the viewport's width. */
async function fitsWidth(page: Page, testid: string) {
  const b = (await page.getByTestId(testid).first().boundingBox())!
  expect(b.x).toBeGreaterThanOrEqual(0)
  expect(b.x + b.width).toBeLessThanOrEqual(page.viewportSize()!.width)
}

/** PA's config changed by edit, through config.change as an admin does. */
async function changePA(web: WebClient, edit: (c: any) => void) {
  const cfg = want(await web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  const c = structuredClone(cfg.config)
  edit(c)
  want(await web.call('PUT', '/v1/workspaces/PA/config', { expected_version: cfg.config_version, config: c }), 200, 'config.change')
}

/** Merges the open ticket page's ticket into PA-5 through Mark as duplicate of…; the dialog. */
async function mergeFromPage(page: Page) {
  const section = page.getByTestId('similar-section')
  await expect(section.locator('[data-testid="similar-row"][data-key="PA-5"]')).toBeVisible()
  await section.getByTestId('similar-merge').click()
  const dialog = page.getByTestId('merge')
  await dialog.getByTestId('merge-of').selectOption('PA-5')
  await dialog.getByTestId('merge-reason').fill('The same report as PA-5.')
  await dialog.getByTestId('merge-send').click()
  return dialog
}

test('New ticket’s line, the ticket’s Similar section, the merge dialog and the banner fit a phone @phone', async ({ leadPage: page, lead }) => {
  // New ticket: one line under the title, which opens to the rows.
  await page.goto('/w/PA/new')
  await page.getByTestId('new-ticket').getByLabel('Title').fill(TAX)
  const line = page.getByTestId('similar-line')
  await expect(line.locator('summary')).toContainText('PA-5 matches strongly')
  await line.locator('summary').click()
  await expect(line.locator('[data-testid="similar-row"][data-key="PA-5"]').getByRole('button', { name: 'Add my report to it' })).toBeInViewport()
  // The open line draws nothing over the title's hint: its box, and its
  // summary's (the focus ring and hover), start below the hint (R453).
  const hint = (await page.getByTestId('new-ticket').getByText(/of 200 characters left/).boundingBox())!
  const below = hint.y + hint.height
  expect((await line.boundingBox())!.y).toBeGreaterThanOrEqual(below)
  expect((await line.locator('summary').boundingBox())!.y).toBeGreaterThanOrEqual(below)
  expect(await scrollsSideways(page)).toBe(false)

  // The ticket's page: the Similar section, then the merge dialog.
  const t = await newTicket(lead.web, TAX, GOAL)
  await page.goto(`/t/${t}`)
  const section = page.getByTestId('similar-section')
  await expect(section.locator('[data-key="PA-5"]').getByRole('button', { name: 'Not related' })).toBeVisible()
  await fitsWidth(page, 'similar-section')
  expect(await scrollsSideways(page)).toBe(false)
  await section.getByTestId('similar-merge').click()
  const dialog = page.getByTestId('merge')
  await expect(dialog.getByRole('heading', { name: `Mark ${t} as a duplicate` })).toBeVisible()
  await fitsWidth(page, 'merge')
  await dialog.getByTestId('merge-of').selectOption('PA-5')
  await dialog.getByTestId('merge-reason').fill('The same report as PA-5.')
  await expect(dialog.getByTestId('merge-send')).toBeInViewport()
  expect(await scrollsSideways(page)).toBe(false)
  await dialog.getByTestId('merge-send').click()
  await expect(dialog).toHaveCount(0)

  // The duplicate's banner, above the title, with Unmerge… in reach.
  const banner = page.getByTestId('duplicate-banner')
  await expect(banner).toContainText(`${t} is a duplicate of PA-5: merged by lead`)
  await expect(banner.getByTestId('unmerge')).toBeInViewport()
  await fitsWidth(page, 'duplicate-banner')
  const b = (await banner.boundingBox())!
  expect(b.y + b.height).toBeLessThanOrEqual((await page.getByTestId('ticket-title').boundingBox())!.y)
  expect(await scrollsSideways(page)).toBe(false)
})

test('an agent’s merge is a Check row in the Dashboard, and Undo… unmerges it with a reason @phone', async ({ leadPage: page, lead }) => {
  await changePA(lead.web, (c) => {
    c.similar = { ...(c.similar ?? {}), agents_may_merge: true }
  })
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'claim'])
  const dup = await heldTicket(lead.web, impl, TAX)
  want(
    await impl.session.call('POST', `/v1/tickets/${dup}/duplicate`, { of: 'PA-5', reason: 'The same report as PA-5.', expected_version: await ticketVersion(lead.web, dup), idempotency_key: key('merge') }),
    200,
    'ticket.mark_duplicate by impl-1',
  )
  // The server's row first, so a missing row is told apart from a page that drops it.
  const check = ((await needs(lead.web)).sections ?? []).find((s: { section: string }) => s.section === 'check')
  expect((check?.checks ?? []).some((r: any) => r.source === 'merged' && r.ticket === dup && r.target === 'PA-5')).toBe(true)

  await page.goto('/')
  const row = page.locator('[data-testid="needs-section"][data-section="check"] [data-testid="needs-check-row"][data-source="merged"]')
  await expect(row).toContainText(`impl-1 merged ${dup} into PA-5`)
  await expect(row.getByTestId('needs-merged-undo')).toBeVisible()
  await fitsWidth(page, 'needs-merged-undo')
  expect(await scrollsSideways(page)).toBe(false)

  await row.getByTestId('needs-merged-undo').click()
  const undo = page.getByTestId('unmerge-dialog')
  await expect(undo.getByRole('heading', { name: `Unmerge ${dup}` })).toBeVisible()
  await fitsWidth(page, 'unmerge-dialog')
  await expect(undo.getByTestId('unmerge-dialog-send')).toBeDisabled()
  await undo.getByTestId('unmerge-dialog-reason').fill('Not the same report after all.')
  await expect(undo.getByTestId('unmerge-dialog-send')).toBeInViewport()
  expect(await scrollsSideways(page)).toBe(false)
  await undo.getByTestId('unmerge-dialog-send').click()
  await expect(page.getByText(`${dup} is unmerged from PA-5.`)).toBeVisible()
  await expect(undo).toHaveCount(0)
  await expect.poll(() => ticketState(lead.web, dup)).toBe('ready')
})

test('where the workflow has no duplicate state, Open Config carries the prepared change, and Apply lets the merge through', async ({ leadPage: page, lead }) => {
  await changePA(lead.web, (c) => {
    c.workflow.states = c.workflow.states.filter((s: { name: string }) => s.name !== 'duplicate')
    c.workflow.transitions = c.workflow.transitions.filter((e: { from: string[]; to: string }) => e.to !== 'duplicate' && !e.from.includes('duplicate'))
    if (c.columns) delete c.columns.duplicate
  })
  const t = await newTicket(lead.web, TAX, GOAL)
  await page.goto(`/t/${t}`)

  // The merge is refused, and the refusal offers Config.
  const dialog = await mergeFromPage(page)
  await expect(dialog).toContainText(`PA's workflow has no duplicate state, so ${t} cannot be merged.`)
  await expect(dialog).toContainText('422 duplicate_state_missing')
  // Its link leaves the dialog: the reason typed there is asked for first; the ticket picked alone is not (BAT-314).
  await dialog.getByTestId('merge-open-config').click()
  const ask = page.getByTestId('leave-discard')
  await ask.getByRole('button', { name: 'Keep editing' }).click()
  await dialog.getByTestId('merge-reason').fill('')
  await dialog.getByTestId('merge-open-config').click()
  await expect(page).toHaveURL(/\/w\/PA\/admin\/config/)

  // Config's workflow card: the prepared change as a diff, with Apply.
  const prepared = page.locator('#cfg-workflow').getByTestId('prepared-change')
  await expect(prepared).toContainText('State Duplicate added (key duplicate)')
  await expect(prepared).toContainText('Allows Duplicate → Ready')
  expect(await scrollsSideways(page)).toBe(false)
  const put = page.waitForResponse((r) => r.request().method() === 'PUT' && r.url().endsWith('/v1/workspaces/PA/config'))
  await prepared.getByTestId('prepared-apply').click()
  expect((await put).status()).toBe(200)
  await expect(page.getByText(/Config saved: version \d+\. Tickets in PA can be merged now\./)).toBeVisible()
  await expect(prepared).toHaveCount(0)
  const saved = want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  expect(saved.config.workflow.states.some((s: { name: string }) => s.name === 'duplicate')).toBe(true)

  // The merge goes through now.
  await page.goto(`/t/${t}`)
  const again = await mergeFromPage(page)
  await expect(page.getByText(`${t} is merged into PA-5.`)).toBeVisible()
  await expect(again).toHaveCount(0)
  await expect(page.getByTestId('duplicate-banner')).toContainText(`${t} is a duplicate of PA-5`)
  await expect(page.getByTestId('ticket-state')).toHaveText('Duplicate')
})
