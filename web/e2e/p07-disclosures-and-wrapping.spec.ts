// Playwright test p07 (the polish batch, round 0; audit F02, F03 and F13):
// every disclosure reads as one, with a chevron and, on a phone, a 44-pixel
// summary; a word with no spaces in a card's details wraps inside the card,
// so the page never scrolls sideways; and only an entry body that is
// actually cut fades its last line. A decision card's details are open by
// default under their header (ruling R99), so they are no disclosure.
import { agentOn } from './support/api'
import { raise } from './support/decision'
import { expect, test } from './support/fixtures'
import { append, newTicket, openTicket, scrollsSideways } from './support/ticket'

const maskOf = (el: Element) => {
  const cs = getComputedStyle(el)
  return cs.getPropertyValue('mask-image') || cs.getPropertyValue('-webkit-mask-image') || 'none'
}

test('a long word in a card’s context, its recommended option and details wraps inside the card; all are open, the context under its header @webkit', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const word = 'Rounding'.repeat(25)
  // A label holds at most 80 characters.
  const label = 'Rounding'.repeat(9)
  const d = await raise(impl.session, {
    question: 'Round each line, or only the total?',
    options: [
      { key: 'A', label },
      { key: 'B', label: 'Round only the total' },
    ],
    recommendation: { option: 'A', reason: word },
    context: `The run said ${word} twice.`,
  })
  await page.goto(`/d/${d.key}`)
  // R99, R416, R466: the context open above the options under a clear
  // header, the reason on the recommended option, the recommendation named
  // in Details below, open by default.
  const context = page.getByTestId('card-context-above')
  await expect(context.getByRole('heading', { name: 'Why this is asked' })).toBeVisible()
  await expect(context).toContainText(word)
  const reason = page.getByTestId('option-rec-reason')
  await expect(reason).toContainText(word)
  const details = page.getByTestId('card-details')
  await expect(details.getByTestId('card-details-toggle')).toHaveAttribute('aria-expanded', 'true')
  await expect(details).toContainText(`Recommended: A, ${label}.`)
  // F02: the word wraps; nothing runs out of the card or the page.
  expect(await scrollsSideways(page)).toBe(false)
  const fits = (e: Element) => e.scrollWidth <= e.clientWidth + 1
  const [card, inner, above, why] = await Promise.all([page.getByTestId('decision-card').evaluate((e) => e.getBoundingClientRect().right), details.evaluate(fits), context.evaluate(fits), reason.evaluate(fits)])
  expect(inner, 'the details do not overflow sideways').toBe(true)
  expect(above, 'the context does not overflow sideways').toBe(true)
  expect(why, 'the option’s reason does not overflow sideways').toBe(true)
  expect(card).toBeLessThanOrEqual(await page.evaluate(() => document.documentElement.clientWidth))
})

test('only an entry body that is cut fades; one that fits is drawn at full strength', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'Entries: cut and uncut')
  await append(lead.web, ticket, { type: 'note', body: 'One line that fits.' })
  await append(lead.web, ticket, { type: 'note', body: Array.from({ length: 20 }, (_, i) => `Line ${i + 1} of a long note.`).join('\n\n') })
  await openTicket(page, ticket)
  const short = page.getByTestId('entry').filter({ hasText: 'One line that fits.' }).getByTestId('entry-body')
  const long = page.getByTestId('entry').filter({ hasText: 'Line 1 of a long note.' }).getByTestId('entry-body')
  await expect(long).toHaveAttribute('data-cut', 'true')
  await expect(short).not.toHaveAttribute('data-cut', 'true')
  expect(await short.evaluate(maskOf)).toBe('none')
  expect(await long.evaluate(maskOf)).toContain('gradient')
  // Show all opens the rest, and nothing fades then.
  await page.getByTestId('entry').filter({ hasText: 'Line 1 of a long note.' }).getByTestId('show-all').click()
  await expect(long).not.toHaveAttribute('data-cut', 'true')
  expect(await long.evaluate(maskOf)).toBe('none')
})

test('on a phone each disclosure has a chevron and a 44-pixel summary @phone', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'Disclosures on a phone')
  await append(lead.web, ticket, { type: 'finding', body: 'Zero-value lines round to -0.00.', fields: { severity: 'major' } })
  await openTicket(page, ticket)
  // The ticket's disclosures: History and the composer's optional fields
  // (the owner's report F3).
  const summaries = page.getByTestId('ticket-page').locator('details > summary')
  await expect(summaries.first()).toBeVisible()
  for (const s of await summaries.all()) {
    await s.scrollIntoViewIfNeeded()
    await expect(s.locator('svg')).toHaveCount(1)
    expect((await s.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44)
  }
  const history = page.getByTestId('history')
  await history.locator('summary').click()
  await expect(history).toContainText('created')

  // Decide's filters fold under a tab that holds a decision (an empty tab
  // says only where the work is, as decision-phone.html's empty tab).
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  await raise(impl.session, { question: 'Round each line, or only the total?' })
  await page.goto('/decide')
  const filters = page.getByTestId('decide-filters')
  await expect(filters.locator('summary svg')).toHaveCount(1)
  expect((await filters.locator('summary').boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44)
  await filters.locator('summary').click()
  await expect(page.getByTestId('filter-urgency')).toBeVisible()
})
