// The Ask dialog's question starts at the top of its box (BAT-62, R261): on
// a desktop, an editor whose toolbar holds the Image button alone keeps the
// button inside the box at its top right, out of the text's flow, and the
// text keeps clear of it. A phone keeps the button in the label's row.
import type { Locator, Page } from '@playwright/test'
import { expect, test } from './support/fixtures'

const box = async (l: Locator) => (await l.boundingBox())!

/** Opens Ask from the quick-action button and types a question; returns the text, its box and the Image button. */
async function askBox(page: Page) {
  await page.goto('/?ws=PA')
  await expect(page.getByTestId('needs')).toBeVisible()
  await page.getByTestId('quick-actions').click()
  await page.getByTestId('quick-ask').click()
  const dlg = page.getByTestId('ask-dialog')
  await expect(dlg).toBeVisible()
  const area = dlg.getByTestId('ask-text')
  await area.click()
  await area.pressSequentially('Is the receipts export meant to round each total to the cent?')
  return { area, frame: area.locator('xpath=..'), image: dlg.locator('[data-action="image"]') }
}

test('@desktop the question’s first line starts at the top of its box, and the Image button sits inside it at the top right, clear of the text', async ({ leadPage: page }) => {
  const { area, frame, image } = await askBox(page)
  const f = await box(frame)
  const a = await box(area)
  // The text box starts at the frame's top, under its 1-pixel border: its
  // first line is within the box's top padding.
  expect(a.y - f.y).toBeLessThanOrEqual(2)
  const padTop = await area.evaluate((el) => parseFloat(getComputedStyle(el).paddingTop))
  expect(padTop).toBeLessThanOrEqual(12)

  // The Image button: inside the frame, in its top row, at its right.
  const b = await box(image)
  expect(b.y).toBeGreaterThanOrEqual(f.y)
  expect(b.y + b.height).toBeLessThanOrEqual(f.y + 44)
  expect(b.x + b.width).toBeLessThanOrEqual(f.x + f.width)
  expect(f.x + f.width - (b.x + b.width)).toBeLessThanOrEqual(8)
  // The text keeps clear of it: the text's right edge is left of the button.
  const padRight = await area.evaluate((el) => parseFloat(getComputedStyle(el).paddingRight))
  expect(a.x + a.width - padRight).toBeLessThanOrEqual(b.x)
})

test('@phone the question’s Image button keeps its slot in the label’s row', async ({ leadPage: page }) => {
  const { area, frame, image } = await askBox(page)
  const f = await box(frame)
  const a = await box(area)
  expect(a.y - f.y).toBeLessThanOrEqual(2)
  // The button sits in the label's row, above the box, at the right, 44 pixels tall.
  const b = await box(image)
  expect(b.y + b.height / 2).toBeLessThan(f.y)
  expect(Math.round(b.height)).toBe(44)
  expect(f.x + f.width - (b.x + b.width)).toBeLessThanOrEqual(8)
})
