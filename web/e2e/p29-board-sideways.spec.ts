// Playwright test p29: on a desktop the board scrolls sideways inside its
// own box, and the page never does. A card's visually hidden words (its
// age, its priority's name, a column's count) are absolutely positioned,
// so each takes the nearest positioned ancestor as its containing block;
// the board's scroll box is one, so they stay inside it rather than
// widening the page. The kit Dialog's body is one too, so the composer's
// hidden label stays in the panel's scrolling body rather than scrolling
// the whole panel.
//
// The world: the demo's Basic workflow with a card in each of its nine
// states, so cards sit in columns past the window's right edge, at 1280 x
// 800 and 1440 x 900, in both themes. The last column, duplicate (R431),
// has its "…" menu and its card's in-place ticket wholly in view.
import type { Locator, Page } from '@playwright/test'
import { want, type WebClient } from './support/api'
import { move } from './support/decision'
import { boardReady, column, expect, test } from './support/fixtures'
import { reviewFirst } from './support/needs'
import { appendAll, key, newTicket, setLook, type SummaryText } from './support/ticket'

const STATES = ['backlog', 'ready', 'in-progress', 'in-review', 'awaiting-approval', 'approved', 'done', 'wont-fix', 'duplicate']
const LAST = 'duplicate'

/** The forward path from backlog, and what a state on it needs on entry. */
const PATH = ['ready', 'in-progress', 'in-review', 'awaiting-approval', 'approved', 'done']
const FIELDS: Record<string, Record<string, unknown>> = {
  'in-review': { head_revision: 'a1b2c3d4', verification: [{ check: 'unit tests', result: 'pass', evidence: 'go test ./... ok' }] },
  done: { merged_revision: 'b2c3d4e5' },
  'wont-fix': { wont_fix_reason: 'Not doing it this year.' },
}

/**
 * A new ticket moved from backlog to a state, one move at a time, or for
 * duplicate, which ticket.mark_duplicate alone enters, merged into a new
 * ticket; its key.
 */
async function ticketIn(web: WebClient, state: string, summary: SummaryText = {}): Promise<string> {
  const t = await newTicket(web, `Receipts: a card in ${state}, with a title long enough to wrap`, { goal: `It sits in ${state}.`, ...summary })
  if (state === 'duplicate') {
    const of = await newTicket(web, 'Receipts: the ticket a duplicate is merged into', { goal: 'It keeps the work.' })
    const version = want(await web.call('GET', `/v1/tickets/${t}`), 200, 'ticket.get').ticket.version
    want(await web.call('POST', `/v1/tickets/${t}/duplicate`, { of, expected_version: version, reason: 'The same receipt layout.', idempotency_key: key('duplicate') }), 200, `${t} a duplicate of ${of}`)
    return t
  }
  const way = state === 'wont-fix' ? ['wont-fix'] : PATH.slice(0, PATH.indexOf(state) + 1)
  for (const to of way) {
    await reviewFirst(web, t, to)
    want(await move(web, t, to, FIELDS[to] ? { fields: FIELDS[to] } : {}), 200, `${t} to ${to}`)
  }
  return t
}

/**
 * Gives every column a card, and the last column a ticket with a long
 * history, whose in-place panel scrolls; that ticket's key.
 */
async function everyColumnHolds(web: WebClient): Promise<string> {
  const last = await ticketIn(web, LAST, {
    status: 'The receipt lists the discount, then the gift card, then the tax line, as the terms page does. '.repeat(4).trim(),
    next_step: 'Check the emailed receipt and the printed one against the same order, and note any line that differs. '.repeat(2).trim(),
  })
  await appendAll(
    web,
    last,
    Array.from({ length: 12 }, (_, i) => ({ type: 'status', body: `Status ${i + 1}: the receipt layout was checked against the totals once more, and nothing changed.` })),
  )
  const before = want(await web.call('GET', '/v1/workspaces/PA/board'), 200, 'board.get')
  for (const c of before.columns as { state: string; count: number }[]) if (c.count === 0) await ticketIn(web, c.state)
  const board = want(await web.call('GET', '/v1/workspaces/PA/board'), 200, 'board.get')
  const cols = board.columns as { state: string; count: number }[]
  expect(cols.map((c) => c.state), "the Basic workflow's nine states").toEqual(STATES)
  for (const c of cols) expect(c.count, `a card in ${c.state}`).toBeGreaterThan(0)
  return last
}

/** The page's width against the window's, and how far the window is scrolled sideways. */
const pageWidth = (page: Page) =>
  page.evaluate(() => ({ scrollWidth: document.documentElement.scrollWidth, clientWidth: document.documentElement.clientWidth, innerWidth: window.innerWidth, scrollX: window.scrollX }))

/** Where the app bar, its brand and the page's title sit. */
const anchors = (page: Page) =>
  page.evaluate(() => {
    const x = (el: Element | null) => (el ? Math.round(el.getBoundingClientRect().left) : null)
    return { bar: x(document.querySelector('header')), brand: x(document.querySelector('a[aria-label="Baton: Dashboard"]')), title: x(document.querySelector('h1')) }
  })

/**
 * The absolutely positioned elements in a scroll box whose containing block
 * lies outside it: each escapes the box's clip and scrolls what is around it.
 */
const escapes = (box: Locator) =>
  box.evaluate((root) => {
    const out: string[] = []
    for (const el of Array.from(root.querySelectorAll<HTMLElement>('*'))) {
      if (getComputedStyle(el).position !== 'absolute') continue
      const cb = el.offsetParent
      if (cb && !root.contains(cb)) out.push(`${el.tagName.toLowerCase()} "${(el.textContent ?? '').trim().slice(0, 40)}"`)
    }
    return out
  })

/**
 * Whether an element is wholly in view and on top: the top-most element at
 * each of its corners, just inside its rounding, is it or within it, so
 * neither a scroll box's clip, the window's edge nor the app bar hides any
 * of it.
 */
const onTop = (el: Locator) =>
  el.evaluate((node) => {
    const r = node.getBoundingClientRect()
    if (r.left < 0 || r.top < 0 || r.right > window.innerWidth || r.bottom > window.innerHeight) return false
    const k = (parseFloat(getComputedStyle(node).borderTopLeftRadius) || 0) + 2
    const at = (x: number, y: number) => {
      const hit = document.elementFromPoint(x, y)
      return !!hit && (hit === node || node.contains(hit))
    }
    return at(r.left + k, r.top + k) && at(r.right - k, r.top + k) && at(r.left + k, r.bottom - k) && at(r.right - k, r.bottom - k)
  })

const focusedCard = (page: Page) => page.evaluate(() => (document.activeElement as HTMLElement | null)?.dataset?.cardLink ?? null)

for (const theme of ['dark', 'light'] as const) {
  for (const [width, height] of [
    [1280, 800],
    [1440, 900],
  ] as const) {
    test(`the board scrolls sideways in its own box and the page never does, at ${width} x ${height} (${theme}) @desktop @webkit`, async ({ leadPage: page, lead }) => {
      test.setTimeout(90_000)
      const peekKey = await everyColumnHolds(lead.web)
      // The look is set on the account before the board first loads, so the
      // board loads under it with no reload (a reload while the first load's
      // reads are in flight is the flaky WebKit navigation the polish results
      // record).
      await setLook(lead, theme)
      await page.setViewportSize({ width, height })
      await page.goto('/w/PA/board')
      await expect(page.locator('html')).toHaveAttribute('data-theme', theme)
      await boardReady(page)
      const board = page.getByTestId('board')
      const lastCards = column(page, LAST).getByTestId('card')
      await expect(lastCards.first()).toBeAttached()

      // The board is wider than the window: its last column starts past the
      // right edge. The page is no wider than the window, and nothing in
      // the board takes a containing block outside it.
      const scroll = await board.evaluate((el) => ({ width: el.scrollWidth, client: el.clientWidth }))
      expect(scroll.width, 'the board is wider than its box').toBeGreaterThan(scroll.client)
      expect(await lastCards.first().evaluate((el) => el.getBoundingClientRect().left)).toBeGreaterThan(width)
      expect(await pageWidth(page)).toEqual({ scrollWidth: width, clientWidth: width, innerWidth: width, scrollX: 0 })
      expect(await escapes(board), 'nothing absolutely positioned in the board escapes its scroll box').toEqual([])
      const home = await anchors(page)
      expect(home.bar).toBe(0)

      // Scrolled to its last column, the board moves in its own box.
      await board.evaluate((el) => el.scrollTo({ left: el.scrollWidth, behavior: 'instant' }))
      await expect.poll(() => board.evaluate((el) => el.scrollLeft)).toBeGreaterThan(0)
      expect(await pageWidth(page)).toEqual({ scrollWidth: width, clientWidth: width, innerWidth: width, scrollX: 0 })
      await board.evaluate((el) => el.scrollTo({ left: 0, behavior: 'instant' }))

      // From the keyboard: l across the columns to the last, then j down to
      // its last card. Each focused card scrolls into view in the board's
      // box; the window stays where it was.
      const lastKey = await lastCards.last().getAttribute('data-key')
      await expect.poll(() => focusedCard(page), 'the first card has focus once the board is usable').not.toBeNull()
      for (let i = 0; i < STATES.length && (await lastCards.locator('[data-card-link]:focus').count()) === 0; i++) await page.keyboard.press('l')
      for (let i = 0; i < 20 && (await focusedCard(page)) !== lastKey; i++) await page.keyboard.press('j')
      expect(await focusedCard(page)).toBe(lastKey)
      const lastCard = lastCards.last()
      expect(await board.evaluate((el) => el.scrollLeft), 'the board scrolled to show the card').toBeGreaterThan(0)
      const inBox = await lastCard.evaluate((el) => {
        const r = el.getBoundingClientRect()
        const b = el.closest('[data-testid="board"]')!.getBoundingClientRect()
        return r.left >= b.left - 1 && r.right <= b.right + 1
      })
      expect(inBox, 'the focused card is wholly inside the board').toBe(true)
      expect(await pageWidth(page)).toEqual({ scrollWidth: width, clientWidth: width, innerWidth: width, scrollX: 0 })
      expect(await anchors(page), 'the app bar, its brand and the title have not moved').toEqual(home)

      // The window has nowhere to scroll sideways: not by script, not by a
      // sideways wheel over the app bar.
      await page.evaluate(() => window.scrollTo({ left: 300, top: 0, behavior: 'instant' }))
      await page.mouse.move(width / 2, 20)
      await page.mouse.wheel(300, 0)
      await expect.poll(() => page.evaluate(() => window.scrollX)).toBe(0)
      expect(await anchors(page)).toEqual(home)

      // The last column's "…" opens its menu wholly in view, over the board.
      const lastHead = page.locator(`[data-testid="column-head"][data-state="${LAST}"]`)
      const more = lastHead.getByRole('button', { name: `More for ${LAST}` })
      await more.click()
      const menu = lastHead.getByTestId('column-more-panel')
      await expect(menu).toBeVisible()
      await expect(menu).toBeInViewport({ ratio: 1 })
      expect(await onTop(menu), 'the menu is wholly in view and on top').toBe(true)
      expect(await pageWidth(page)).toEqual({ scrollWidth: width, clientWidth: width, innerWidth: width, scrollX: 0 })
      // "…" again closes it (WebKit gives a clicked button no focus, so Esc,
      // which the menu hears from within it or its button, is not the way).
      await more.click()
      await expect(menu).toBeHidden()

      // Its card's ticket opens in place, wholly in view; the panel's body
      // scrolls, and the panel itself does not, so its head stays put.
      const target = column(page, LAST).locator(`[data-testid="card"][data-key="${peekKey}"]`)
      await target.scrollIntoViewIfNeeded()
      await target.getByRole('link').click()
      const peek = page.getByTestId('ticket-peek')
      await expect(peek).toBeVisible()
      await expect(peek.getByTestId('peek-entry').first()).toBeVisible()
      await expect(peek).toBeInViewport({ ratio: 1 })
      expect(await onTop(peek), 'the panel is wholly in view and on top').toBe(true)
      const body = peek.getByTestId('peek-body').locator('xpath=..')
      expect(await escapes(body), "nothing absolutely positioned in the panel's body escapes its scroll box").toEqual([])
      await body.evaluate((el) => el.scrollTo({ top: el.scrollHeight, behavior: 'instant' }))
      const panel = await peek.evaluate((el) => ({ scrollHeight: el.scrollHeight, clientHeight: el.clientHeight, scrollWidth: el.scrollWidth, clientWidth: el.clientWidth }))
      expect(panel.scrollHeight, 'the panel has no height of its own to scroll').toBe(panel.clientHeight)
      expect(panel.scrollWidth, 'nor width').toBe(panel.clientWidth)
      const head = peek.getByTestId('peek-title')
      const headAt = (await head.boundingBox())!.y
      const box = (await peek.boundingBox())!
      await page.mouse.move(box.x + box.width / 2, headAt + 4)
      await page.mouse.wheel(0, 400)
      await expect.poll(() => peek.evaluate((el) => el.scrollTop)).toBe(0)
      expect((await head.boundingBox())!.y).toBe(headAt)
      expect(await pageWidth(page)).toEqual({ scrollWidth: width, clientWidth: width, innerWidth: width, scrollX: 0 })
    })
  }
}
