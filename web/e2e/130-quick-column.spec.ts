// The quick-action button floats beside the page's cards where the window has
// room, and otherwise at the window's edge, over the content (BAT-76, R269,
// R317): where the gap between the cards' right edge and the window's fits
// the button and 16 pixels on each side (88), the button's left edge sits 16
// pixels right of the cards'; where the gap is narrower (the board, a phone,
// a window just wider than the content) the button keeps 16 pixels from the
// window's edge (12 on a phone), and the room under the page's last row lets
// scrolling to the end bring that row clear of it. It stays fixed as the page
// scrolls, rises over a bar pinned at the window's foot, and refits as the
// content's width changes. HF20_SHOTS names a folder for the pictures.
import type { Locator, Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { raise } from './support/decision'
import { expect, test } from './support/fixtures'
import type { Lead } from './support/fixtures'
import { needsWorld } from './support/needs'
import { shot } from './support/shots'
import { append, key as idemKey, newTicket, openTicket, setLook } from './support/ticket'

type Box = { x: number; y: number; width: number; height: number }

const box = async (l: Locator) => (await l.boundingBox())!
const right = async (l: Locator) => {
  const b = await box(l)
  return b.x + b.width
}

/** The window's width less any scrollbar: what a fixed box's right is measured from. */
const windowRight = (page: Page) => page.evaluate(() => document.documentElement.clientWidth)

const quick = (page: Page) => page.getByTestId('quick-actions')

/** The button's right edge is `gap` pixels in from the window's, within 2 pixels. */
async function expectAtWindow(page: Page, gap: number) {
  await expect(quick(page)).toBeVisible()
  await expect.poll(async () => Math.abs((await right(quick(page))) - ((await windowRight(page)) - gap))).toBeLessThanOrEqual(2)
}

const overlaps = (a: Box, b: Box) => a.x < b.x + b.width && b.x < a.x + a.width && a.y < b.y + b.height && b.y < a.y + a.height

/**
 * The button's left edge is 16 pixels right of the cards' right edge, within 2
 * pixels, and its box meets none of the cards' column: the cards' left to
 * right edges, the window's whole height, where the rows pass as the page scrolls.
 */
async function expectBeside(page: Page, cards: Locator) {
  const button = quick(page)
  await expect(button).toBeVisible()
  await expect.poll(async () => Math.abs((await box(button)).x - ((await right(cards)) + 16))).toBeLessThanOrEqual(2)
  const c = await box(cards)
  const column = { x: c.x, width: c.width, y: 0, height: page.viewportSize()!.height }
  expect(overlaps(await box(button), column)).toBe(false)
}

/** The gap between the cards' right edge and the window's. */
const gapOf = async (page: Page, cards: Locator) => (await windowRight(page)) - (await right(cards))

/** Scrolls the window to the page's end; the page must be taller than the window, or there is nothing to uncover. */
async function scrollToEnd(page: Page) {
  const end = () => page.evaluate(() => (window.scrollTo(0, document.documentElement.scrollHeight), window.scrollY + window.innerHeight >= document.documentElement.scrollHeight - 1 ? window.scrollY : -1))
  await expect.poll(end).toBeGreaterThan(0)
}

/** The page's last row: the box of its frame's lowest laid-out child. */
const lastRow = (page: Page): Promise<Box> =>
  page.locator('#main [data-page-frame]').first().evaluate((frame) => {
    let low: DOMRect | undefined
    for (const el of Array.from(frame.children)) {
      const r = el.getBoundingClientRect()
      if (r.height > 0 && (!low || r.bottom > low.bottom)) low = r
    }
    return { x: low!.x, y: low!.y, width: low!.width, height: low!.height }
  })

/** The page's last row lies wholly above the button: its foot at or above the button's top, their boxes apart. */
async function expectLastRowClear(page: Page) {
  const row = await lastRow(page)
  const button = await box(quick(page))
  expect(row.y + row.height, 'the last row\'s foot against the button\'s top').toBeLessThanOrEqual(button.y)
  expect(overlaps(row, button)).toBe(false)
}

for (const width of [1920, 3440, 5120]) {
  test(`@desktop at ${width} wide the button sits beside the cards on the Dashboard and a ticket, never over them, and keeps 16 pixels from the window on the board`, async ({ leadPage: page, lead }) => {
    const t = await newTicket(lead.web, 'Zorvex the receipts', { goal: 'Receipts exported.' })
    await page.setViewportSize({ width, height: 800 })
    await page.goto('/?ws=PA')
    await expect(page.getByTestId('needs')).toBeVisible()
    await expectBeside(page, page.getByTestId('needs-section').first())

    await openTicket(page, t)
    await expectBeside(page, page.getByTestId('ticket-side'))

    await page.goto('/w/PA/board')
    await expect(page.getByRole('heading', { name: 'Board', level: 1 })).toBeVisible()
    await expectAtWindow(page, 16)
  })
}

test('@desktop at 1280 wide, where the Dashboard’s and a ticket’s gaps do not fit the button, it keeps 16 pixels from the window, over the cards’ right edge, and scrolled to the end the Dashboard’s last row lies clear of it', async ({ leadPage: page, lead, baton }) => {
  test.setTimeout(120_000)
  await needsWorld(baton, lead)
  await setLook(lead, { palette: 'slate', theme: 'light' })
  const t = await newTicket(lead.web, 'Zorvex the receipts', { goal: 'Receipts exported.' })
  await page.setViewportSize({ width: 1280, height: 800 })
  await page.goto('/?ws=PA')
  const card = page.getByTestId('needs-section').first()
  await expect(card).toBeVisible()
  await scrollToEnd(page)
  // Shot before it is judged, so a run before the change draws it too.
  await shot(page, 'needs-1280-end', 'replies-needs.html')
  // The Dashboard's 1,240-pixel frame less its gutter leaves a gap of about 52 (R317).
  expect(await gapOf(page, card)).toBeLessThan(88)
  await expectAtWindow(page, 16)
  await expectLastRowClear(page)

  // The ticket's 1,240-pixel frame leaves the same: the button keeps to the window.
  await openTicket(page, t)
  const side = page.getByTestId('ticket-side')
  await expect(side).toBeVisible()
  expect(await gapOf(page, side)).toBeLessThan(88)
  await expectAtWindow(page, 16)
})

test('@desktop at 900 wide, where the frame fills the window, the button keeps 16 pixels from the window on the Dashboard, a ticket and the board', async ({ leadPage: page, lead }) => {
  const t = await newTicket(lead.web, 'Zorvex the receipts', { goal: 'Receipts exported.' })
  await page.setViewportSize({ width: 900, height: 800 })
  await page.goto('/?ws=PA')
  const card = page.getByTestId('needs-section').first()
  await expect(card).toBeVisible()
  expect(await gapOf(page, card)).toBeLessThan(88)
  await expectAtWindow(page, 16)
  await openTicket(page, t)
  await expect(page.getByTestId('ticket-page')).toBeVisible()
  await expectAtWindow(page, 16)
  await page.goto('/w/PA/board')
  await expect(page.getByRole('heading', { name: 'Board', level: 1 })).toBeVisible()
  await expectAtWindow(page, 16)
})

test('@phone at 390 wide the button stays 12 pixels in from the window on the Dashboard, a ticket and the board', async ({ leadPage: page, lead }) => {
  const t = await newTicket(lead.web, 'Zorvex the receipts', { goal: 'Receipts exported.' })
  await page.goto('/?ws=PA')
  await expect(page.getByTestId('needs')).toBeVisible()
  await expectAtWindow(page, 12)
  await openTicket(page, t)
  await expectAtWindow(page, 12)
  await page.goto('/w/PA/board')
  await expectAtWindow(page, 12)
})

test('@phone at 390 wide, scrolled to the end of the Dashboard, its last row lies clear of the button', async ({ leadPage: page, lead, baton }) => {
  test.setTimeout(120_000)
  await needsWorld(baton, lead)
  await setLook(lead, { palette: 'slate', theme: 'light' })
  await page.goto('/?ws=PA')
  await expect(page.getByTestId('needs')).toBeVisible()
  await scrollToEnd(page)
  await shot(page, 'needs-390-end', 'needs-3.html')
  await expectAtWindow(page, 12)
  await expectLastRowClear(page)
})

/** Whether the button's box meets any of these; a hidden button has no box and meets none. */
async function quickMeets(page: Page, ...others: Locator[]): Promise<boolean> {
  const b = await quick(page).boundingBox()
  if (!b) return false
  for (const o of others) {
    const ob = await o.boundingBox()
    if (ob && overlaps(b, ob)) return true
  }
  return false
}

test('@phone at 390 wide, while a decision’s Send bar is pinned the button is hidden, off the card and the bar: a ticket’s Answer in place, Decide’s card, the decision’s page; it comes back when the bar goes', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const t = await newTicket(lead.web, 'Zorvex the receipts', { goal: 'Receipts exported.' })
  const d = await raise(impl.session, { blocks: [t] })
  const clearOf = async (card: Locator) => {
    const bar = page.getByTestId('send-bar')
    await expect(bar).toBeVisible()
    await expect.poll(() => quickMeets(page, card, bar)).toBe(false)
  }

  await openTicket(page, t)
  await expectAtWindow(page, 12)
  const answer = page.getByTestId('block-decision').filter({ hasText: d.key }).getByTestId('block-answer')
  await answer.click()
  await clearOf(page.getByTestId('in-place-card'))
  // Closed, the card takes its bar with it, and the button is back.
  await answer.click()
  await expect(page.getByTestId('send-bar')).toHaveCount(0)
  await expectAtWindow(page, 12)

  await page.goto('/decide')
  await expect(page.getByTestId('queue-card')).toHaveAttribute('data-key', d.key)
  await clearOf(page.getByTestId('queue-card'))

  await page.goto(`/d/${d.key}`)
  await clearOf(page.getByTestId('decision-card'))
})

test('@desktop at 1920 the button stays fixed beside the cards as a ticket scrolls, and rises over a bar pinned at the foot', async ({ leadPage: page, lead }) => {
  const t = await newTicket(lead.web, 'Zorvex the receipts', { goal: 'Receipts exported.' })
  await page.setViewportSize({ width: 1920, height: 480 })
  await openTicket(page, t)
  const cards = page.getByTestId('ticket-side')
  const button = quick(page)
  await expectBeside(page, cards)
  const top = (await box(button)).y

  expect(await page.evaluate(() => (window.scrollTo(0, 300), window.scrollY))).toBeGreaterThan(0)
  await expect.poll(async () => Math.abs((await box(button)).y - top)).toBeLessThanOrEqual(0.5)
  await expectBeside(page, cards)

  // A bar pinned at the window's foot (FOOT_BARS) lifts the button clear of it.
  await page.evaluate(() => {
    const bar = document.createElement('div')
    bar.setAttribute('data-foot-bar', '')
    bar.style.cssText = 'position: fixed; left: 0; right: 0; bottom: 0; height: 64px'
    document.body.append(bar)
  })
  await expect.poll(async () => {
    const b = await box(button)
    return b.y + b.height
  }).toBeLessThanOrEqual(480 - 64)
  await expectBeside(page, cards)
})

test('@desktop at 1920 the button refits as the content’s width changes, with no resize of the window', async ({ leadPage: page }) => {
  await page.setViewportSize({ width: 1920, height: 800 })
  await page.goto('/?ws=PA')
  const card = page.getByTestId('needs-section').first()
  await expect(card).toBeVisible()
  await expectBeside(page, card)
  const widen = (w: string) => page.evaluate((w) => void (document.querySelector<HTMLElement>('[data-testid="needs"]')!.style.maxWidth = w), w)
  // A frame 1,880 wide leaves a gap of about 52: the button moves to the window's edge.
  await widen('1880px')
  await expect.poll(() => gapOf(page, card)).toBeLessThan(88)
  await expectAtWindow(page, 16)
  // 1,700 wide leaves about 142: back beside the cards.
  await widen('1700px')
  await expect.poll(() => gapOf(page, card)).toBeGreaterThanOrEqual(88)
  await expectBeside(page, card)
})

const Q = 'Did October’s export include refunds?'
const A = 'Yes. Refunds are rows with a negative total, in the same file as the sales, dated the day the refund was paid.'

// Questions lead asked of impl-2 on tickets as Ask makes them, each answered: You asked's rows on the Dashboard.
async function askedRows(lead: Lead, n: number) {
  const impl = await agentOn(lead.web, 'PA', 'impl-2', 'box-b', 'implementer')
  for (let i = 0; i < n; i++) {
    const t = want(await lead.web.call('POST', '/v1/workspaces/PA/tickets', { title: `${Q} (${i + 1})`, type: 'task', priority: 'normal', labels: ['question'], assignees: ['impl-2'], idempotency_key: idemKey('create') }), 201, 'ticket.create').ticket.key as string
    const q = await append(lead.web, t, { type: 'question', body: Q, fields: { addressee: 'impl-2' } })
    await append(impl.session, t, { type: 'answer', body: A, fields: { target: q } })
  }
}

test('@desktop at 5120 wide, with a You asked row’s controls at the button’s height, nothing under the button is a control', async ({ leadPage: page, lead }) => {
  await askedRows(lead, 4)
  await page.setViewportSize({ width: 5120, height: 480 })
  await page.goto('/?ws=PA')
  const rows = page.getByTestId('needs-asked-row')
  await expect(rows).toHaveCount(4)
  // The last row's last control (Reopen), as the owner saw it, scrolled to the button's height.
  const control = rows.last().getByRole('button').last()
  await expect(control).toBeVisible()
  const button = quick(page)
  const c = await box(control)
  const b = await box(button)
  await page.evaluate((dy) => window.scrollBy(0, dy), c.y + c.height / 2 - (b.y + b.height / 2))
  await expect.poll(async () => {
    const [cc, bb] = [await box(control), await box(button)]
    const mid = cc.y + cc.height / 2
    return mid >= bb.y && mid <= bb.y + bb.height
  }).toBe(true)

  // What lies under the button's centre, the button's own nodes set aside: none of it is a button or a link.
  const bb = await box(button)
  const under = await page.evaluate(
    ([x, y]) =>
      document
        .elementsFromPoint(x, y)
        .filter((el) => !el.closest('[data-quick-actions]'))
        .map((el) => el.closest('button, a, [role="button"], [role="link"]')?.outerHTML.slice(0, 80) ?? '')
        .filter(Boolean),
    [bb.x + bb.width / 2, bb.y + bb.height / 2],
  )
  expect(under).toEqual([])
  await expectBeside(page, page.getByTestId('needs-section').first())
})

/** One layer of a computed box-shadow: its colour's channels and alpha, its offsets, blur and spread. */
type Layer = { r: number; g: number; b: number; a: number; x: number; y: number; blur: number; spread: number; inset: boolean }

function layersOf(shadow: string): Layer[] {
  if (shadow === 'none') return []
  return shadow.split(/,\s*(?![^()]*\))/).map((part) => {
    const [r, g, b, a = 1] = part.match(/rgba?\(([^)]*)\)/)![1].split(/[\s,/]+/).filter(Boolean).map(Number)
    const [x = 0, y = 0, blur = 0, spread = 0] = (part.replace(/rgba?\([^)]*\)/, '').match(/-?[\d.]+px/g) ?? []).map(parseFloat)
    return { r, g, b, a, x, y, blur, spread, inset: /\binset\b/.test(part) }
  })
}

// The button's own elevation (--elev-float; R269, the owner's note): in a
// light theme a deep, soft shadow; in a dark one a ring lighter than the page
// and a dark shadow under it, so it reads as floating on top in both.
test('@desktop the button floats on its own elevation: a deep shadow in light themes, a light ring and a dark shadow in dark ones', async ({ leadPage: page, lead }) => {
  await page.setViewportSize({ width: 1920, height: 800 })
  const shadow = async () => layersOf(await quick(page).evaluate((el) => getComputedStyle(el).boxShadow)).filter((l) => !l.inset)
  for (const palette of ['slate', 'graphite'] as const) {
    await setLook(lead, { theme: 'light', palette }, { page, path: '/?ws=PA' })
    await expect(quick(page)).toBeVisible()
    await expect.poll(async () => (await shadow()).some((l) => l.a >= 0.25 && l.blur >= 20 && l.y >= 8), `${palette} light: a deep shadow`).toBe(true)

    await setLook(lead, { theme: 'dark', palette }, { page, path: '/?ws=PA' })
    await expect(quick(page)).toBeVisible()
    await expect.poll(async () => (await shadow()).some((l) => l.spread === 1 && l.blur === 0 && l.x === 0 && l.y === 0 && Math.min(l.r, l.g, l.b) >= 200 && l.a >= 0.1), `${palette} dark: a light ring`).toBe(true)
    await expect.poll(async () => (await shadow()).some((l) => l.a >= 0.6 && l.blur >= 20 && Math.max(l.r, l.g, l.b) <= 40), `${palette} dark: a dark shadow`).toBe(true)
  }
})
