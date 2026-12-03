// Playwright test p15 (the polish batch, round 0; audit F07, F10 and F14):
// a refused Ask on the raise form says how many fields need attention
// beside Ask and puts the cursor in the first; a focused board card shows
// one ring, on the card; and on a phone a card's Move is a compact
// 44-pixel button in its top row, not a row of its own.
import { boardReady, card, expect, test } from './support/fixtures'

test('a refused Ask says how many fields need attention, and focuses the first', async ({ leadPage: page }) => {
  await page.goto('/w/PA/decide/new')
  const form = page.getByTestId('raise-form')
  await form.getByTestId('raise-submit').click()
  await expect(form.getByTestId('raise-summary')).toHaveText(/^\d+ fields? needs? attention$/)
  const focused = await page.evaluate(() => document.activeElement?.getAttribute('aria-invalid'))
  expect(focused).toBe('true')
})

test('a focused board card shows one ring, on the card @desktop', async ({ leadPage: page }) => {
  await page.goto('/w/PA/board')
  await boardReady(page)
  // j moves the focus with the keyboard, so the ring is a focus-visible one.
  await page.keyboard.press('j')
  const link = page.locator('[data-card-link]:focus')
  await expect(link).toHaveCount(1)
  const linkOutline = await link.evaluate((e) => getComputedStyle(e).outlineStyle)
  expect(linkOutline).toBe('none')
  const cardOutline = await link.evaluate((e) => getComputedStyle(e.closest('[data-testid="card"]')!).outlineStyle)
  expect(cardOutline).toBe('solid')
})

test('on a phone a card’s Move is a compact button in its top row @phone', async ({ leadPage: page, lead }) => {
  const board = (await lead.web.call('GET', '/v1/workspaces/PA/board')).body
  const first: string = board.columns.find((c: { state: string }) => c.state === 'backlog').cards[0].key
  await page.goto('/w/PA/board')
  await boardReady(page)
  const c = card(page, first)
  const move = c.getByRole('button', { name: `Move ${first}` })
  const mb = (await move.boundingBox())!
  expect(mb.height).toBeGreaterThanOrEqual(44)
  expect(mb.width).toBeGreaterThanOrEqual(44)
  // In the top row, beside the key: not a row of its own under the card's text.
  const key = (await c.getByText(first, { exact: true }).first().boundingBox())!
  expect(Math.abs(mb.y + mb.height / 2 - (key.y + key.height / 2))).toBeLessThan(8)
})
