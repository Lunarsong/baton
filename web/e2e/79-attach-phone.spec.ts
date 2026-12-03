// Playwright test 79 (slice 4 plan, sections 6 and 7; rulings 32 and 33;
// S4R-24): on a phone, the gallery is two columns; the viewer fills the
// screen with Back as its one close, then Previous, Compare and Next;
// Compare stacks its two sides; the composer's toolbar keeps one row, its
// rarer buttons under More formatting; and a photo picked with Image is
// drawn again in the browser, so its location never reaches the server,
// which stores it.
import { want } from './support/api'
import { expect, test } from './support/fixtures'
import { attach, demoFile, ready } from './support/pictures'
import { newTicket, openTicket, scrollsSideways } from './support/ticket'

test('the gallery, the viewer and Compare on a phone @phone', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'Phone pictures', { goal: 'Full screen.' })
  const before = await attach(lead.web, ticket, 'receipt-before.png')
  const after = await attach(lead.web, ticket, 'receipt-after.png')
  await ready(lead.web, ticket, before)
  await ready(lead.web, ticket, after)
  await openTicket(page, ticket)
  const items = page.getByTestId('gallery').getByTestId('gallery-item')
  await expect(items).toHaveCount(2)
  const [x, y] = await Promise.all([items.nth(0).boundingBox(), items.nth(1).boundingBox()])
  expect(Math.round(x!.y)).toBe(Math.round(y!.y))
  expect(await scrollsSideways(page)).toBe(false)

  await page.getByTestId('gallery').locator(`button[data-picture="${after}"]`).click()
  const viewer = page.getByTestId('image-viewer')
  const box = await viewer.boundingBox()
  expect(box!.width).toBeGreaterThanOrEqual(389)
  await expect(viewer.getByRole('button', { name: `Back to ${ticket}` })).toBeVisible()
  await expect(viewer.getByTestId('viewer-close')).toHaveCount(1)
  await viewer.getByRole('button', { name: /^Next/ }).click()
  await expect(viewer).toContainText('2 of 2')
  await viewer.getByTestId('viewer-compare').click()
  const cmp = page.getByTestId('image-compare')
  const [l, r] = await Promise.all([cmp.getByTestId('compare-left').boundingBox(), cmp.getByTestId('compare-right').boundingBox()])
  expect(r!.y).toBeGreaterThan(l!.y + l!.height - 1)
  await cmp.getByRole('button', { name: `Back to ${ticket}` }).click()
  await expect(cmp).toHaveCount(0)
})

test('the toolbar keeps one row, and a picked photo is stored without its location @phone', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'Phone photo', { goal: 'No location.' })
  await openTicket(page, ticket)
  const box = page.getByTestId('composer-inline')
  await box.getByTestId('composer-body').click()
  const bar = box.getByRole('toolbar', { name: /Formatting/ })
  const buttons = await bar.locator(':scope > button').all()
  const tops = new Set(await Promise.all(buttons.map(async (b) => Math.round((await b.boundingBox())!.y))))
  expect(tops.size).toBe(1)
  expect(await bar.evaluate((el) => el.scrollWidth <= el.clientWidth + 1)).toBe(true)
  await bar.getByRole('button', { name: /^More formatting/ }).click()
  await expect(bar.locator('xpath=..').getByRole('menuitem', { name: 'Italic' })).toBeVisible()
  await page.keyboard.press('Escape')

  // The photo carries a GPS tag; the server refuses it as it is.
  const located = await demoFile('located.jpg')
  const raw = await lead.web.upload(ticket, located)
  expect(raw.status).toBe(422)
  expect(JSON.stringify(raw.body)).toContain('image-location')
  // Picked with Image, it is drawn again first, and stored.
  await box.getByTestId('composer-body-file').setInputFiles({ name: 'located.jpg', mimeType: 'image/jpeg', buffer: Buffer.from(located.bytes) })
  await expect(box.getByTestId('composer-body')).toHaveValue(/!\[located\]\(attachment:at_[0-9A-HJKMNP-TV-Z]{26}\)/, { timeout: 15_000 })
  const files = want(await lead.web.call('GET', `/v1/tickets/${ticket}/attachments`), 200, 'attachment.list')
  expect(files.attachments.map((f: { filename: string; media_type: string }) => [f.filename, f.media_type])).toEqual([['located.jpg', 'image/jpeg']])
})
