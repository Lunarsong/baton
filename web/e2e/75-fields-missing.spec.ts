// Playwright test 75 (slice 2d plan, section 6; ticket-2d.html, "a remapped
// ticket with fields missing"): a workflow save that removes a state maps
// its tickets to a kept state, and nothing is refused or moved back. A
// ticket that lacks the fields its new state requires carries Fields
// missing on its card, in the warning's tone, until the fields are filled.
// With BATON_SCREENS set, the card and the ticket are captured in each look
// beside the drawn frame.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import type { Page } from '@playwright/test'
import { want } from './support/api'
import { config } from './support/approve'
import { move } from './support/decision'
import { boardReady, card, expect, showColumn, test, type Lead } from './support/fixtures'
import { LOOKS, lookName, newTicket, openTicket, setLook } from './support/ticket'

/**
 * Adds QA before In review and moves a new ticket into it, then removes QA
 * with its tickets mapped to In review, which requires head_revision and
 * verification: the ticket has neither.
 */
async function remappedIntoReview(lead: Lead, title: string): Promise<string> {
  const before = await config(lead.web)
  const review = before.config.workflow.states.find((s: any) => s.name === 'in-review')
  expect(review?.required_fields).toEqual(['head_revision', 'verification'])
  const withQA = structuredClone(before.config)
  withQA.workflow.states.splice(withQA.workflow.states.findIndex((s: any) => s.name === 'in-review'), 0, { name: 'qa', category: 'active', label: 'QA' })
  withQA.workflow.transitions.push({ from: [withQA.workflow.initial], to: 'qa' })
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: before.config_version, config: withQA }), 200, 'config.change')
  const t = await newTicket(lead.web, title)
  want(await move(lead.web, t, 'qa'), 200, 'ticket.transition')
  const mid = await config(lead.web)
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: mid.config_version, config: before.config, state_map: { qa: 'in-review' } }), 200, 'config.change')
  return t
}

async function openBoardAt(page: Page, t: string) {
  await boardReady(page)
  await showColumn(page, 'in-review')
  await card(page, t).scrollIntoViewIfNeeded()
}

test('a ticket a workflow save maps into a state without its required fields shows Fields missing until they are filled @webkit', async ({ leadPage: page, lead }) => {
  const t = await remappedIntoReview(lead, 'Refund rules for gift cards')
  const got = want(await lead.web.call('GET', `/v1/tickets/${t}`), 200, 'ticket.get').ticket
  expect(got.state).toBe('in-review')

  await page.goto('/w/PA/board')
  await openBoardAt(page, t)
  const mark = card(page, t).getByTestId('card-fields-missing')
  await expect(mark).toHaveText('Fields missing')
  await expect(mark).toHaveAttribute('title', 'Fields its state requires are empty')

  // The ticket's own notice under its header (R189, FM-1): the fields, who
  // moved it, from which state and in which version, and Fill them in,
  // which opens the Edit form.
  const { config_version: v } = await config(lead.web)
  await openTicket(page, t)
  const notice = page.getByTestId('fields-missing')
  await expect(notice).toContainText(
    // The removed state by the label the remap entry kept (R190).
    new RegExp(`^Fields missing: In review asks for head_revision and verification, and ${t} has neither\\. \\S+ moved it here from QA when QA was removed, in version ${v} of the workflow\\.`),
  )
  await expect(page.getByTestId('fields-unset')).toContainText('head revision (required in In review)')
  // The second line is the notice's muted fix line, as drawn (ticket-2d.html).
  const muted = await page.evaluate(() => {
    const p = document.body.appendChild(document.createElement('p'))
    p.style.color = 'var(--text-muted)'
    const c = getComputedStyle(p).color
    p.remove()
    return c
  })
  await expect(notice.getByText(/^Fill them in; the card shows/)).toHaveCSS('color', muted)
  const head = await page.getByTestId('ticket-head').boundingBox()
  const box = await notice.boundingBox()
  expect(box!.y).toBeGreaterThanOrEqual(head!.y + head!.height - 1)
  await notice.getByTestId('fields-missing-fill').click()
  await expect(page.getByRole('dialog', { name: `Edit ${t}` })).toBeVisible()
  await page.keyboard.press('Escape')

  // Filled in, the notice goes while the page is open, and the mark goes.
  want(await lead.web.call('PATCH', `/v1/tickets/${t}`, { expected_version: got.version, fields: { head_revision: 'a1b2c3d4', verification: [{ check: 'unit tests', result: 'pass', evidence: 'go test ./... ok' }] } }), 200, 'ticket.update')
  await expect(notice).toHaveCount(0)
  await page.goto('/w/PA/board')
  await openBoardAt(page, t)
  await expect(card(page, t)).toBeVisible()
  await expect(mark).toHaveCount(0)
})

const out = process.env.BATON_SCREENS
const mock = (look: { palette: string; theme: string }) => `file://${fileURLToPath(new URL('../../docs/design/blend/ticket-2d.html', import.meta.url))}?p=${look.palette === 'graphite' ? 'b' : 'c'}&t=${look.theme}`

for (const look of LOOKS) {
  const theme = lookName(look)
  test(`a remapped ticket with fields missing beside the drawn frame, ${theme} @webkit`, async ({ leadPage: page, lead, browser }, info) => {
    test.skip(!out, 'captures run with BATON_SCREENS')
    test.setTimeout(90_000)
    const dir = join(out!, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    const phone = info.project.name.includes('phone')
    const drawn = await browser.newPage({ viewport: page.viewportSize()!, deviceScaleFactor: phone ? 3 : 1 })
    await drawn.goto(mock(look))
    await drawn.waitForTimeout(300)
    await drawn.locator('section[aria-label="Mock-up: a remapped ticket with fields missing"]').screenshot({ path: join(dir, '20-mock-fields-missing.png') })
    await drawn.close()
    const t = await remappedIntoReview(lead, 'Refund rules for gift cards')
    await setLook(lead, look, { page, path: '/w/PA/board' })
    await openBoardAt(page, t)
    await expect(card(page, t).getByTestId('card-fields-missing')).toBeVisible()
    await page.waitForTimeout(200)
    await page.screenshot({ path: join(dir, '28-fields-missing-board.png') })
    await openTicket(page, t)
    await page.waitForTimeout(200)
    await page.screenshot({ path: join(dir, '29-fields-missing-ticket.png'), fullPage: true })
  })
}
