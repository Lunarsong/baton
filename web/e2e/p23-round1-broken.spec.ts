// Playwright test p23 (the polish batch, critic round 1's broken findings):
// Enter on a focused link or button is the element's own, so the app bar and
// the skip link work from the board and Decide (R1-01, WCAG 2.1.1); an empty
// Decide is live, and a decision raised while it is open appears without a
// reload (R1-03); with rows, a decision raised appears at once, marked new,
// and waits behind "n updates" while the pointer is on the rows (R175); the
// app bar's Decide count follows the page's live feed
// rather than waiting for its minute (R1-04).
import { agentOn, want } from './support/api'
import { queueItems, raise } from './support/decision'
import { boardReady, expect, test } from './support/fixtures'

test('Enter on the app bar’s Manage and its Team link leaves the board and Decide for Team @desktop @webkit', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  await raise(impl.session, { question: 'Which receipt footer?' })

  await page.goto('/w/PA/board')
  await boardReady(page)
  // The link opens Team on the switcher's workspace, which it reads once
  // the workspace list is read: the board can be ready before it is.
  await page.getByTestId('nav-manage').focus()
  await page.keyboard.press('Enter')
  await expect(page.getByTestId('nav-team')).toHaveAttribute('href', '/team?ws=PA')
  await page.getByTestId('nav-team').focus()
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(/\/team\?ws=PA$/)

  // Decide, with a row in its list: Enter on the link is the link's.
  await page.goto('/decide')
  await expect(page.getByTestId('decide-row')).toHaveCount(1)
  await page.getByTestId('nav-manage').focus()
  await page.keyboard.press('Enter')
  await page.getByTestId('nav-team').focus()
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(/\/team/)

  // The skip link reaches the page, not a card.
  await page.goto('/w/PA/board')
  await boardReady(page)
  await page.locator('a[href="#main"]').focus()
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(/\/w\/PA\/board#main$/)
})

test('an empty Decide is live, and a decision raised meanwhile appears without a reload', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  // The Answer tab, which the address names: the demo's ticket waiting for
  // approval would open Decide on Approve.
  await page.goto('/decide?tab=decide')
  await expect(page.getByTestId('decide-empty')).toBeVisible()
  await expect(page.getByTestId('live-mark')).toHaveAttribute('data-state', 'live')
  const d = await raise(impl.session, { question: 'Show the VAT number on receipts?' })
  await expect(queueItems(page).filter({ hasText: d.key })).toBeVisible({ timeout: 8_000 })
  await expect(page.getByTestId('live-mark')).toHaveAttribute('data-state', 'live')
})

test('a Decide with rows shows a decision raised meanwhile at once, marked new, and holds it behind n updates while the pointer is on its rows (R175) @desktop', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const first = await raise(impl.session, { question: 'Print the shop’s address on receipts?' })
  await page.goto('/decide?tab=decide')
  await expect(page.locator(`[data-testid="decide-row"][data-key="${first.key}"]`)).toBeVisible()
  await expect(page.getByTestId('live-mark')).toHaveAttribute('data-state', 'live')

  // The pointer and the focus away from the rows: the new decision shows at once, marked new.
  await page.mouse.move(0, 0)
  const d = await raise(impl.session, { question: 'Show the VAT number on receipts?' })
  const row = page.locator(`[data-testid="decide-row"][data-key="${d.key}"]`)
  await expect(row).toBeVisible({ timeout: 8_000 })
  await expect(row).toHaveAttribute('data-fresh', '')
  await expect(page.getByTestId('decide-arrived')).toHaveText('1 new row shown')
  await expect(page.getByTestId('updates')).toHaveCount(0)

  // An amendment, the pointer still away: the row reads it at once, with no "since read" mark.
  want(await impl.session.call('PATCH', `/v1/decisions/${first.key}`, { expected_version: first.version, question: 'Print the shop’s address and number on receipts?', idempotency_key: `e2e:amend:${first.key}` }), 200, 'decision.amend')
  const firstRow = page.locator(`[data-testid="decide-row"][data-key="${first.key}"]`)
  await expect(firstRow).toContainText('Print the shop’s address and number on receipts?', { timeout: 8_000 })
  await expect(firstRow).not.toContainText('since read')

  // The pointer on the rows: the next waits behind "n updates".
  await page.locator(`[data-testid="decide-row"][data-key="${first.key}"]`).hover()
  const e = await raise(impl.session, { question: 'Round the cap down?' })
  await expect(page.getByTestId('updates')).toBeVisible({ timeout: 8_000 })
  await expect(page.locator(`[data-testid="decide-row"][data-key="${e.key}"]`)).toHaveCount(0)
  await page.getByTestId('updates').click()
  await expect(page.locator(`[data-testid="decide-row"][data-key="${e.key}"]`)).toBeVisible()
})

test('the Dashboard count follows the board’s live feed, without waiting for its 15 s @desktop', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  await page.goto('/w/PA/board')
  await boardReady(page)
  const count = page.getByTestId('needs-count')
  await expect(count).toHaveAttribute('data-known', 'true')
  const before = Number(await count.textContent())
  await raise(impl.session, { question: 'Round the totals to the nearest cent?' })
  await expect(count).toHaveText(String(before + 1), { timeout: 5_000 })
})
