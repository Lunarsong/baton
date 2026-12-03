// Playwright test 224 (R425, option B; R439): the ticket page's Similar
// section. ticket.similar for the ticket draws its possible and stronger rows
// in the main column under the description, and on a phone straight after
// the summary. Each row has Open and, for a writer, Not related, which
// dismisses the pair: the row leaves, and stays gone once the page is read
// again (the server marks the pair dismissed; the page leaves it out). The
// demo's indexed tickets are the rows: the ticket takes PA-5's title and goal.
import type { Page } from '@playwright/test'
import { expect, test } from './support/fixtures'
import { newTicket, scrollsSideways } from './support/ticket'
import type { WebClient } from './support/api'

/** A ticket written as the demo's PA-5 is, which matches it strongly. */
async function lookalike(web: WebClient): Promise<string> {
  return newTicket(web, 'Checkout flow: apply the tax after discounts, not before', { goal: 'Tax is worked out on the discounted total, and the receipt shows it so.' })
}

const section = (page: Page) => page.getByTestId('similar-section')

test('the section sits under the description in the main column, and Not related takes the row away for good @desktop', async ({ leadPage: page, lead }) => {
  const key = await lookalike(lead.web)
  await page.goto(`/t/${key}`)
  const s = section(page)
  await expect(s.getByRole('heading', { name: /^Similar/ })).toBeVisible()
  const row = s.locator('[data-testid="similar-row"][data-key="PA-5"]')
  await expect(row).toHaveAttribute('data-band', 'strong')
  await expect(row.getByTestId('similar-strong')).toHaveText('Strong match')
  await expect(row).toContainText('in-review')
  await expect(row.getByRole('link', { name: 'Open', exact: true })).toHaveAttribute('href', '/t/PA-5')
  await expect(row.getByRole('link', { name: 'Open', exact: true })).not.toHaveAttribute('target', '_blank')

  // Under the summary, in the main column beside the side panels.
  const sum = (await page.getByTestId('summary').boundingBox())!
  const box = (await s.boundingBox())!
  const side = (await page.getByTestId('ticket-side').boundingBox())!
  expect(box.y).toBeGreaterThanOrEqual(sum.y + sum.height)
  expect(box.x + box.width).toBeLessThanOrEqual(side.x)

  await row.getByRole('button', { name: 'Not related' }).click()
  await expect(page.getByText(`PA-5 won’t be suggested with ${key} again.`)).toBeVisible()
  await expect(row).toHaveCount(0)
  await page.reload()
  await expect(page.getByTestId('summary')).toBeVisible()
  // An open ticket keeps the section once read; PA-5 stays gone from it.
  await expect(section(page).getByRole('heading', { name: /^Similar/ })).toBeVisible()
  await expect(section(page).locator('[data-key="PA-5"]')).toHaveCount(0)
})

test('an open ticket with no similar one reads None found, and Mark as duplicate of… merges it into a ticket named by key', async ({ leadPage: page, lead }) => {
  const key = await newTicket(lead.web, 'Zebra crossing: repaint the depot yard lines before winter')
  await page.goto(`/t/${key}`)
  const s = section(page)
  await expect(s.getByTestId('similar-none')).toHaveText('None found')
  await expect(s.locator('[data-testid="similar-row"]')).toHaveCount(0)
  expect(await scrollsSideways(page)).toBe(false)
  await s.getByTestId('similar-merge').click()
  const dialog = page.getByTestId('merge')
  await dialog.getByTestId('merge-other').fill('PA-5')
  await expect(dialog.getByTestId('merge-what')).toContainText(`${key}’s waits, items, decisions and children move to PA-5`)
  await dialog.getByTestId('merge-send').click()
  await expect(page.getByText(`${key} is merged into PA-5.`)).toBeVisible()
  await expect(page.getByTestId('duplicate-banner')).toContainText(`${key} is a duplicate of PA-5`)
})

test('on a phone the section comes straight after the summary @phone', async ({ leadPage: page, lead }) => {
  const key = await lookalike(lead.web)
  await page.goto(`/t/${key}`)
  const s = section(page)
  await expect(s.locator('[data-key="PA-5"]')).toBeVisible()
  // The element before it is the summary's slot.
  const after = await s.evaluate((el) => !!el.previousElementSibling?.querySelector('[data-testid="summary"]'))
  expect(after).toBe(true)
  await expect(s.locator('[data-key="PA-5"]').getByRole('button', { name: 'Not related' })).toBeVisible()
  expect(await scrollsSideways(page)).toBe(false)
})
