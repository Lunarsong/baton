// Playwright test 199 (BAT-139; the owner's BAT-D82, option B): the page
// scrolls up and down as before, the columns reach at least the window's
// foot, and the board's sideways bar is pinned to the window's foot while
// the board is in view, on an empty, a one-ticket and a large board, in
// lanes too: a bar of its own, kept in step with the board both ways, the
// board's own bar hidden. The quick-action button keeps its room under the
// last row (D68). A phone shows one column and has no bar.
//
// The bars are drawn classic, as a Mac draws them with a mouse attached or
// "Show scroll bars: Always" (the owner's report): Chromium is started
// without --hide-scrollbars and the page is given the classic bar's
// pseudo-element styles (bypassCSP lets the test add its style element).
import type { Page } from '@playwright/test'
import { agentOn, want, type WebClient } from './support/api'
import { answersAtOnce } from './support/chromium'
import { heldTicket } from './support/claims'
import { move } from './support/decision'
import { boardReady, expect, showColumn, test } from './support/fixtures'
import { newTicket } from './support/ticket'

test.use({
  demo: false,
  bypassCSP: true,
  // One test runs in WebKit, which is given no switch of Chromium's.
  launchOptions: ({ browserName }, use) => use({ args: browserName === 'chromium' ? [answersAtOnce()] : [], ignoreDefaultArgs: ['--hide-scrollbars'] }),
})

async function openBoard(page: Page) {
  await page.goto('/w/PA/board')
  await boardReady(page)
  await page.addStyleTag({
    content: '::-webkit-scrollbar{width:15px;height:15px}::-webkit-scrollbar-track{background:#eee}::-webkit-scrollbar-thumb{background:#999;border:4px solid transparent;background-clip:padding-box;border-radius:999px}',
  })
  // A scroll bar's pseudo-element styles apply on the next layout of its box.
  await page.evaluate(() => {
    for (const el of [document.documentElement, ...Array.from(document.querySelectorAll<HTMLElement>('[data-testid="board"], [data-testid="board-bar"]'))]) {
      el.style.display = 'none'
      void el.offsetHeight
      el.style.display = ''
    }
  })
  // The board measures a size it hears on the next frame: the bar's new thickness.
  await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))))
}

interface Geo {
  win: number
  page: number
  scrollY: number
  bar: { top: number; bottom: number; height: number } | null
  boardOwnBar: number
  colBottoms: number[]
  spanWidth: number | null
  boardScrollWidth: number
}

const geo = (page: Page): Promise<Geo> =>
  page.evaluate(() => {
    const board = document.querySelector<HTMLElement>('[data-testid="board"]')!
    const bar = document.querySelector<HTMLElement>('[data-testid="board-bar"]')
    const r = bar?.getBoundingClientRect()
    return {
      win: document.documentElement.clientHeight,
      page: document.documentElement.scrollHeight,
      scrollY: Math.round(window.scrollY),
      bar: r ? { top: Math.round(r.top), bottom: Math.round(r.bottom), height: Math.round(r.height) } : null,
      boardOwnBar: board.offsetHeight - board.clientHeight,
      colBottoms: Array.from(board.querySelectorAll(':scope > section')).map((c) => Math.round(c.getBoundingClientRect().bottom)),
      spanWidth: bar ? (bar.firstElementChild as HTMLElement).offsetWidth : null,
      boardScrollWidth: board.scrollWidth,
    }
  })

/** The bar at the window's foot, as wide a scroll as the board's, the board's own bar hidden. */
async function pinned(page: Page, at: string): Promise<Geo> {
  const g = await geo(page)
  expect(g.bar, `${at}: the pinned bar`).not.toBeNull()
  expect(Math.abs(g.bar!.bottom - g.win), `${at}: the bar's foot is the window's`).toBeLessThanOrEqual(1)
  expect(g.bar!.height, `${at}: a classic bar`).toBeGreaterThanOrEqual(15)
  expect(g.boardOwnBar, `${at}: the board's own bar is hidden`).toBe(0)
  expect(g.spanWidth, `${at}: the bar scrolls as far as the board`).toBe(g.boardScrollWidth)
  return g
}

/** The two scrolls in step, each way. */
async function inStep(page: Page, at: string) {
  const board = page.getByTestId('board')
  const bar = page.getByTestId('board-bar')
  await board.evaluate((b) => (b.scrollLeft = 300))
  await expect.poll(() => bar.evaluate((b) => Math.round(b.scrollLeft)), { message: `${at}: the bar follows the board` }).toBe(300)
  await bar.evaluate((b) => (b.scrollLeft = 120))
  await expect.poll(() => board.evaluate((b) => Math.round(b.scrollLeft)), { message: `${at}: the board follows the bar` }).toBe(120)
  await board.evaluate((b) => (b.scrollLeft = 0))
  await expect.poll(() => bar.evaluate((b) => Math.round(b.scrollLeft))).toBe(0)
  // Each hears the other a frame late: the bar's echo of 200 arrives after
  // the board has moved on to 500 (as a key moves it card by card), and
  // must not pull it back.
  await board.evaluate(
    (b) =>
      new Promise<void>((done) => {
        b.scrollLeft = 200
        requestAnimationFrame(() => {
          b.scrollLeft = 500
          setTimeout(done, 300)
        })
      }),
  )
  expect(await board.evaluate((b) => Math.round(b.scrollLeft)), `${at}: the board stays where it moved`).toBe(500)
  await expect.poll(() => bar.evaluate((b) => Math.round(b.scrollLeft)), { message: `${at}: the bar follows it there` }).toBe(500)
  await board.evaluate((b) => (b.scrollLeft = 0))
  await expect.poll(() => bar.evaluate((b) => Math.round(b.scrollLeft))).toBe(0)
}

/** No card under the quick-action button. */
const underButton = (page: Page) =>
  page.evaluate(() => {
    const q = document.querySelector('[data-quick-actions] button, [data-quick-actions] a')?.getBoundingClientRect()
    if (!q) return ['no quick-action button']
    return Array.from(document.querySelectorAll('[data-testid="card"]'))
      .filter((c) => {
        const r = c.getBoundingClientRect()
        return r.right > q.left && r.left < q.right && r.bottom > q.top && r.top < q.bottom
      })
      .map((c) => c.getAttribute('data-key'))
  })

async function projectA(lead: WebClient) {
  want(await lead.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create')
}

test('@desktop @webkit the sideways bar is pinned to the window\'s foot on an empty, a one-ticket and a large board, in step with the board, and the columns reach the foot', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  await projectA(lead.web)

  // Empty and one ticket: the page does not scroll, the wells reach the bar.
  for (const world of ['empty', 'one']) {
    if (world === 'one') await newTicket(lead.web, 'Refund to the card the customer paid with')
    await openBoard(page)
    const g = await pinned(page, world)
    expect(g.page, `${world}: the page fits the window`).toBeLessThanOrEqual(g.win + 1)
    for (const b of g.colBottoms) expect(Math.abs(b - (g.bar!.top - 12)), `${world}: a well reaches the bar`).toBeLessThanOrEqual(1)
    await inStep(page, world)
    await expect(page.getByTestId('board-bar')).toHaveAttribute('aria-hidden', 'true')
    await expect(page.getByTestId('board-bar')).toHaveAttribute('tabindex', '-1')
  }

  // Large: fifteen in backlog and three in ready, taller than the window.
  for (let i = 2; i <= 15; i++) await newTicket(lead.web, `Refund case ${i}`)
  for (let i = 16; i <= 18; i++) {
    const k = await newTicket(lead.web, `Refund case ${i}`, { goal: `Refund case ${i}, as the customer expects.` })
    want(await move(lead.web, k, 'ready'), 200, 'ticket.transition to ready')
  }
  await openBoard(page)
  let g = await pinned(page, 'large, first screen')
  expect(g.page, 'large: the page scrolls up and down').toBeGreaterThan(g.win + 200)
  await inStep(page, 'large')
  await page.evaluate(() => window.scrollTo(0, 400))
  await pinned(page, 'large, part way')
  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight))
  g = await pinned(page, 'large, the foot')
  // At the foot, the tallest well ends at the bar and its last card clears the quick-action button.
  expect(Math.max(...g.colBottoms) - (g.bar!.top - 12)).toBeLessThanOrEqual(1)
  expect(await underButton(page), 'cards under the quick-action button').toEqual([])
  await page.getByTestId('board').evaluate((b) => (b.scrollLeft = b.scrollWidth))
  expect(await underButton(page), 'cards under the quick-action button, the board scrolled to its end').toEqual([])
})

test('@desktop lanes by holder keep the pinned bar, in step with the board', async ({ leadPage: page, lead }) => {
  await projectA(lead.web)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-b', 'implementer')
  await heldTicket(lead.web, impl, 'Retry the payment call once on a timeout')
  await openBoard(page)
  await expect(page.getByTestId('lane')).not.toHaveCount(0)
  await pinned(page, 'lanes')
  await inStep(page, 'lanes')
})

test('@desktop where scroll bars take no room, the pinned bar keeps 10 px of transparent room for the thumb', async ({ leadPage: page, lead }) => {
  await projectA(lead.web)
  await newTicket(lead.web, 'Refund to the card the customer paid with')
  await page.goto('/w/PA/board')
  await boardReady(page)
  // Bars that take no room, as a Mac with only a trackpad draws them.
  await page.addStyleTag({ content: '::-webkit-scrollbar{display:none}' })
  await page.evaluate(() => {
    for (const el of [document.documentElement, ...Array.from(document.querySelectorAll<HTMLElement>('[data-testid="board"], [data-testid="board-bar"]'))]) {
      el.style.display = 'none'
      void el.offsetHeight
      el.style.display = ''
    }
  })
  await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))))
  const bar = page.getByTestId('board-bar')
  await expect.poll(() => bar.evaluate((b: HTMLElement) => b.offsetHeight), { message: 'the bar keeps room for an overlay thumb' }).toBeGreaterThanOrEqual(10)
  expect(await bar.evaluate((b: HTMLElement) => b.offsetHeight - b.clientHeight), 'the bar takes no room of its own').toBe(0)
  expect(await bar.evaluate((b) => getComputedStyle(b).backgroundColor), 'the room is transparent').toBe('rgba(0, 0, 0, 0)')
  const g = await geo(page)
  expect(Math.abs(g.bar!.bottom - g.win), "the bar's foot is the window's").toBeLessThanOrEqual(1)
  expect(g.boardOwnBar, "the board's own bar is hidden").toBe(0)
  for (const b of g.colBottoms) expect(Math.abs(b - (g.bar!.top - 12)), 'a well reaches the bar').toBeLessThanOrEqual(1)
})

test('@phone a phone shows one column with no sideways bar, as before', async ({ leadPage: page, lead }) => {
  await projectA(lead.web)
  for (let i = 1; i <= 3; i++) await newTicket(lead.web, `Refund case ${i}`)
  await page.goto('/w/PA/board')
  await boardReady(page)
  await showColumn(page, 'backlog')
  await expect(page.getByTestId('card')).toHaveCount(3)
  await expect(page.getByTestId('board-bar')).toHaveCount(0)
  expect(await page.getByTestId('board').evaluate((b) => getComputedStyle(b).minHeight)).toBe('0px')
})
