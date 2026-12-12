// Playwright test 265: a workspace that opens Approve to agents (its edge
// awaiting-approval → approved is no longer human-only; Reject still is).
// The approval card's blue button is still Review and approve, and Reject
// is a separate quiet button that asks for its reason. The Dashboard's row
// opened in place says the same, and Approve selected approves: none of
// them sends the ticket back.
//
// APPROVE_SHOTS names a folder for the card's pictures, at 1280 and 390.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { want } from './support/api'
import { config } from './support/approve'
import { expect, test } from './support/fixtures'
import { goalTicket, toApproval } from './support/needs'
import { key as idemKey } from './support/ticket'

test.use({ demo: false })

async function picture(page: Page, name: string) {
  const dir = process.env.APPROVE_SHOTS
  if (!dir) return
  mkdirSync(dir, { recursive: true })
  await page.evaluate(() => document.fonts.ready)
  await page.screenshot({ path: join(dir, `${name}-${page.viewportSize()!.width}.png`), animations: 'disabled' })
}

test('with Approve open to agents, the blue button is Review and approve and Reject is a separate button; Approve selected approves', async ({ lead, leadPage: page }) => {
  test.setTimeout(180_000)
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const c = await config(lead.web)
  const cfg = structuredClone(c.config)
  for (const e of cfg.workflow.transitions) {
    if (e.label === 'approve') e.guards = { ...(e.guards ?? {}), human_only: false }
  }
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { idempotency_key: idemKey('cfg'), expected_version: c.config_version, config: cfg }), 200, 'config.change')
  const k = await goalTicket(lead.web, 'Gift card codes at checkout')
  await toApproval(lead.web, k)
  const k2 = await goalTicket(lead.web, 'Receipts list the tax number')
  await toApproval(lead.web, k2)

  // The ticket page's card.
  await page.goto(`/t/${k}`)
  const card = page.getByTestId('approval-call')
  const review = card.getByTestId('approval-review')
  await expect(card).toBeVisible()
  await picture(page, 'ticket')
  await expect(review).toHaveText('Review and approve')
  await expect(review).toHaveAttribute('data-variant', 'primary')
  await expect(review).toHaveAttribute('data-to', 'approved')
  const back = card.getByTestId('approval-send-back')
  await expect(back).toHaveText('Reject…')
  await expect(back).not.toHaveAttribute('data-variant', 'primary')
  await expect(card.locator('[data-variant="primary"]')).toHaveCount(1)

  // Reject… opens the review step asking why, and the blue button there approves.
  await back.click()
  const sheet = page.getByTestId('review-sheet')
  await expect(sheet.getByTestId('review-reason')).toBeVisible()
  await expect(sheet.getByTestId('review-reject-send')).toHaveText('Reject')
  await sheet.getByTestId('review-cancel-reject').click()
  await expect(sheet.getByTestId('review-approve')).toHaveText('Approve')
  await expect(sheet.getByTestId('review-approve')).toHaveAttribute('data-to', 'approved')
  await page.keyboard.press('Escape')

  // The Dashboard's row, opened in place.
  await page.goto('/')
  const sec = page.locator('[data-testid="needs-section"][data-section="approve"]')
  const row = sec.locator(`li[data-ticket="${k}"][data-open-id]`)
  await row.getByTestId('needs-row-link').click()
  const open = row.getByTestId('approval-call')
  await expect(open).toBeVisible()
  await picture(page, 'dashboard')
  await expect(open.getByTestId('approval-review')).toHaveText('Review and approve')
  await expect(open.getByTestId('approval-review')).toHaveAttribute('data-variant', 'primary')
  await expect(open.getByTestId('approval-send-back')).toHaveText('Reject…')

  // Approve selected approves the ticket: it never sends it back.
  await sec.getByLabel(`Select ${k2}`).focus()
  await page.keyboard.press('Space')
  await expect(sec.getByLabel(`Select ${k2}`)).toBeChecked()
  await sec.getByTestId('approve-selected').click()
  await page.getByTestId('approve-confirm-go').click()
  await expect(sec.getByTestId('approve-result')).toContainText('Approved 1.')
  expect(want(await lead.web.call('GET', `/v1/tickets/${k2}`), 200, 'ticket.get').ticket.state).toBe('approved')
  expect(want(await lead.web.call('GET', `/v1/tickets/${k}`), 200, 'ticket.get').ticket.state).toBe('awaiting-approval')
})
