// Playwright test p32 (look step plan, sections 4.1 and 7; R127 #4, #6 and
// #9, beside p20's): a trade-off at its write limit (200 characters) shows
// whole at 1280 and at 390; a link whose words name one host and whose
// address goes to another shows the address's host, and where that opens;
// and following a link in the context or the evidence opens a new tab and
// chooses no option (R53, R64: nothing is answered from a link). Every
// evidence link says where it opens, a ticket entry's too (R128, R129).
import { agentOn, want } from './support/api'
import { expect, test } from './support/fixtures'
import { append, newTicket, openTicket } from './support/ticket'

test('a trade-off at its write limit shows whole; a link shows its address’s host; following a link chooses nothing', async ({ leadPage: page, lead, baton, context }) => {
  // Every address away from this server answers with an empty page, so a
  // followed link opens its tab without leaving this computer.
  const origin = new URL(baton.url).origin
  await context.route((u) => u.origin !== origin, (r) => r.fulfill({ status: 200, contentType: 'text/html', body: '<!doctype html><title>elsewhere</title>' }))

  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const whole = 'Shows every card at once and keeps each price readable, at the cost of a longer page on a phone and more scrolling before the gift card balance shows; worth it for the browsing it allows across a lot.'
  expect([...whole].length).toBe(200)
  const r = want(
    await impl.session.call('POST', '/v1/workspaces/PA/decisions', {
      question: 'Which layout does the gift card page take?',
      kind: 'scope',
      addressee: 'lead',
      idempotency_key: `p32-${Date.now()}`,
      options: [
        { key: 'GRID', label: 'A grid of cards', explanation: 'Four to a row.', trade_off: whole },
        { key: 'LIST', label: 'One list', explanation: 'One a row.', trade_off: 'Easy to scan by price.' },
      ],
      recommendation: { option: 'GRID', reason: 'The designs sell the card.' },
      fields: {
        context: 'The [docs.example.com terms page](http://127.0.0.1:4173/terms.html) is a copy on this computer.',
        evidence: [{ url: 'https://git.example.com/shop/web/pull/481', url_kind: 'pull_request' }],
      },
    }),
    201,
    'decision.raise',
  )
  await page.goto(`/d/${r.decision.key}`)
  const card = page.getByTestId('decision-card')

  // #4: the whole trade-off, as tall as its text, at this width.
  const trade = card.locator('[data-option="GRID"]').getByTestId('option-trade-off')
  await expect(trade).toHaveText(whole)
  expect(await trade.evaluate((e) => e.scrollHeight <= e.clientHeight + 1 && getComputedStyle(e).webkitLineClamp === 'none')).toBe(true)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth), 'no sideways scroll').toBe(true)

  // #6: the words name docs.example.com; the address goes to loopback, which is what shows.
  const context_ = card.getByTestId('card-context')
  const link = context_.getByRole('link', { name: 'docs.example.com terms page (on 127.0.0.1:4173, only on the computer that runs it; opens in a new tab)' })
  await expect(link).toBeVisible()
  await expect(context_.locator('[data-link-host]')).toHaveText(['127.0.0.1:4173'])

  // Following the context's link opens a tab and chooses nothing.
  const [tab] = await Promise.all([context.waitForEvent('page'), link.click()])
  await tab.close()
  // #9: evidence as its kind, host and path end; following it chooses nothing either.
  const ev = card.getByTestId('evidence').getByRole('link', { name: 'git.example.com › …/pull/481 (opens in a new tab)' })
  await expect(ev).toBeVisible()
  const [tab2] = await Promise.all([context.waitForEvent('page'), ev.click()])
  await tab2.close()
  await expect(card.locator('[data-testid="option"][data-chosen]')).toHaveCount(0)
  for (const radio of await card.getByTestId('option').getByRole('radio').all()) await expect(radio).not.toBeChecked()
  await expect(page.getByTestId('send')).toBeDisabled()
})

test('a ticket entry’s evidence says where each link opens, its host and path as ticket.html draws them (R129)', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const t = await newTicket(impl.session, 'Gift card codes in the order email', { goal: 'The order email masks each gift card code.' })
  await append(impl.session, t, {
    type: 'evidence',
    body: '41 of 41 runs pass.',
    confidence: 'verified',
    fields: { evidence_key: 'checkout-runs' },
    evidence: [{ url: 'http://127.0.0.1:4173/runs/41' }, { url: 'http://10.0.4.12:3000/runs/42' }, { url: 'https://ci.example.org/runs/9120' }],
  })
  await openTicket(page, t)
  const refs = page.getByTestId('entry-evidence')
  await expect(refs).toHaveCount(3)
  await expect(refs.nth(0).getByRole('link', { name: '127.0.0.1:4173/runs/41 (only on the computer that runs it; opens in a new tab)', exact: true })).toHaveAttribute('href', 'http://127.0.0.1:4173/runs/41')
  // After a loopback or private host, for the eye, where it opens; a public host alone.
  await expect(refs.nth(0).locator('span[aria-hidden="true"]')).toHaveText('only on the computer that runs it')
  await expect(refs.nth(1).locator('span[aria-hidden="true"]')).toHaveText('only on its local network')
  await expect(refs.nth(2).locator('span[aria-hidden="true"]')).toHaveCount(0)
  await expect(refs.nth(1).getByRole('link', { name: '10.0.4.12:3000/runs/42 (only on its local network; opens in a new tab)', exact: true })).toHaveAttribute('target', '_blank')
  await expect(refs.nth(2).getByRole('link', { name: 'ci.example.org/runs/9120 (opens in a new tab)', exact: true })).toBeVisible()
})
