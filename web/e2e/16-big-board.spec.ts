// Playwright test 16 (plan section 9): a board of 500 seeded cards is usable
// within 1.5 s (appendix C5) on the 1280x800 Chromium run. Usable means:
// from the start of navigation until every column is rendered with its
// count and the first card has keyboard focus, measured with the browser's
// performance marks (the board sets baton:board-usable at that moment).
import { want, type WebClient } from './support/api'
import { expect, test } from './support/fixtures'

const total = 500
const budgetMs = 1500

/** Runs fn over items, a few at a time. */
async function pool<T>(items: T[], n: number, fn: (x: T) => Promise<void>) {
  let i = 0
  await Promise.all(
    Array.from({ length: n }, async () => {
      while (i < items.length) await fn(items[i++])
    }),
  )
}

async function seed(web: WebClient): Promise<number> {
  const have = (await web.call('GET', '/v1/workspaces/PA/tickets', undefined, { limit: 1 })).body.total as number
  const n = total - have
  const labels = ['checkout', 'docs']
  await pool(
    Array.from({ length: n }, (_, i) => i),
    6,
    async (i) => {
      const r = await web.call('POST', '/v1/workspaces/PA/tickets', {
        idempotency_key: `e2e:big:${i}`,
        title: `Checkout flow: case ${i + 1} of the seeded board, with a title long enough to wrap once`,
        type: i % 3 ? 'task' : 'bug',
        priority: ['urgent', 'high', 'normal', 'low'][i % 4],
        labels: [labels[i % 2]],
        // Slice 2a: ready needs a goal, so the cards that move there have one.
        ...(i % 5 === 0 ? { summary: { goal: `Case ${i + 1} totals follow the decided rule.` } } : {}),
      })
      want(r, 201, 'ticket.create')
      // Every fifth card moves on, so more than one column is full.
      if (i % 5 === 0) want(await web.call('POST', `/v1/tickets/${r.body.ticket.key}/transition`, { expected_version: 1, to: 'ready' }), 200, 'ticket.transition')
    },
  )
  return n
}

test.describe('@desktop', () => {
  test('a board of 500 cards is usable within 1.5 s', async ({ leadPage: page, lead, browserName }) => {
    test.skip(browserName !== 'chromium', 'measured on the 1280x800 Chromium run')
    test.setTimeout(240_000)
    await seed(lead.web)
    const board = (await lead.web.call('GET', '/v1/workspaces/PA/board')).body
    const counted = board.columns.reduce((a: number, c: { count: number }) => a + c.count, 0)
    expect(counted).toBe(total)

    // Three loads: the first with a cold cache, then as a returning user.
    const timings: number[] = []
    for (let run = 0; run < 3; run++) {
      await page.goto('/w/PA/board')
      await page.waitForFunction(() => performance.getEntriesByName('baton:board-usable').length > 0, undefined, { timeout: 10_000 })
      const usable = await page.evaluate(() => performance.getEntriesByName('baton:board-usable')[0].startTime)
      timings.push(Math.round(usable))

      // At that mark: every column with its count, and the first card focused.
      const heads = page.getByTestId('column-head')
      await expect(heads).toHaveCount(board.columns.length)
      for (const c of board.columns as { state: string; count: number; wip?: number }[]) {
        await expect(page.locator(`[data-testid="column-head"][data-state="${c.state}"] [data-testid="column-count"]`)).toHaveText(c.wip ? `${c.count}/${c.wip}` : String(c.count))
      }
      const first = board.columns.find((c: { cards?: unknown[] }) => (c.cards ?? []).length > 0).cards[0].key
      expect(await page.evaluate(() => (document.activeElement as HTMLElement | null)?.dataset?.cardLink)).toBe(first)
      await page.goto('/workspaces')
    }
    test.info().annotations.push({ type: 'usable after (ms)', description: timings.join(', ') })
    console.log(`board of ${total} cards usable after ${timings.join(', ')} ms`)
    expect(Math.min(...timings), `usable within ${budgetMs} ms`).toBeLessThanOrEqual(budgetMs)
    expect(timings.filter((t) => t > budgetMs).length, 'at most one slow run of three').toBeLessThanOrEqual(1)
  })
})
