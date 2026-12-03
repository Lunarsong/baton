// Playwright test 207 (BAT-175): a long note never shows its excerpt as if
// it were whole. A note's row carries the body's start on one line, cut; the
// card reads the entry whole. A read the server answers busy is sent again
// quietly (R394); one refused for the rate (429) once more after its
// retry_after. A read that still fails leaves the excerpt with its "…" and
// says "The rest of this note couldn’t be read." with Retry, which reads it
// whole. A link to the note (#entry-<id>) opens it whole once it is cut
// (R270), whether the first read answered or Retry did.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page, Route } from '@playwright/test'
import { agentOn } from './support/api'
import { expect, test } from './support/fixtures'
import type { Lead } from './support/fixtures'
import { append, newTicket, setLook } from './support/ticket'

const LAST = 'If you meant another kind of order, say so and I will shelve the plan before anything is cut.'
const NOTE = [
  '@lead about the shelf plan, thanks: both points stand.',
  '**Why the two drawings looked alike:** they differ by 40 mm at the very top. In the second the top board runs past the frame, and at that size nobody could see it; I should have cropped it and marked the place.',
  '**The order:** with the drag rule, the third shelf keeps the gap it was drawn with at the top. On the right side that leaves the oak board a hand in from the edge and raised, while the pine board sits flush on the left. The two now face each other, so they should mirror each other.',
  `**What I will build:** when a shelf moves to a bracket that mirrors another shelf's bracket, it takes the mirror of that shelf: flush to its own side, the same gap and the same span. When no shelf mirrors it, it follows the drag and stops at the frame. New drawings come first, the change marked. ${LAST}`,
].join('\n\n')

const busy = JSON.stringify({ type: 'urn:baton:problem:busy', title: 'Service Unavailable', status: 503, code: 'busy', detail: 'entry.get ran past the server’s read limit; nothing was changed.', fix: 'Retry in a moment.', retryable: true, retry_after_ms: 250 })
const limited = JSON.stringify({ type: 'urn:baton:problem:rate_limited', title: 'Too Many Requests', status: 429, code: 'rate_limited', detail: 'Too many requests a minute from this credential.', fix: 'Wait, then send it again.', retryable: true, retry_after_ms: 400 })

/** A ticket with impl-2's long note and two short ones after it; the ticket and the note's id. */
async function longNote(lead: Lead): Promise<{ t: string; n: string }> {
  const impl = await agentOn(lead.web, 'PA', 'impl-2', 'box-b', 'implementer')
  const t = await newTicket(lead.web, 'Shelf plan after a move', { goal: 'The shelves line up after a move.' })
  const n = await append(impl.session, t, { type: 'note', body: NOTE })
  for (const body of ['Drawings are next.', 'Started on the mirror rule.']) await append(impl.session, t, { type: 'note', body })
  return { t, n }
}

/** Answers the note's whole read with status n times (always when n < 0), then lets the server answer; count is how many reads came. */
async function refuseRead(page: Page, t: string, n: string, status: 503 | 429, times: number): Promise<{ count: () => number }> {
  let seen = 0
  await page.route(new RegExp(`/v1/tickets/${t}/entries/${n}(\\?|$)`), (route: Route) => {
    if (route.request().method() !== 'GET') return route.continue()
    seen++
    if (times >= 0 && seen > times) return route.continue()
    return route.fulfill({ status, contentType: 'application/problem+json', body: status === 503 ? busy : limited })
  })
  return { count: () => seen }
}

/** The note's card opened whole by its link: shown all, read in full, in view. */
async function openedWhole(page: Page, n: string) {
  const card = page.locator(`#entry-${n}`)
  await expect(card.getByTestId('show-all')).toHaveText('Show less')
  await expect(card.getByTestId('show-all')).toHaveAttribute('aria-expanded', 'true')
  await expect(card.getByTestId('entry-body').locator('p')).toHaveCount(4)
  await expect(card.getByText(LAST, { exact: false })).toBeVisible()
  await expect(card.getByTestId('entry-body')).not.toContainText('…')
  await expect(card.getByTestId('entry-unread')).toHaveCount(0)
  await expect(card).toBeInViewport()
}

test('a link to a long note opens it whole', async ({ leadPage: page, lead }) => {
  const { t, n } = await longNote(lead)
  await page.goto(`/t/${t}#entry-${n}`)
  await openedWhole(page, n)
})

test('a note whose whole read stays busy keeps its excerpt as an excerpt, says the rest couldn’t be read, and Retry opens it whole', async ({ leadPage: page, lead }) => {
  const { t, n } = await longNote(lead)
  const read = await refuseRead(page, t, n, 503, -1)
  await page.goto(`/t/${t}#entry-${n}`)
  const card = page.locator(`#entry-${n}`)
  const unread = card.getByTestId('entry-unread')
  // Three quiet retries first (R394), then the failure in plain words.
  await expect(unread).toBeVisible({ timeout: 15_000 })
  expect(read.count()).toBe(4)
  await expect(unread).toContainText('The rest of this note couldn’t be read.')
  await expect(card.getByTestId('entry-body')).toContainText(/@lead about the shelf plan/i)
  await expect(card.getByTestId('entry-body')).toContainText(/…\s*$/)
  await expect(card.getByText(LAST, { exact: false })).toHaveCount(0)
  await expect(card.getByTestId('show-all')).toHaveCount(0)
  await page.unroute(new RegExp(`/v1/tickets/${t}/entries/${n}(\\?|$)`))
  await unread.getByTestId('entry-retry').click()
  await openedWhole(page, n)
})

test('a read refused for the rate is sent once more after its retry_after, and the link opens the note whole', async ({ leadPage: page, lead }) => {
  const { t, n } = await longNote(lead)
  const read = await refuseRead(page, t, n, 429, 1)
  await page.goto(`/t/${t}#entry-${n}`)
  await openedWhole(page, n)
  expect(read.count()).toBe(2)
})

// The pictures (BAT-175): the note whose read failed, and the same note after
// Retry; the lead's view, Graphite dark, at 1280 and on the phone.
const out = process.env.BATON_SCREENS
test('entry read fails screens, graphite-dark', async ({ leadPage: page, lead }, info) => {
  test.skip(!out, 'captures run with BATON_SCREENS')
  test.setTimeout(120_000)
  const dir = join(out!, info.project.name, 'graphite-dark')
  mkdirSync(dir, { recursive: true })
  const { t, n } = await longNote(lead)
  await refuseRead(page, t, n, 503, -1)
  await setLook(lead, { palette: 'graphite', theme: 'dark' }, { page, path: `/t/${t}#entry-${n}` })
  const card = page.locator(`#entry-${n}`)
  await expect(card.getByTestId('entry-unread')).toBeVisible({ timeout: 15_000 })
  await card.scrollIntoViewIfNeeded()
  await page.screenshot({ path: join(dir, '01-lead-note-read-failed.png') })
  await page.unroute(new RegExp(`/v1/tickets/${t}/entries/${n}(\\?|$)`))
  await card.getByTestId('entry-retry').click()
  await openedWhole(page, n)
  await page.waitForTimeout(300)
  await page.screenshot({ path: join(dir, '02-lead-note-whole-after-retry.png') })
})
