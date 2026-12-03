// Playwright test 229 (R425, option B; R439): New ticket's Similar tickets.
// While a person writes the title, ticket.similar on the draft fills a column
// beside the form at desktop widths that stays in view as the form scrolls;
// on a phone it is one line under the title that opens to the rows. A row
// says Strong match or Possible and why, and its key and Open go to a new tab
// so the draft stays. Add my report to it names the ticket on the submit
// button, and clears when its row leaves the panel (the title changed);
// Related sends relates_to. The demo's indexed tickets are the rows: the
// draft takes a demo ticket's title.
import type { Page } from '@playwright/test'
import { expect, test } from './support/fixtures'
import { scrollsSideways } from './support/ticket'

/** PA-5's title in the demo, and PA-3's: each matches its own ticket strongly. */
const TAX = 'Checkout flow: apply the tax after discounts, not before'
const BASKET = 'Checkout flow: keep the basket when a session times out'

async function draft(page: Page, title: string) {
  await page.goto('/w/PA/new')
  await page.getByTestId('new-ticket').getByLabel('Title').fill(title)
}

test('the rows sit in a column beside the form that stays in view, and Add my report to it follows its row @desktop', async ({ leadPage: page }) => {
  await draft(page, TAX)
  const form = page.getByTestId('new-ticket')
  const panel = page.getByTestId('similar-column').getByTestId('similar-panel')
  await expect(panel.getByRole('heading', { name: /Similar tickets/ })).toBeVisible()
  const row = panel.locator('[data-testid="similar-row"][data-key="PA-5"]')
  await expect(row).toHaveAttribute('data-band', 'strong')
  await expect(row).toContainText(TAX)
  await expect(row.getByTestId('similar-strong')).toHaveText('Strong match')
  await expect(row).toContainText('Same words:')
  await expect(row.getByRole('link', { name: 'PA-5', exact: true })).toHaveAttribute('target', '_blank')
  await expect(row.getByRole('link', { name: 'Open PA-5 in a new tab' })).toHaveAttribute('target', '_blank')
  await expect(page.getByTestId('similar-line')).toHaveCount(0)

  // Beside the form, and still in view once the form is scrolled.
  const f = (await form.boundingBox())!
  const p = (await panel.boundingBox())!
  expect(p.x).toBeGreaterThanOrEqual(f.x + f.width)
  await form.locator('button[type="submit"]').scrollIntoViewIfNeeded()
  const after = (await panel.boundingBox())!
  expect(after.y).toBeGreaterThanOrEqual(0)
  expect(after.y + 40).toBeLessThan(800)

  // Add my report to it names the ticket on the submit button…
  const submit = form.locator('button[type="submit"]')
  await row.getByRole('button', { name: 'Add my report to it' }).click()
  await expect(row.getByRole('button', { name: 'Add my report to it' })).toHaveAttribute('aria-pressed', 'true')
  await expect(submit).toHaveText('Add my report to PA-5')
  // …and clears when its row leaves the panel (R439).
  await form.getByLabel('Title').fill(BASKET)
  await expect(panel.locator('[data-key="PA-3"]')).toBeVisible()
  await expect(panel.locator('[data-key="PA-5"]')).toHaveCount(0)
  await expect(submit).toHaveText('Create ticket')

  // Related is sent as relates_to.
  await panel.locator('[data-key="PA-3"]').getByRole('button', { name: 'Related' }).click()
  await expect(panel.locator('[data-key="PA-3"]').getByRole('button', { name: 'Related' })).toHaveAttribute('aria-pressed', 'true')
  const sent = page.waitForRequest((r) => r.method() === 'POST' && r.url().endsWith('/v1/workspaces/PA/tickets'))
  await submit.click()
  const body = (await sent).postDataJSON() as Record<string, unknown>
  expect(body.relates_to).toEqual(['PA-3'])
  expect(body.duplicate_of).toBeUndefined()
  await expect(page).toHaveURL(/\/t\/PA-\d+$/)
})

test('on a phone the rows are one line under the title, which opens to them @phone', async ({ leadPage: page }) => {
  await draft(page, TAX)
  const title = page.getByTestId('new-ticket').getByLabel('Title')
  const line = page.getByTestId('similar-line')
  await expect(line.locator('summary')).toHaveText(/1 similar ticket\s*· PA-5 matches strongly/)
  await expect(page.getByTestId('similar-column')).toHaveCount(0)
  const t = (await title.boundingBox())!
  const l = (await line.locator('summary').boundingBox())!
  expect(l.y).toBeGreaterThanOrEqual(t.y + t.height)
  // One line: no taller than two lines of its text.
  expect(l.height).toBeLessThan(48)
  await expect(line.getByTestId('similar-row')).toBeHidden()
  await line.locator('summary').click()
  const row = line.locator('[data-testid="similar-row"][data-key="PA-5"]')
  await expect(row).toBeVisible()
  await expect(row.getByRole('button', { name: 'Add my report to it' })).toBeVisible()
  expect(await scrollsSideways(page)).toBe(false)
})
