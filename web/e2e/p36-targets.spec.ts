// Playwright test p36 (look step plan, sections 4.1 and 5; R121c, R129):
// every mouse target reaches 32 pixels, and 44 on touch, keys and crumbs
// included, its words drawn where the blend draws them. A target is
// measured where it answers the pointer, by elementFromPoint along its
// middle, so a target that a clip cuts short is caught. It covers a board
// card's title, a ticket's decision entry's key, a decision's Blocks keys,
// its crumbs, and the sent line's keys and phrase; and slice 4's kit parts
// (R159): a Thumbnail, a PictureStrip's "+N", the ImageViewer's and
// ImageCompare's controls, an UploadChip's Dismiss, and Reorder's moves.
import type { Locator, Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { answer, raise, undoWindow } from './support/decision'
import { boardReady, expect, test } from './support/fixtures'
import { attach, demoFile, pasteFile, ready } from './support/pictures'
import { newTicket, openTicket } from './support/ticket'

/**
 * Where an element answers the pointer: the run of pixels down the middle
 * of each of its boxes (a link that wraps has one a line) that hit it or
 * what it holds, the least of them; and across its first box.
 */
async function target(l: Locator): Promise<{ w: number; h: number }> {
  await l.scrollIntoViewIfNeeded()
  return l.evaluate((el) => {
    const boxes = Array.from(el.getClientRects()).filter((b) => b.width > 0)
    const mine = (x: number, y: number) => {
      const e = document.elementFromPoint(x, y)
      return !!e && (e === el || el.contains(e))
    }
    const run = (from: number, to: number, at: (v: number) => boolean) => {
      let first = NaN
      let last = NaN
      for (let v = from; v <= to; v += 0.5) {
        if (!at(v)) continue
        if (Number.isNaN(first)) first = v
        last = v
      }
      return Number.isNaN(first) ? 0 : last - first + 0.5
    }
    const hs = boxes.map((r) => run(r.top - 40, r.bottom + 40, (v) => mine(r.left + r.width / 2, v)))
    const r = boxes[0]
    return { w: run(r.left - 40, r.right + 40, (v) => mine(v, r.top + r.height / 2)), h: Math.min(...hs) }
  })
}

const sizes = (page: Page) => (page.viewportSize()!.width < 700 ? { min: 44, name: 'touch' } : { min: 32, name: 'mouse' })

test('a board card’s one-line title is a 32-pixel target with a mouse, its words where board.html draws them, and a click at its edge opens the card @desktop @webkit', async ({ leadPage: page, lead }) => {
  const t = await newTicket(lead.web, 'Short title')
  await page.goto('/w/PA/board')
  await boardReady(page)
  const card = page.locator(`[data-testid="card"][data-key="${t}"]`)
  const link = card.locator(`[data-card-link="${t}"]`)
  const hit = await target(link)
  expect(hit.h, 'the title answers a mouse over 32 pixels').toBeGreaterThanOrEqual(32)
  const words = await link.locator('span').first().boundingBox()
  expect(words!.height, 'one line of 21').toBe(21)
  // The words sit 8 under the card's top row, board.html's gap.
  const top = (await card.locator(':scope > div').first().boundingBox())!
  expect(Math.round(words!.y - (top.y + top.height))).toBe(8)
  // A click 5 pixels above the words opens the card in place.
  await page.mouse.click(words!.x + 10, words!.y - 5)
  await expect(page.getByTestId('ticket-peek')).toBeVisible()
})

test('on a phone a board card’s title stretches over the card, a 44-pixel target @phone', async ({ leadPage: page, lead }) => {
  const t = await newTicket(lead.web, 'Short title')
  await page.goto('/w/PA/board')
  await boardReady(page)
  const link = page.locator(`[data-card-link="${t}"]`)
  const hit = await target(link)
  expect(hit.h).toBeGreaterThanOrEqual(44)
  expect(hit.w).toBeGreaterThanOrEqual(44)
})

test('a ticket’s decision entry’s key is a 32-pixel target with a mouse and 44 on touch, whole inside the entry’s clip @webkit', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const t = await newTicket(lead.web, 'Gift card codes in the order email')
  const d = await raise(impl.session, { addressee: 'lead', blocks: [t] })
  want(await answer(lead.web, d.key, { kind: 'option', option: 'A' }), 201, 'decision.answer')
  await openTicket(page, t)
  const entry = page.locator('[data-testid="entry"][data-type="decision"]')
  const key = entry.getByTestId('decision-entry').getByRole('link', { name: d.key, exact: true })
  await expect(key).toHaveAttribute('href', `/d/${d.key}`)
  const { min, name } = sizes(page)
  const hit = await target(key)
  expect(hit.h, `the key answers ${name} over ${min} pixels`).toBeGreaterThanOrEqual(min)
  // The entry is short: nothing is cut, so it offers no Show all.
  await expect(entry.getByTestId('show-all')).toHaveCount(0)
  await expect(entry.getByTestId('entry-body')).not.toHaveAttribute('data-cut', 'true')
})

test('a decision’s Blocks keys and crumbs are 32-pixel targets both ways with a mouse and 44 on touch; the sent line’s keys and phrase too @webkit', async ({ leadPage: page, lead }) => {
  await undoWindow(page, 300)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const t1 = await newTicket(lead.web, 'Gift card codes in the order email')
  const t2 = await newTicket(lead.web, 'Gift card balance on the receipt')
  const d = await raise(impl.session, { addressee: 'lead', blocks: [t1, t2] })
  const { min, name } = sizes(page)

  await page.goto(`/d/${d.key}`)
  const blocks = page.getByTestId('card-blocks')
  await expect(blocks.getByRole('link')).toHaveCount(2)
  // Two keys side by side share the room between them, their comma kept
  // beside the first (round 3, R3-50): each is 32 wide at least, and as
  // tall as its pointer needs. A key alone is as wide as it is tall (below).
  for (const k of [t1, t2]) {
    const hit = await target(blocks.getByRole('link', { name: k, exact: true }))
    expect(hit.h, `${k}: ${name}, ${min} high`).toBeGreaterThanOrEqual(min)
    expect(hit.w, `${k}: 32 wide`).toBeGreaterThanOrEqual(32)
  }
  // The keys keep their line: one line of the facts' 20.
  expect(Math.round((await blocks.boundingBox())!.height)).toBe(20)
  const crumbs = page.getByRole('navigation', { name: 'Breadcrumb' })
  for (const c of await crumbs.getByRole('link').all()) {
    const hit = await target(c)
    expect(hit.h, `${await c.textContent()}: ${min} high`).toBeGreaterThanOrEqual(min)
    expect(hit.w, `${await c.textContent()}: ${min} wide`).toBeGreaterThanOrEqual(min)
  }

  // Sent: the tickets that no longer wait on it, each key a target.
  const card = page.getByTestId('decision-card')
  await card.getByTestId('option').first().click()
  await page.getByTestId('send').click()
  await expect(card.getByTestId('card-result')).toHaveAttribute('data-outcome', 'sent')
  const result = card.getByTestId('card-result')
  for (const k of [t1, t2]) expect((await target(result.getByRole('link', { name: k, exact: true }))).h, `sent ${k}`).toBeGreaterThanOrEqual(min)

  // One ticket: its key alone, and once sent, the phrase is the link.
  const t3 = await newTicket(lead.web, 'Gift card refunds')
  const d3 = await raise(impl.session, { addressee: 'lead', blocks: [t3] })
  await page.goto(`/d/${d3.key}`)
  const alone = await target(page.getByTestId('card-blocks').getByRole('link', { name: t3, exact: true }))
  expect(alone.h, `${t3} alone: ${name}, ${min} high`).toBeGreaterThanOrEqual(min)
  expect(alone.w, `${t3} alone: ${name}, ${min} wide`).toBeGreaterThanOrEqual(min)
  const card3 = page.getByTestId('decision-card')
  await card3.getByTestId('option').first().click()
  await page.getByTestId('send').click()
  await expect(card3.getByTestId('card-result')).toHaveAttribute('data-outcome', 'sent')
  const phrase = card3.getByTestId('card-result').getByRole('link', { name: `${t3} no longer waits on this →` })
  expect((await target(phrase)).h, `the phrase: ${name}, ${min} high`).toBeGreaterThanOrEqual(min)
})

/** Every visible control in a part, each a target of the size its pointer needs. */
async function controlsReach(page: Page, part: Locator, what: string): Promise<number> {
  const { min, name } = sizes(page)
  let n = 0
  for (const c of await part.locator('button, select, a[href], [role="slider"], [role="radio"]').all()) {
    if (!(await c.isVisible())) continue
    const hit = await target(c)
    const label = (await c.getAttribute('aria-label')) ?? (await c.textContent())?.trim() ?? ''
    expect(hit.h, `${what}: ${label} answers ${name} over ${min} pixels high`).toBeGreaterThanOrEqual(min)
    expect(hit.w, `${what}: ${label}, ${min} wide`).toBeGreaterThanOrEqual(min)
    n++
  }
  return n
}

test('a ticket’s picture, and every control of the viewer and of Compare, is a 32-pixel target with a mouse and 44 on touch', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  const ticket = await newTicket(lead.web, 'Picture targets', { goal: 'Large enough to hit.' })
  const before = await attach(lead.web, ticket, 'receipt-before.png')
  const after = await attach(lead.web, ticket, 'receipt-after.png')
  for (const id of [before, after]) await ready(lead.web, ticket, id)
  await openTicket(page, ticket)
  const { min, name } = sizes(page)
  // The gallery's Thumbnail.
  const tile = page.getByTestId('gallery').locator(`button[data-picture="${after}"]`)
  const t = await target(tile)
  expect(t.h, `the thumbnail: ${name}, ${min} high`).toBeGreaterThanOrEqual(min)
  expect(t.w, `the thumbnail: ${min} wide`).toBeGreaterThanOrEqual(min)
  // The ImageViewer's controls.
  await tile.click()
  const viewer = page.getByTestId('image-viewer')
  await expect(viewer).toBeVisible()
  expect(await controlsReach(page, viewer, 'the viewer')).toBeGreaterThan(1)
  // ImageCompare's: side by side, then the slider.
  await viewer.getByTestId('viewer-compare').first().click()
  const cmp = page.getByTestId('image-compare')
  await expect(cmp).toBeVisible()
  expect(await controlsReach(page, cmp, 'Compare')).toBeGreaterThan(1)
  await cmp.getByRole('radio', { name: 'Slider' }).click()
  await expect(cmp.getByRole('slider')).toBeVisible()
  await controlsReach(page, cmp, 'Compare’s slider')
})

test('a decision option’s pictures and its strip’s “+N” are 32-pixel targets with a mouse and 44 on touch', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'attach'])
  const ticket = await newTicket(lead.web, 'Six views', { goal: 'Every view compared.' })
  const files = ['a-desktop.png', 'a-phone.png', 'b-desktop.png', 'b-phone.png', 'look.png', 'elsewhere.png']
  const ids: string[] = []
  for (const f of files) ids.push(await attach(impl.session, ticket, f))
  for (const id of ids) await ready(lead.web, ticket, id)
  const d = await raise(impl.session, {
    question: 'Which layout of the six views?',
    addressee: 'lead',
    blocks: [ticket],
    options: [
      { key: 'A', label: 'Six views', explanation: 'Every state drawn.', images: ids.map((id, i) => ({ image: `attachment:${id}`, caption: `View ${i + 1}` })) },
      { key: 'B', label: 'One view', explanation: 'The desktop alone.', images: [{ image: `attachment:${ids[0]}`, caption: 'View 1' }] },
    ],
  })
  await page.goto(`/d/${d.key}`)
  const strip = page.locator('[data-option="A"] [data-testid="option-pictures"]')
  await expect(strip.locator('[data-more]')).toHaveAttribute('data-more', '2')
  expect(await controlsReach(page, strip, 'option A’s strip')).toBe(5)
})

test('an upload chip’s Dismiss, and a template section’s Move up and Move down, are 32-pixel targets with a mouse and 44 on touch', async ({ leadPage: page, lead }) => {
  // UploadChip: a refused paste keeps its chip, with Dismiss.
  const ticket = await newTicket(lead.web, 'A refused paste', { goal: 'Nothing stored.' })
  await openTicket(page, ticket)
  const box = page.getByTestId('composer-inline')
  await box.getByTestId('composer-body').click()
  await pasteFile(page, '[data-testid="composer-inline"] textarea', await demoFile('chunk.png'))
  const chip = box.getByTestId('upload-chip')
  await expect(chip).toHaveAttribute('data-state', 'refused', { timeout: 15_000 })
  expect(await controlsReach(page, chip, 'the refused chip')).toBeGreaterThan(0)

  // Reorder, in the template editor: every section's two moves, the
  // disabled ones too, which keep their place.
  await page.goto('/w/PA/templates/bug-report')
  await page.getByTestId('template-edit').click()
  const sections = page.getByTestId('template-edit-section')
  await expect(sections).toHaveCount(3)
  const { min, name } = sizes(page)
  for (const b of await page.getByRole('button', { name: /^Move .* (up|down)$/ }).all()) {
    const box = (await b.boundingBox())!
    const label = await b.getAttribute('aria-label')
    expect(box.height, `${label}: ${name}, ${min} high`).toBeGreaterThanOrEqual(min)
    expect(box.width, `${label}: ${min} wide`).toBeGreaterThanOrEqual(min)
    if (await b.isEnabled()) expect((await target(b)).h, `${label} answers ${min} high`).toBeGreaterThanOrEqual(min)
  }
})
