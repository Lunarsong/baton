// Playwright test p09 (the polish batch, round 0; audit F04; ruling R86):
// a ticket's description (summary.notes) on its top screen is block
// markdown, its headings, lists and quote kept, clamped to C4's lines (6
// in the summary panel ticket.html draws, the owner's report F3) and fading only when
// cut; "more" opens it whole in place. The summary's column is twice the
// side's, and At a glance says "none" on each line with nothing in it.
// 25-summary-first holds the one-screen budget at the write limits.
import { expect, test } from './support/fixtures'
import { append, newTicket, openTicket, scrollsSideways } from './support/ticket'

// Eight lines when clamped: two more than the summary panel's six (the
// owner's report F3), so it is cut.
const described = ['## Steps', '1. Create an annual plan in EUR.', '2. Switch the account to GBP.', '3. Download the invoice.', '4. Open it.', '', '> The invoice still says EUR.', '', 'Seen on **every** plan with a discount; `totals.go` rounds first.', '', 'Reported twice this week.'].join('\n')

test('the description is block markdown, clamped to 6 lines, fading only when cut, and opens whole @desktop', async ({ leadPage: page, lead }) => {
  const t = await newTicket(lead.web, 'Description: the invoice currency', { goal: 'The invoice shows the account’s currency.', notes: described })
  await openTicket(page, t)
  const row = page.getByTestId('summary-notes')
  await expect(row).toContainText('Description')
  const notes = row.locator('[data-field="notes"]')
  // Not flattened: the heading and the list are there as markdown.
  // While clamped, a heading is drawn as a strong line at the text's size, not
  // a page-level heading (round 2, R2-27).
  await expect(notes.locator('p > strong').filter({ hasText: 'Steps' })).toHaveText('Steps')
  await expect(notes.locator('ol > li').first()).toHaveText('Create an annual plan in EUR.')
  // 6 lines of the blend's 22 pixels in the summary panel, and cut here, so it fades and offers more.
  expect((await notes.boundingBox())!.height).toBeLessThanOrEqual(6 * 22 + 1)
  await expect(notes).toHaveAttribute('data-cut', 'true')
  await row.getByTestId('more-notes').click()
  await expect(notes).not.toHaveAttribute('data-cut', 'true')
  await expect(notes.locator('blockquote')).toContainText('The invoice still says EUR.')
  await expect(notes.locator('strong')).toHaveText('every')
  expect((await notes.boundingBox())!.height).toBeGreaterThan(6 * 22)
  await row.getByTestId('more-notes').click()
  await expect(notes).toHaveAttribute('data-cut', 'true')
  expect(await scrollsSideways(page)).toBe(false)

  // The summary's column is twice the side's.
  const left = (await page.getByTestId('top-left').boundingBox())!
  const right = (await page.getByTestId('top-right').boundingBox())!
  expect(left.width).toBeGreaterThan(right.width * 1.8)
})

test('a short description is drawn whole: no fade and no more', async ({ leadPage: page, lead }) => {
  const t = await newTicket(lead.web, 'Description: short', { goal: 'One line.', notes: 'Only **one** line.' })
  await openTicket(page, t)
  const notes = page.getByTestId('summary-notes').locator('[data-field="notes"]')
  await expect(notes.locator('strong')).toHaveText('one')
  await expect(notes).not.toHaveAttribute('data-cut', 'true')
  await expect(page.getByTestId('more-notes')).toHaveCount(0)
})

// The owner's report F3: At a glance, one line each with its count, an
// empty one included.
test('At a glance says none on each line, and one finding counts', async ({ leadPage: page, lead }) => {
  const t = await newTicket(lead.web, 'Description: an empty side', { goal: 'Nothing on the side yet.' })
  await openTicket(page, t)
  await expect(page.getByTestId('glance-findings')).toHaveText('FindingsNone open')
  await expect(page.getByTestId('glance-questions')).toHaveText('QuestionsNone open')
  await expect(page.getByTestId('glance-evidence')).toHaveText('EvidenceNone yet')
  await expect(page.getByTestId('glance-handoff')).toHaveText('Hand-offNone yet')
  await append(lead.web, t, { type: 'finding', body: 'Zero-value lines round to -0.00.', fields: { severity: 'major' } })
  await page.reload()
  await expect(page.getByTestId('glance-findings')).toHaveText('Findings1 open')
  await expect(page.getByTestId('stream')).toContainText('Zero-value lines round to -0.00.')
})
