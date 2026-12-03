// You asked's answer opens in place, and the ticket offers what the Dashboard
// offers (R263, BAT-77). On the Dashboard, More opens impl-2's long answer whole
// inside lead's row and Less closes it; the row's title stays the link to
// the ticket. On the ticket, lead, who asked, sees Accept, Reply and Reopen
// under impl-2's answer while You asked counts it: Reply opens the composer
// on the same page as a note naming impl-2 (R268), Accept clears You
// asked's count on the Dashboard, Reopen leaves the question open and not
// counted; once lead's reply posts, impl-2's wait wakes for it, the
// question stays answered, and the three leave with the count (R267). Reopen's title
// and accessible description say what it does. ana, a member who did not
// ask, sees none of them.
import type { Page } from '@playwright/test'
import { agentOn, humanOn, want } from './support/api'
import { expect, test } from './support/fixtures'
import type { Lead } from './support/fixtures'
import { counts } from './support/needs'
import { opensAsNote, postsReply } from './support/reply'
import { append, key as idemKey } from './support/ticket'

const Q = 'Did October’s export include refunds?'
const A = [
  'Yes. Refunds are rows with a negative total: 214 of them, in the same file as the sales, dated the day the refund was paid.',
  'The export keeps them apart from chargebacks, which have their own file; the two together match the bank’s statement to the cent.',
].join('\n\n')
const REOPEN = 'The answer doesn’t settle it: your question opens again for impl-2'

// A question ticket as Ask makes it, lead's question on it, and impl-2's long answer.
async function answered(lead: Lead) {
  const impl = await agentOn(lead.web, 'PA', 'impl-2', 'box-b', 'implementer')
  const t = want(await lead.web.call('POST', '/v1/workspaces/PA/tickets', { title: Q, type: 'task', priority: 'normal', labels: ['question'], assignees: ['impl-2'], idempotency_key: idemKey('create') }), 201, 'ticket.create').ticket.key as string
  const q = await append(lead.web, t, { type: 'question', body: Q, fields: { addressee: 'impl-2' } })
  const a = await append(impl.session, t, { type: 'answer', body: A, fields: { target: q } })
  return { t, q, a, impl }
}

const askedRow = (page: Page, q: string) => page.locator('[data-testid="needs-section"][data-section="answer"]').locator(`li[data-object="${q}"]`)
const underAnswer = (page: Page, a: string) => page.locator(`#entry-${a}`).getByTestId('ticket-asked')

test('The Dashboard: More opens the answer whole inside the row, Less closes it, and the title stays the link to the ticket', async ({ leadPage: page, lead }) => {
  const { t, q, a } = await answered(lead)
  await page.goto('/')
  const row = askedRow(page, q)
  const more = row.getByTestId('needs-answer-more')
  await expect(more).toHaveText('More')
  await expect(more).toHaveAttribute('aria-expanded', 'false')
  await expect(row.getByTestId('needs-answer-whole')).toHaveCount(0)
  // The answer's line stays one line, cut, on a phone too, where a reply's line wraps (R263, BAT-118).
  const lines = await row.getByTestId('needs-answer').locator(':scope > span').last().evaluate((el) => Math.round(el.getBoundingClientRect().height / parseFloat(getComputedStyle(el).lineHeight)))
  expect(lines, 'the answer\'s line, in lines').toBe(1)
  await more.click()
  await expect(more).toHaveText('Less')
  await expect(more).toHaveAttribute('aria-expanded', 'true')
  const whole = row.getByTestId('needs-answer-whole')
  await expect(whole).toContainText('match the bank’s statement to the cent.')
  await expect(whole.locator('p')).toHaveCount(2)
  await expect(page).toHaveURL(/\/$/)
  // The title opens the ticket at the answer, never a composer (R270; spec 134).
  await expect(row.getByTestId('needs-row-link')).toHaveAttribute('href', `/t/${t}#entry-${a}`)
  await expect(row.getByTestId('needs-reopen')).toHaveAttribute('title', REOPEN)
  await expect(row.getByTestId('needs-reopen')).toHaveAccessibleDescription(REOPEN)
  await more.click()
  await expect(more).toHaveText('More')
  await expect(whole).toHaveCount(0)
})

test('the ticket: lead sees Accept, Reply and Reopen under impl-2’s answer; Reply opens a note naming impl-2 there, and Accept clears You asked’s count', async ({ leadPage: page, lead }) => {
  const { t, q, a } = await answered(lead)
  expect((await counts(lead.web)).answers).toBe(1)
  await page.goto(`/t/${t}`)
  const acts = underAnswer(page, a)
  await expect(acts.getByTestId('needs-accept')).toBeVisible()
  await expect(acts.getByTestId('needs-reply')).toBeVisible()
  await expect(acts.getByTestId('needs-reopen')).toHaveAttribute('title', REOPEN)
  await expect(acts.getByTestId('needs-reopen')).toHaveAccessibleDescription(REOPEN)
  await expect(page.locator(`#entry-${q}`).getByTestId('ticket-asked')).toHaveCount(0)
  await acts.getByTestId('needs-reply').click()
  const composer = await opensAsNote(page, 'impl-2', t)
  await expect(page).toHaveURL(new RegExp(`/t/${t}$`))
  // Holding only what it opened with, it closes without asking.
  await composer.getByRole('button', { name: 'Cancel' }).click()
  await expect(composer).toHaveCount(0)
  await acts.getByTestId('needs-accept').click()
  const toast = page.getByRole('status').filter({ hasText: `You accepted impl-2’s answer. ${t} stays open: its move to` })
  await expect(toast).toBeVisible()
  await expect(acts).toHaveCount(0)
  expect((await counts(lead.web)).answers).toBe(0)
  await page.goto('/')
  await expect(askedRow(page, q)).toHaveCount(0)
})

test('the ticket: Reply’s note to impl-2 posts, wakes impl-2’s wait, leaves the question answered, and Accept, Reply and Reopen leave with You asked’s count', async ({ leadPage: page, lead }) => {
  const { t, q, a, impl } = await answered(lead)
  expect((await counts(lead.web)).answers).toBe(1)
  await page.goto(`/t/${t}`)
  const acts = underAnswer(page, a)
  await expect(acts.getByTestId('needs-accept')).toBeVisible()
  await acts.getByTestId('needs-reply').click()
  await postsReply(page, lead.web, impl, t, q, a)
  await expect(page.getByTestId('ticket-asked')).toHaveCount(0)
  expect((await counts(lead.web)).answers).toBe(0)
})

test('the ticket: Reopen leaves the question open, and the Dashboard lists it not counted', async ({ leadPage: page, lead }) => {
  const { t, a } = await answered(lead)
  await page.goto(`/t/${t}`)
  await underAnswer(page, a).getByTestId('needs-reopen').click()
  await expect(page.getByRole('status').filter({ hasText: `Your question on ${t} is open again.` })).toBeVisible()
  await expect(underAnswer(page, a)).toHaveCount(0)
  expect((await counts(lead.web)).answers).toBe(0)
  await page.goto('/')
  await expect(page.locator('[data-testid="needs-section"][data-section="answer"]').getByTestId('needs-asked')).toHaveText(/You asked\s*1\s*· not counted/)
})

test('someone else viewing the ticket sees none of them', async ({ leadPage: page, lead, baton, context }) => {
  const { t, a } = await answered(lead)
  await page.goto(`/t/${t}`)
  await expect(underAnswer(page, a).getByTestId('needs-accept')).toBeVisible()
  const ana = await humanOn(lead.web, 'PA', 'ana', 'member', ['implementer'])
  await context.clearCookies()
  await context.addCookies([ana.browserCookie(baton.url)])
  await page.goto(`/t/${t}`)
  await expect(page.locator(`#entry-${a}`)).toContainText('match the bank’s statement to the cent.')
  await expect(page.getByTestId('ticket-asked')).toHaveCount(0)
  await expect(page.getByTestId('needs-reopen')).toHaveCount(0)
})
