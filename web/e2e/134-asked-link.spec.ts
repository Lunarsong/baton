// You asked's link opens the ticket at the answer, whole and marked, and
// never a composer (R270, R271, BAT-77). Lead asked impl-2; impl-2 answered
// with a note and marked the question answered with it; three later notes
// follow, and the answer is older than 14 days, so it collapses as aged for
// anyone it does not wait on. From the Dashboard, the row's title links to
// /t/KEY#entry-<answer>: the ticket opens at the answer, which waits on lead
// and so is drawn whole and marked "Waits on you", never collapsed (R277),
// focused with the focus outline, in view, and no dialog open. The same
// address opens it so when typed; once lead has accepted, the same address
// opens the collapsed line, expanded, focused and in view.
// An answer posted as an answer never collapses, but a long one is a card cut
// at eight lines: the link opens it whole (Show all), read in full, marked.
// An answer older than the stream's first page is loaded and opened in place.
// Reply on the row still opens the composer (spec 133).
import type { Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { expect, test } from './support/fixtures'
import type { Lead } from './support/fixtures'
import type { Baton } from './support/server'
import { ageEntry, append, key as idemKey, newTicket } from './support/ticket'

const Q = 'Did October’s export include refunds?'
const A = ['Yes. Refunds are rows with a negative total: 214 of them, in the same file as the sales.', 'The two together match the bank’s statement to the cent.'].join('\n\n')
const LATER = ['Started on November’s export.', 'Chargebacks have their own file, as before.', 'The totals line now shows refunds apart.']

// Lead's question, impl-2's note marking it answered, later notes by impl-2 (three, or more), the answer aged.
async function answeredLongAgo(lead: Lead, baton: Baton, more = 0) {
  const impl = await agentOn(lead.web, 'PA', 'impl-2', 'box-b', 'implementer')
  const t = await newTicket(lead.web, 'Export last month’s orders', { goal: 'October’s orders exported for the accounts.' })
  const q = await append(lead.web, t, { type: 'question', body: Q, fields: { addressee: 'impl-2' } })
  const a = await append(impl.session, t, { type: 'note', body: A })
  const { entry } = want(await impl.session.call('GET', `/v1/tickets/${t}/entries/${q}`), 200, 'entry.get') as { entry: { version: number } }
  want(await impl.session.call('POST', `/v1/tickets/${t}/entries/${q}/state`, { state: 'answered', answer: a, expected_version: entry.version, idempotency_key: idemKey('answered') }), 200, 'entry.set_state')
  for (const body of LATER) await append(impl.session, t, { type: 'note', body })
  for (let i = 1; i <= more; i++) await append(impl.session, t, { type: 'note', body: `Checked November’s batch ${i} of ${more}.` })
  await ageEntry(baton, a)
  return { t, q, a }
}

// The answer that waits on lead: a card drawn whole and marked (R277), focused and in view.
async function landsOnAnswer(page: Page, t: string, a: string) {
  await expect(page).toHaveURL(new RegExp(`/t/${t}#entry-${a}$`))
  const card = page.locator(`#entry-${a}`)
  await expect(card).toHaveAttribute('data-testid', 'entry')
  await expect(card).toHaveAttribute('data-waits', '')
  await expect(card.getByTestId('waits-on')).toBeVisible()
  const whole = card.getByText('The two together match the bank’s statement to the cent.')
  await expect(whole).toBeVisible()
  await expect(card).toBeFocused()
  await expect(card).toHaveCSS('outline-style', 'solid')
  await expect(card).toBeInViewport()
  await expect(whole).toBeInViewport()
  await expect(page.getByRole('dialog')).toHaveCount(0)
}

// Once lead has acted, the aged answer is an ordinary entry: a collapsed line, which the link expands.
async function landsOnLine(page: Page, t: string, a: string) {
  await expect(page).toHaveURL(new RegExp(`/t/${t}#entry-${a}$`))
  const line = page.locator(`#entry-${a}`)
  await expect(line).toHaveAttribute('data-testid', 'collapsed-entry')
  await expect(line.getByTestId('collapsed-why')).toHaveAttribute('data-reason', 'aged')
  await expect(line.getByTestId('expand')).toHaveAttribute('aria-expanded', 'true')
  const whole = page.locator('li', { has: line }).last().getByTestId('entry-whole').getByText('The two together match the bank’s statement to the cent.')
  await expect(whole).toBeVisible()
  await expect(line).toBeFocused()
  await expect(line).toHaveCSS('outline-style', 'solid')
  await expect(line).toBeInViewport()
  await expect(whole).toBeInViewport()
  await expect(page.getByRole('dialog')).toHaveCount(0)
}

test('You asked’s link opens the ticket at the aged answer: expanded, marked and in view, with no composer', async ({ leadPage: page, lead, baton }) => {
  const { t, q, a } = await answeredLongAgo(lead, baton)
  await page.goto('/')
  const row = page.locator('[data-testid="needs-section"][data-section="answer"]').locator(`li[data-object="${q}"]`)
  const link = row.getByTestId('needs-row-link')
  await expect(link).toHaveAttribute('href', `/t/${t}#entry-${a}`)
  await expect(row.getByTestId('needs-reply')).toHaveAttribute('href', `/t/${t}?reply=${q}`)
  await link.click()
  await landsOnAnswer(page, t, a)
})

test('a link to the aged answer opens it so when typed, and once accepted opens its collapsed line', async ({ leadPage: page, lead, baton }) => {
  const { t, a } = await answeredLongAgo(lead, baton)
  await page.goto(`/t/${t}#entry-${a}`)
  await landsOnAnswer(page, t, a)
  await page.locator(`#entry-${a}`).getByTestId('needs-accept').click()
  await expect(page.locator(`#entry-${a}`)).toHaveAttribute('data-testid', 'collapsed-entry')
  await page.goto('/')
  await page.goto(`/t/${t}#entry-${a}`)
  await landsOnLine(page, t, a)
})

// Forty more notes fill the stream's first two pages (20 entries each,
// newest first), so the question and its answer are on the third: the link
// loads older pages one after another, each from the last one's cursor,
// until the answer is in the stream, then opens it in place.
test('You asked’s link to an answer older than the stream’s first page loads it and opens it in place, with no dialog', async ({ leadPage: page, lead, baton }) => {
  const { t, q, a } = await answeredLongAgo(lead, baton, 40)
  await page.goto('/')
  const link = page.locator('[data-testid="needs-section"][data-section="answer"]').locator(`li[data-object="${q}"]`).getByTestId('needs-row-link')
  await expect(link).toHaveAttribute('href', `/t/${t}#entry-${a}`)
  await link.click()
  await landsOnAnswer(page, t, a)
  await expect(page.locator(`#entry-${q}`)).toBeAttached()
})

// Long paragraphs, so the list's 400-character excerpt can fit the card's
// eight lines and only the entry read whole is cut.
const LONG_LAST = 'Next month the refunds get a file of their own, as the accounts asked, and the totals line keeps them apart.'
const LONG = [
  'Yes. Refunds went out in the same file as the sales, as rows with a negative total and the original order’s number in the reference column, so each one can be matched to the sale it reverses without a second lookup.',
  'There are 214 of them in October, worth 18,406.20 together. Most are whole orders sent back within the thirty days; 31 are part refunds where one item of several came back, and those carry the item’s line number too.',
  'The sales and the refunds together come to 412,880.45, which matches the bank’s statement for October to the cent once the two chargebacks are set aside, since those arrive later and have their own file, as before.',
  'The file’s header names every column, and the export’s notes list the four orders whose refund crossed into November: they sit in October’s file with a flag, because the sale was in October, and the accounts agreed to that last quarter.',
  LONG_LAST,
].join('\n\n')

// Lead's question, impl-2's long answer posted as an answer, three later notes by impl-2.
async function answeredAtLength(lead: Lead) {
  const impl = await agentOn(lead.web, 'PA', 'impl-2', 'box-b', 'implementer')
  const t = await newTicket(lead.web, 'Export last month’s orders', { goal: 'October’s orders exported for the accounts.' })
  const q = await append(lead.web, t, { type: 'question', body: Q, fields: { addressee: 'impl-2' } })
  const a = await append(impl.session, t, { type: 'answer', body: LONG, fields: { target: q } })
  for (const body of LATER) await append(impl.session, t, { type: 'note', body })
  return { t, q, a }
}

test('You asked’s link opens a long answer whole: its card shown all, read in full, marked and in view', async ({ leadPage: page, lead }) => {
  const { t, q, a } = await answeredAtLength(lead)
  await page.goto('/')
  const link = page.locator('[data-testid="needs-section"][data-section="answer"]').locator(`li[data-object="${q}"]`).getByTestId('needs-row-link')
  await expect(link).toHaveAttribute('href', `/t/${t}#entry-${a}`)
  await link.click()
  await expect(page).toHaveURL(new RegExp(`/t/${t}#entry-${a}$`))
  const card = page.locator(`#entry-${a}`)
  await expect(card).toHaveAttribute('data-testid', 'entry')
  await expect(card.getByText(LONG_LAST)).toBeVisible()
  await expect(card.getByTestId('show-all')).toHaveAttribute('aria-expanded', 'true')
  const body = card.getByTestId('entry-body')
  await expect(body).not.toHaveAttribute('data-cut', 'true')
  expect(await body.evaluate((el) => el.scrollHeight - el.clientHeight)).toBeLessThanOrEqual(1)
  await expect(card).toBeFocused()
  await expect(card).toHaveCSS('outline-style', 'solid')
  await expect(card).toBeInViewport()
  await expect(page.getByRole('dialog')).toHaveCount(0)
  // Cut again, Show all sits right under the words, above Waits on you and the answer's actions.
  await card.getByTestId('show-all').click()
  await expect(card.getByTestId('show-all')).toHaveText('Show all')
  await expect(body).toHaveAttribute('data-cut', 'true')
  const toggle = (await card.getByTestId('show-all').boundingBox())!
  const words = (await body.boundingBox())!
  // Its middle, as a phone's taller target reaches past its words.
  const middle = toggle.y + toggle.height / 2
  expect(middle).toBeGreaterThan(words.y + words.height)
  expect(middle).toBeLessThan((await card.getByTestId('waits-on').boundingBox())!.y)
  expect(middle).toBeLessThan((await card.getByTestId('ticket-asked').boundingBox())!.y)
})
