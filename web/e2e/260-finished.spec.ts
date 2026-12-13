// Playwright test 260 (BAT-249): Approve by review, end to end. lead turns
// it on in Config's card (the switch, its amber line, Save asks first).
// impl-1 works three tickets; rev-2, who held no claim, reviews each READY
// before impl-1 sends it for approval, so each is approved by review. The
// Dashboard's Finished tab lists the three, its count apart from the
// Dashboard's count. Select all, then one row unticked: Send back selected
// asks for one reason and sends back the two chosen only; the result line
// says so. The ticket left approved shows the banner naming rev-2's
// review, with Send back. Dismiss selected takes its row out of the tab.
import type { Page } from '@playwright/test'
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import { agentOn, want } from './support/api'
import { heldTicket } from './support/claims'
import { TO_APPROVAL } from './support/decision'
import { expect, test } from './support/fixtures'
import { moveTo } from './support/needs'
import { editSummary, setLook } from './support/ticket'

test.use({ demo: false })

const TITLES = ['Round foreign balances to the minor unit', 'Show the gift card’s expiry date', 'Retry the export when the bank times out']
const out = process.env.ABR_SHOTS

async function picture(page: Page, name: string, fullPage = false) {
  if (!out) return
  mkdirSync(out, { recursive: true })
  await page.evaluate(() => document.fonts.ready)
  await page.waitForTimeout(150)
  await page.screenshot({ path: join(out, `${name}.png`), animations: 'disabled', fullPage })
}

test('Approve by review: Config turns it on; Finished lists the approvals, sends back the rows chosen with one reason, and dismisses; the ticket names the review', async ({ lead, leadPage: page }, ti) => {
  test.setTimeout(240_000)
  const w = ti.project.name === 'phone' ? '390' : '1280'
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  await setLook(lead, { palette: 'graphite', theme: 'dark' }, { page, path: '/w/PA/admin/config' })

  // Config: the card, off; on, with its amber line and one change; Save asks first.
  const card = page.getByTestId('cfg-card-review')
  await expect(page.getByTestId('cfg-sum-review')).toHaveText('Off: a person approves every ticket')
  await page.getByTestId('cfg-edit-review').click()
  await page.getByTestId('cfg-abr-on-switch').focus()
  await page.keyboard.press('Space')
  await expect(card.getByTestId('cfg-changes')).toHaveText('1 change')
  await expect(card.getByTestId('cfg-abr-priorities-row')).toContainText('Urgent and high still need a person.')
  await expect(card.getByTestId('cfg-floor')).toBeVisible()
  await card.scrollIntoViewIfNeeded()
  await picture(page, `config-${w}`, w === '390')
  await card.getByTestId('cfg-save').click()
  await page.getByTestId('cfg-floor-save').click()
  await expect(page.getByTestId('cfg-sum-review')).toHaveText('On: every type at normal, low; never with security')

  // impl-1 works each ticket; rev-2 reviews it READY; impl-1 sends it for approval, and the review approves it.
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'claim'])
  const rev = await agentOn(lead.web, 'PA', 'rev-2', 'box-b', 'reviewer', ['read', 'write'])
  const keys: string[] = []
  const reviews = new Map<string, string>()
  for (const [i, title] of TITLES.entries()) {
    const t = await heldTicket(lead.web, impl, title)
    await editSummary(impl.session, t, { status: 'Done and tested; ready for review.' })
    await moveTo(impl.session, t, 'in-review', TO_APPROVAL[2]![1])
    want(await rev.session.call('POST', `/v1/tickets/${t}/reviews`, { idempotency_key: `abr-review-${i}`, verdict: 'READY', body: 'Rounding and the fixtures checked; no findings.' }), 200, `review.submit ${t}`)
    await moveTo(impl.session, t, 'awaiting-approval')
    const got = want(await lead.web.call('GET', `/v1/tickets/${t}`), 200, 'ticket.get')
    expect(got.ticket.state, `${t} approved by review`).toBe('approved')
    expect(got.approval).toMatchObject({ by: 'review', reviewer: { handle: 'rev-2' }, send_back: true })
    reviews.set(t, got.approval.review)
    keys.push(t)
  }
  const [first, kept, third] = keys as [string, string, string]

  // Finished: its own count, never the Dashboard's; three rows, newest first.
  await page.goto('/?view=finished')
  const tab = page.getByTestId('dash-tabs').getByRole('tab', { name: /Finished/ })
  await expect(tab).toContainText('3')
  await expect(page.getByTestId('dash-tabs').getByRole('tab', { name: /Waiting/ })).toContainText('0')
  await expect(page.getByTestId('finished-intro')).toContainText('3 since you last looked. Not counted.')
  await expect(page.getByTestId('finished-row')).toHaveCount(3)
  await expect(page.getByTestId('finished-row').first()).toHaveAttribute('data-key', third)
  // The Now header stands over each row's state on a desktop; a phone
  // has no Now column (BAT-D54 C, C-finished-390): the row's line says it.
  if (w === '390') await expect(page.getByRole('columnheader', { name: 'Now' })).toHaveCount(0)
  else {
    const nowHead = await page.getByRole('columnheader', { name: 'Now' }).boundingBox()
    const nowCell = await page.getByTestId('finished-row').first().getByRole('cell').nth(4).boundingBox()
    expect(Math.abs(nowHead!.x - nowCell!.x), 'the Now header over the state column').toBeLessThan(2)
  }

  // Select all by keyboard, then untick one row: the bar says two.
  await page.getByTestId('finished-select-all').focus()
  await page.keyboard.press('Space')
  await page.locator(`[data-testid="finished-row"][data-key="${kept}"] [data-testid="finished-pick"]`).click()
  await expect(page.getByTestId('finished-send-back')).toHaveText('Send back selected (2)')
  await picture(page, `finished-selected-${w}`)

  // Send back selected: one reason, the two chosen only.
  await page.getByTestId('finished-send-back').click()
  const confirm = page.getByTestId('back-confirm')
  await expect(confirm.getByTestId('back-confirm-row')).toHaveCount(2)
  await expect(confirm.locator(`[data-key="${kept}"]`)).toHaveCount(0)
  await expect(confirm.getByTestId('back-confirm-go')).toBeDisabled()
  await confirm.getByTestId('back-reason').fill('The rounding needs another look.')
  await picture(page, `send-back-confirm-${w}`)
  await confirm.getByTestId('back-confirm-go').click()
  await expect(page.getByTestId('finished-result')).toHaveText('Sent back 2.')
  await expect(page.getByTestId('finished-row')).toHaveCount(1)
  await picture(page, `send-back-result-${w}`)
  for (const t of [first, third]) expect((want(await lead.web.call('GET', `/v1/tickets/${t}`), 200, 'ticket.get')).ticket.state, `${t} sent back`).toBe('in-review')
  expect((want(await lead.web.call('GET', `/v1/tickets/${kept}`), 200, 'ticket.get')).ticket.state, `${kept} unticked, still approved`).toBe('approved')

  // The ticket left approved: the banner names rev-2's review, with Send back.
  await page.goto(`/t/${kept}`)
  const banner = page.getByTestId('approved-by-review')
  await expect(banner).toContainText('Approved by rev-2’s review')
  await expect(banner).not.toContainText('set by')
  await expect(banner.getByTestId('approved-send-back')).toBeVisible()
  // At 390 it sits under the header's facts, above the claim (A-ticket-390); wider, above the summary (A-ticket-1280).
  await expect(page.getByTestId(w === '390' ? 'ticket-head' : 'top-left').getByTestId('approved-by-review')).toBeVisible()
  await expect(page.getByTestId('approved-by-review')).toHaveCount(1)
  await picture(page, `ticket-banner-${w}`)
  // The banner's link brings the review into view.
  await banner.getByTestId('approved-review-link').click()
  await expect(page.locator(`[id="entry-${reviews.get(kept)}"]`)).toBeInViewport()

  // Dismiss selected: the row leaves the tab, and its count goes to 0.
  await page.goto('/?view=finished')
  await page.locator(`[data-testid="finished-row"][data-key="${kept}"] [data-testid="finished-pick"]`).click()
  await page.getByTestId('finished-dismiss').click()
  await expect(page.getByTestId('finished-result')).toHaveText('Dismissed 1.')
  await expect(page.getByTestId('finished-row')).toHaveCount(0)
  await expect(tab).toContainText('0')
})
