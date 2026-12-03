// Playwright test p20 (the polish batch, round 0's second stage; rulings R99
// and R416): a decision card's context is open by default above the
// options, under a clear header (the raiser's own heading when the context
// starts with one), the recommendation named in Details below, its reason
// on the recommended option (R466); each option's explanation shows under
// it, and an option with only its label sits evenly in its tile; an
// answered decision's The request has the context, the options, then the
// Links (R467); and a context of up to about 600 characters
// shows whole, while a longer one with no bold leads shows its first
// paragraph, then the rest as one part that opens in place (R466).
import { agentOn, want } from './support/api'
import { answer, OPTIONS, raise } from './support/decision'
import { expect, test } from './support/fixtures'
import type { Locator } from '@playwright/test'

/** a's bottom is at or above b's top (R416: the context above the options). */
async function expectAbove(a: Locator, b: Locator) {
  const [x, y] = await Promise.all([a.boundingBox(), b.boundingBox()])
  expect(x!.y + x!.height).toBeLessThanOrEqual(y!.y + 1)
}

test('the context is open above the options under the raiser’s heading, the recommendation in Details below, and each option’s explanation shows under it', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const d = await raise(impl.session, { context: '## What the terms page says\n\nThe terms apply the code before the gift card.' })
  await page.goto(`/d/${d.key}`)
  const card = page.getByTestId('decision-card')
  const context = card.getByTestId('card-context-above')
  await expect(context.getByRole('heading', { name: 'What the terms page says' })).toBeVisible()
  await expect(context).toContainText('The terms apply the code before the gift card.')
  await expectAbove(context, card.getByTestId('option').first())
  const details = card.getByTestId('card-details')
  // One mark between the letter and the label (round 1, R1-71). The reason
  // is on the recommended option, so Details says it no second time (R466).
  await expect(details).toContainText('Recommended: A, Discount first.')
  await expect(card.locator('[data-testid="option"][data-option="A"]').getByTestId('option-rec-reason')).toContainText('Matches the terms; smallest change.')
  await expect(details).not.toContainText('Matches the terms; smallest change.')
  // Open by default.
  await expect(details.getByTestId('card-details-toggle')).toHaveAttribute('aria-expanded', 'true')
  await expectAbove(card.getByTestId('option').last(), details)
  // Each explanation under its option, not in the details.
  for (const o of OPTIONS) await expect(card.getByTestId('option').filter({ hasText: o.label }).getByTestId('option-explanation')).toHaveText(o.explanation)
})

test('an option with only its label sits evenly in its tile: as much space over its words as under them', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const d = await raise(impl.session, {
    question: 'Which cards does checkout take?',
    options: [
      { key: 'A', label: 'Bank cards and PayPal' },
      { key: 'B', label: 'Bank cards only', explanation: 'One payment form to keep.' },
    ],
    recommendation: { option: 'B', reason: 'One form to keep.' },
  })
  await page.goto(`/d/${d.key}`)
  const tile = page.getByTestId('decision-card').locator('[data-testid="option"][data-option="A"]')
  const [t, l, m] = await Promise.all([tile.boundingBox(), tile.getByTestId('option-label').boundingBox(), tile.getByTestId('option-mark').boundingBox()])
  const gaps = (b: { y: number; height: number }) => [Math.round(b.y - t!.y), Math.round(t!.y + t!.height - b.y - b.height)]
  const [lo, lu] = gaps(l!)
  const [mo, mu] = gaps(m!)
  expect(Math.abs(lo - lu), `the label: ${lo} over, ${lu} under`).toBeLessThanOrEqual(1)
  expect(Math.abs(mo - mu), `the mark: ${mo} over, ${mu} under`).toBeLessThanOrEqual(1)
})

test('a context of text alone, with no heading of its own, is under "Why this is asked" above the options, on its page and on Decide (R416)', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const d = await raise(impl.session, { context: 'The run showed a one-cent difference.' })
  for (const url of [`/d/${d.key}`, '/decide']) {
    await page.goto(url)
    if (url === '/decide') {
      // A phone has the card open under the tabs; a desktop opens it from its row.
      const row = page.locator('[data-testid="decide-row"], [data-testid="queue-card"]').first()
      await expect(row).toHaveAttribute('data-key', d.key)
      if ((await row.getAttribute('data-testid')) === 'decide-row') await row.getByRole('link').click()
    }
    const card = page.getByTestId('decision-card')
    const context = card.getByTestId('card-context-above')
    await expect(context.getByRole('heading', { name: 'Why this is asked' })).toBeVisible()
    await expect(context).toContainText('The run showed a one-cent difference.')
    await expectAbove(context, card.getByTestId('option').first())
  }
})

test('a context that is only a heading titles the Details below the options, and nothing shows above them (R423)', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const d = await raise(impl.session, { context: '## What the terms page says' })
  await page.goto(`/d/${d.key}`)
  const card = page.getByTestId('decision-card')
  await expect(card.getByTestId('option').first()).toBeVisible()
  await expect(card.getByTestId('card-context-above')).toHaveCount(0)
  const details = card.getByTestId('card-details')
  await expect(details.getByRole('heading', { name: 'What the terms page says' })).toBeVisible()
  await expect(details).toContainText('Recommended: A, Discount first.')
  await expectAbove(card.getByTestId('option').last(), details)
})

test('an answered decision’s The request has the context, then the options, then the Links (R416, R467)', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const d = await raise(impl.session, { context: 'The run showed a one-cent difference.', looks: [{ url: 'https://previews.example.org/receipt', label: 'The receipt today', kind: 'design' }] })
  want(await answer(lead.web, d.key, { kind: 'option', option: 'A' }), 201, 'decision.answer')
  await page.goto(`/d/${d.key}`)
  const request = page.getByTestId('decision-request')
  const context = request.getByText('The run showed a one-cent difference.')
  await expect(context).toBeVisible()
  await expectAbove(context, request.getByLabel("The request's options"))
  await expectAbove(request.getByLabel("The request's options"), request.getByTestId('look-first'))
})

test('a long context with no bold leads shows its first paragraph, then the rest as one part that opens in place (R466)', async ({ leadPage: page, lead }, ti) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const long = Array.from({ length: 40 }, (_, i) => `Line ${i + 1} of the context.`).join('\n\n')
  const d = await raise(impl.session, { context: long })
  await page.goto(`/d/${d.key}`)
  const context = page.getByTestId('card-context')
  await expect(context).toHaveAttribute('data-mode', 'parts')
  await expect(page.getByTestId('context-meta')).toHaveText('1 part · about 1 minute to read')
  await expect(context.getByTestId('context-summary')).toHaveText('Line 1 of the context.')
  const part = context.getByTestId('context-part')
  await expect(part).toHaveCount(1)
  const toggle = part.getByTestId('context-part-toggle')
  await expect(toggle).toContainText('The rest of the context')
  await expect(toggle).toContainText('Line 2 of the context.')
  await expect(toggle).toHaveAttribute('aria-expanded', 'false')
  await expect(context.getByText('Line 40 of the context.')).toHaveCount(0)
  if (ti.project.name === 'phone') expect((await toggle.boundingBox())!.height).toBeGreaterThanOrEqual(44)
  await toggle.click()
  await expect(toggle).toHaveAttribute('aria-expanded', 'true')
  await expect(part).toHaveAttribute('data-open', 'true')
  await expect(context.getByText('Line 40 of the context.')).toBeVisible()
})

test('a context of up to about 600 characters shows whole, with nothing to open, on a desktop and a phone (R466)', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const long = Array.from({ length: 14 }, (_, i) => `Line ${i + 1} of the context.`).join('\n\n')
  const d = await raise(impl.session, { context: long })
  await page.goto(`/d/${d.key}`)
  await expect(page.getByTestId('card-context')).toHaveAttribute('data-mode', 'whole')
  await expect(page.getByTestId('card-context').getByText('Line 14 of the context.')).toBeVisible()
  await expect(page.getByTestId('context-part-toggle')).toHaveCount(0)
  await expect(page.getByTestId('context-meta')).toHaveCount(0)

  const short = await raise(impl.session, { question: 'A short one?', context: 'One line.' })
  await page.goto(`/d/${short.key}`)
  await expect(page.getByTestId('card-context')).toHaveText('One line.')
  await expect(page.getByTestId('context-part-toggle')).toHaveCount(0)
})

// R127 #4, #6 and #9 (the look step): a trade-off shows whole; each link in
// the context shows the host its address parses to, then where that host
// opens, and its name says so and that it opens in a new tab; evidence shows
// its kind, its host and the end of its path, never the raw address; and no
// link sits inside an option's click area.
test('a decision’s links say where they open, its evidence shows its kind, host and path end, and a trade-off shows whole', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const long = 'Shows the most at once with small pictures, and the whole trade-off stays readable at every width, however long it runs, because it is never cut to two lines.'
  const r = await impl.session.call('POST', '/v1/workspaces/PA/decisions', {
    question: 'Which layout does the gift card page take?',
    kind: 'scope',
    addressee: 'lead',
    idempotency_key: `p20-where-${Date.now()}`,
    options: [
      { key: 'GRID', label: 'A grid of cards', explanation: 'Four to a row.', trade_off: long },
      { key: 'LIST', label: 'One list', explanation: 'One a row.', trade_off: 'Easy to scan by price.' },
    ],
    recommendation: { option: 'GRID', reason: 'The designs sell the card.' },
    fields: {
      context: 'Both are in the [mock-up](http://127.0.0.1:8765/gift-cards.html), on [staging](http://10.0.4.12:3000/checkout) and in the [checkout spec](https://docs.example.com/checkout/terms). The bare one: http://192.168.1.20:5173/cart',
      evidence: [{ url: 'https://git.example.com/shop/web/tree/gift-card-layouts', url_kind: 'branch' }],
    },
  })
  expect(r.status).toBe(201)
  await page.goto(`/d/${r.body.decision.key}`)
  const card = page.getByTestId('decision-card')
  const context = card.getByTestId('card-context')
  await expect(context.getByRole('link', { name: 'mock-up (on 127.0.0.1:8765, only on the computer that runs it; opens in a new tab)' })).toBeVisible()
  await expect(context.getByRole('link', { name: 'staging (on 10.0.4.12:3000, only on its local network; opens in a new tab)' })).toBeVisible()
  await expect(context.getByRole('link', { name: 'checkout spec (on docs.example.com; opens in a new tab)' })).toBeVisible()
  await expect(context.getByRole('link', { name: 'http://192.168.1.20:5173/cart (only on its local network; opens in a new tab)' })).toBeVisible()
  // For the eye: the host after each link, then where it opens; a bare address names its host once.
  await expect(context.locator('[data-link-host]')).toHaveText(['127.0.0.1:8765', '10.0.4.12:3000', 'docs.example.com'])
  await expect(context.locator('[data-link-where]')).toHaveText(['only on the computer that runs it', 'only on its local network', 'only on its local network'])
  for (const a of await context.locator('a[href]').all()) {
    await expect(a).toHaveAttribute('target', '_blank')
    await expect(a).toHaveAttribute('rel', 'noopener noreferrer nofollow')
  }
  // Evidence: its kind, then its host and the end of its path; the whole address only in the title.
  const ev = card.getByTestId('evidence')
  await expect(ev).toContainText('Evidence')
  await expect(ev).toContainText('Branch')
  await expect(ev.getByRole('link', { name: 'git.example.com › …/gift-card-layouts (opens in a new tab)' })).toHaveAttribute('title', 'https://git.example.com/shop/web/tree/gift-card-layouts')
  await expect(ev).not.toContainText('https://')
  // The trade-off is whole: its box is as tall as its text.
  const trade = card.getByTestId('option').first().getByTestId('option-trade-off')
  await expect(trade).toHaveText(long)
  expect(await trade.evaluate((e) => e.scrollHeight <= e.clientHeight + 1)).toBe(true)
  // Nothing in an option's click area is a link.
  await expect(card.getByTestId('option').locator('a')).toHaveCount(0)
})
