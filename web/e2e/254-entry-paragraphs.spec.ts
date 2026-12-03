// Playwright test 254 (BAT-80): a short entry of several paragraphs shows
// them as paragraphs on its ticket. Its row's excerpt sets the lines on one
// line and says so (joined), and the card reads the entry whole; a short
// note of one line is drawn from its excerpt, with no read. A read of a
// joined note that still fails is never hidden: the card says its line
// breaks couldn’t be read, and Retry shows its paragraphs.
import { agentOn } from './support/api'
import { expect, test } from './support/fixtures'
import { shot } from './support/shots'
import { append, newTicket, setLook } from './support/ticket'

const busy = JSON.stringify({ type: 'urn:baton:problem:busy', title: 'Service Unavailable', status: 503, code: 'busy', detail: 'entry.get ran past the server’s read limit; nothing was changed.', fix: 'Retry in a moment.', retryable: true, retry_after_ms: 250 })

const FIRST = 'The drawings are done, both sides.'
const SECOND = 'The mirror rule is next; it starts on Monday.'

test('a short note of two paragraphs shows two paragraphs; a one-line note is not read again', async ({ leadPage: page, lead }, info) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-2', 'box-b', 'implementer')
  const t = await newTicket(lead.web, 'Shelf drawings', { goal: 'The shelves line up after a move.' })
  const two = await append(impl.session, t, { type: 'note', body: `${FIRST}\n\n${SECOND}` })
  const one = await append(impl.session, t, { type: 'note', body: 'Drawings are next.' })
  const reads: string[] = []
  page.on('request', (q) => {
    const m = q.method() === 'GET' && new RegExp(`/v1/tickets/${t}/entries/(e_[^/?]+)`).exec(q.url())
    if (m) reads.push(m[1])
  })
  await setLook(lead, { palette: 'graphite', theme: 'dark' }, { page, path: `/t/${t}` })
  await page.locator(`#entry-${two}`).scrollIntoViewIfNeeded()
  const body = page.locator(`#entry-${two}`).getByTestId('entry-body')
  await expect(body.locator('p')).toHaveCount(2, { timeout: 15_000 })
  await expect(body.locator('p').first()).toHaveText(FIRST)
  await expect(body.locator('p').last()).toHaveText(SECOND)
  await expect(page.locator(`#entry-${one}`).getByTestId('entry-body')).toHaveText('Drawings are next.')
  expect(reads).not.toContain(one)
  await shot(page, `b80-two-paragraph-note-${info.project.name}`)
})

test('a joined note whose read stays busy says its line breaks couldn’t be read, and Retry shows its paragraphs', async ({ leadPage: page, lead }, info) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-2', 'box-b', 'implementer')
  const t = await newTicket(lead.web, 'Shelf drawings', { goal: 'The shelves line up after a move.' })
  const two = await append(impl.session, t, { type: 'note', body: `${FIRST}\n\n${SECOND}` })
  const read = new RegExp(`/v1/tickets/${t}/entries/${two}(\\?|$)`)
  await page.route(read, (route) => (route.request().method() === 'GET' ? route.fulfill({ status: 503, contentType: 'application/problem+json', body: busy }) : route.continue()))
  await setLook(lead, { palette: 'graphite', theme: 'dark' }, { page, path: `/t/${t}` })
  const card = page.locator(`#entry-${two}`)
  const unread = card.getByTestId('entry-unread')
  await card.scrollIntoViewIfNeeded()
  await expect(unread).toBeVisible({ timeout: 15_000 })
  await expect(unread).toHaveText(/^This note’s line breaks couldn’t be read\.\s*Retry$/)
  await expect(card.getByTestId('entry-body').locator('p')).toHaveText([`${FIRST} ${SECOND}`])
  await shot(page, `b80-joined-read-failed-${info.project.name}`)
  await page.unroute(read)
  await unread.getByTestId('entry-retry').click()
  await expect(card.getByTestId('entry-body').locator('p')).toHaveText([FIRST, SECOND])
  await expect(unread).toHaveCount(0)
})
