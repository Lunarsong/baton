// Playwright test 225 (R425, option B; R437): a merge from the ticket page,
// and its undo. Mark as duplicate of… in the Similar section's head opens the
// merge dialog with the section's tickets; Mark as duplicate merges the
// ticket into the one picked. The duplicate's page then has a banner across
// its top naming that ticket and who merged it, with Unmerge…, and no
// Similar section. Unmerge…, with its required reason, moves the ticket back
// to ready and the banner goes. Runs on both projects: the banner sits above
// the title and nothing scrolls sideways on a phone. The demo's indexed
// tickets are the rows: the ticket takes PA-5's title and goal.
import AxeBuilder from '@axe-core/playwright'
import { expect, test } from './support/fixtures'
import { newTicket, scrollsSideways } from './support/ticket'

test('Mark as duplicate of… merges the ticket, its page has the banner, and Unmerge… takes it back to ready', async ({ leadPage: page, lead }) => {
  const key = await newTicket(lead.web, 'Checkout flow: apply the tax after discounts, not before', { goal: 'Tax is worked out on the discounted total, and the receipt shows it so.' })
  await page.goto(`/t/${key}`)
  const section = page.getByTestId('similar-section')
  await expect(section.locator('[data-testid="similar-row"][data-key="PA-5"]')).toBeVisible()
  await expect(page.getByTestId('duplicate-banner')).toHaveCount(0)

  // The merge dialog offers the section's tickets; PA-5 is picked.
  await section.getByTestId('similar-merge').click()
  const dialog = page.getByTestId('merge')
  await expect(dialog.getByRole('heading', { name: `Mark ${key} as a duplicate` })).toBeVisible()
  await dialog.getByTestId('merge-of').selectOption('PA-5')
  await expect(dialog.getByTestId('merge-what')).toContainText(`${key}’s waits, items, decisions and children move to PA-5`)
  await dialog.getByTestId('merge-reason').fill('The same report as PA-5.')
  await dialog.getByTestId('merge-send').click()
  await expect(page.getByText(`${key} is merged into PA-5.`)).toBeVisible()
  await expect(dialog).toHaveCount(0)

  // The duplicate's page: the banner across the top, no Similar section.
  const banner = page.getByTestId('duplicate-banner')
  await expect(banner).toContainText(`${key} is a duplicate of PA-5: merged by lead`)
  await expect(banner).toContainText('Its waits, items and links are on PA-5 now.')
  await expect(banner.getByRole('link', { name: 'PA-5', exact: true })).toHaveAttribute('href', '/t/PA-5')
  await expect(page.getByTestId('ticket-state')).toHaveText('duplicate')
  await expect(page.getByTestId('similar-section')).toHaveCount(0)
  // The links line leaves out the duplicates link the banner states (R453).
  await expect(page.getByTestId('links-line')).toBeVisible()
  await expect(page.getByTestId('links-line').locator('[data-kind="duplicates"]')).toHaveCount(0)
  expect((await new AxeBuilder({ page }).include('[data-testid="duplicate-banner"]').analyze()).violations).toEqual([])
  const b = (await banner.boundingBox())!
  const title = (await page.getByTestId('ticket-title').boundingBox())!
  expect(b.y + b.height).toBeLessThanOrEqual(title.y)
  expect(await scrollsSideways(page)).toBe(false)

  // Unmerge… takes a reason, then the ticket is back in ready.
  await banner.getByTestId('unmerge').click()
  const undo = page.getByTestId('unmerge-dialog')
  await expect(undo.getByRole('heading', { name: `Unmerge ${key}` })).toBeVisible()
  await expect(undo.getByTestId('unmerge-dialog-send')).toBeDisabled()
  await undo.getByTestId('unmerge-dialog-reason').fill('Not the same report after all.')
  await undo.getByTestId('unmerge-dialog-send').click()
  await expect(page.getByText(`${key} is unmerged from PA-5.`)).toBeVisible()
  await expect(page.getByTestId('duplicate-banner')).toHaveCount(0)
  await expect(page.getByTestId('ticket-state')).toHaveText('ready')
})
