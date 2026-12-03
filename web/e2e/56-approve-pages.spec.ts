// Playwright test 56 (review round 3, S2; R63, DR-G3; slice 2c plan,
// section 0): the Approve source past one page of needs.get. Decide's
// Approve tab is the whole queue, every row its count names; and the
// review step's Next counts what remains as the app bar does, though
// needs.get gives the rows in pages.
import { expect, test } from './support/fixtures'
import { counts, goalTicket, needs, toApproval } from './support/needs'

test('past one page of the Approve source, Decide’s Approve tab lists every row its count names, and Next counts what remains as the app bar does @desktop', async ({ leadPage: page, lead }) => {
  test.setTimeout(300_000)
  const words = 'a title long enough that a page of the Approve source fills by its bytes'
  for (let i = 0; i < 55; i++) await toApproval(lead.web, await goalTicket(lead.web, `Pages ${i + 1}: ${words}`))
  const before = await counts(lead.web)
  expect(before.approve).toBeGreaterThan(55)
  // needs.get gives the section in pages: the first holds fewer rows than the count.
  const first = (await needs(lead.web, { section: 'approve', limit: 50 })).sections[0]
  expect(first.next_cursor).toBeTruthy()
  expect(first.rows.length).toBeLessThan(before.approve)

  await page.goto('/decide?tab=approve')
  const tab = page.getByTestId('approve-tab')
  await expect(page.getByRole('tab', { name: /Approve/ })).toContainText(String(before.approve))
  await expect(tab.getByTestId('approve-more')).toHaveText(`Show ${before.approve - 10} more`)
  // At the list's start, its words at 14, as decision-2c.html draws it.
  await expect(tab.getByTestId('approve-more').locator('xpath=..')).toHaveCSS('text-align', 'start')
  await expect(tab.getByTestId('approve-more')).toHaveCSS('font-size', '14px')
  await tab.getByTestId('approve-more').click()
  await expect(tab.getByTestId('approve-row')).toHaveCount(before.approve)

  // One approved from its review step, opened as the Dashboard opens it: Next
  // names one of the rest, and counts the others as the bar does.
  const key = first.rows.find((r: { kind: string; ticket?: string }) => r.kind === 'approval' && r.ticket)!.ticket
  await page.goto(`/t/${key}?review&from=needs`)
  const sheet = page.getByTestId('review-sheet')
  await sheet.getByTestId('review-approve').click()
  await expect(sheet.getByTestId('review-done')).toContainText(`Approved · ${key} moved to approved.`)
  const after = await counts(lead.web)
  expect(after.approve).toBe(before.approve - 1)
  const tickets = after.approve - (after.requests ?? 0)
  await expect(sheet.getByTestId('review-next')).toContainText(`${tickets - 1} more to approve`)
})
