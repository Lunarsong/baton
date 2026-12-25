// Playwright test 239 (R473; bat9 ask 3, B): a picture's Full screen opens
// the viewer over the whole window: fitted to the screen, then to its
// width with the map showing where the screen is, moved by dragging (a
// touch drag and a pinch on a phone), zoomed by + and −, a pixel a pixel at
// 100%, stepped to the next picture by ›, ← and →, and closed by Esc, the
// focus back on the Full screen that opened it. Both themes; axe on the viewer. The
// viewer's pictures are left in the test's output folder.
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { raise } from './support/decision'
import { expect, test } from './support/fixtures'
import { goalTicket } from './support/needs'
import { attach, ready } from './support/pictures'
import { TALL, tallScreenshot } from './support/tall'

/** Pointer events as a finger makes them, at points in the window. */
async function touch(page: Page, steps: { type: 'down' | 'move' | 'up'; id: number; x: number; y: number }[]) {
  await page.getByTestId('viewer-stage').evaluate((el, steps) => {
    for (const s of steps) {
      el.dispatchEvent(new PointerEvent(`pointer${s.type}`, { pointerId: s.id, pointerType: 'touch', isPrimary: s.id === 1, clientX: s.x, clientY: s.y, button: 0, buttons: s.type === 'up' ? 0 : 1, bubbles: true }))
    }
  }, steps)
}

test('Full screen opens the viewer over the window: fit, width with the map, drag, zoom, 100%, the next picture and Esc @webkit', async ({ leadPage: page, lead }, testInfo) => {
  test.setTimeout(120_000)
  const vp = page.viewportSize()!
  const phone = vp.width < 700
  const at = (name: string) => testInfo.outputPath(`239-${name}-${phone ? 390 : 1280}.png`)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'attach'])
  const ticket = await goalTicket(lead.web, 'Gift cards: which comes off first')
  const tall = want(await impl.session.upload(ticket, tallScreenshot()), 201, 'attachment.upload').attachment.id as string
  const faq = await attach(impl.session, ticket, 'a-desktop.png')
  for (const id of [tall, faq]) await ready(lead.web, ticket, id)
  const d = await raise(impl.session, {
    question: 'Should a discount code come off before or after the gift card?',
    addressee: 'lead',
    blocks: [ticket],
    context: `Order 10482 in the shop admin today: the card came off first ![Order 10482 in the shop admin](attachment:${tall}) and the FAQ says the same ![The FAQ page](attachment:${faq}).`,
  })

  await page.goto(`/d/${d.key}`)
  const ctx = page.getByTestId('decision-card').getByTestId('card-context-above')
  const chip = ctx.locator(`button[data-picture="${tall}"]`)
  const toggle = ctx.getByTestId('card-context-toggle')
  if (await toggle.isVisible()) await toggle.click()
  await chip.click()
  await ctx.getByTestId('picture-full-screen').click()

  const viewer = page.locator('dialog[data-viewer]')
  await expect(viewer).toBeVisible()
  const pic = viewer.getByTestId('viewer-picture')
  await expect.poll(() => viewer.getByTestId('viewer-image').evaluate((i: HTMLImageElement) => i.complete && i.naturalWidth)).toBe(TALL.w)
  // Over the whole window, fitted: the whole picture on the screen.
  expect(await viewer.boundingBox()).toEqual({ x: 0, y: 0, width: vp.width, height: vp.height })
  await expect(viewer.getByRole('button', { name: 'Fit to the screen' })).toHaveAttribute('aria-pressed', 'true')
  await expect(viewer).toContainText('1 of 2')
  await expect(viewer).toContainText(`${TALL.w} × ${TALL.h}`)
  let box = (await pic.boundingBox())!
  expect(box.y).toBeGreaterThanOrEqual(0)
  expect(box.y + box.height).toBeLessThanOrEqual(vp.height + 0.5)
  await expect(viewer.getByTestId('viewer-map')).toHaveCount(0)
  await page.screenshot({ path: at('fit-dark') })
  expect((await new AxeBuilder({ page }).include('dialog[data-viewer]').analyze()).violations).toEqual([])

  // Width: the picture across the screen inside the arrows, its top showing, the map with it.
  await viewer.getByRole('button', { name: 'Fit to the width' }).click()
  await expect.poll(async () => Math.round((await pic.boundingBox())!.width)).toBe(phone ? vp.width : vp.width - 140)
  const map = viewer.getByTestId('viewer-map')
  await expect(map).toBeVisible()
  const frameTop = () => map.locator('i').evaluate((i: HTMLElement) => parseFloat(i.style.top))
  expect(await frameTop()).toBe(0)
  box = (await pic.boundingBox())!
  const y0 = box.y
  // Drag up: the picture moves up and the map's frame down.
  if (phone) await touch(page, [{ type: 'down', id: 1, x: 200, y: 600 }, { type: 'move', id: 1, x: 200, y: 300 }, { type: 'up', id: 1, x: 200, y: 300 }])
  else {
    await page.mouse.move(640, 600)
    await page.mouse.down()
    await page.mouse.move(640, 300, { steps: 5 })
    await page.mouse.up()
  }
  await expect.poll(async () => Math.round((await pic.boundingBox())!.y)).toBe(Math.round(y0 - 300))
  expect(await frameTop()).toBeGreaterThan(0)
  await page.screenshot({ path: at('width-map-dark') })

  if (phone) {
    // A pinch out zooms in.
    const w0 = (await pic.boundingBox())!.width
    await touch(page, [
      { type: 'down', id: 1, x: 150, y: 400 },
      { type: 'down', id: 2, x: 240, y: 400 },
      { type: 'move', id: 1, x: 100, y: 400 },
      { type: 'move', id: 2, x: 290, y: 400 },
      { type: 'up', id: 1, x: 100, y: 400 },
      { type: 'up', id: 2, x: 290, y: 400 },
    ])
    await expect.poll(async () => (await pic.boundingBox())!.width).toBeGreaterThan(w0 * 1.5)
  } else {
    const pct = viewer.getByTestId('viewer-zoom')
    const before = await pct.textContent()
    await viewer.getByRole('button', { name: 'Zoom in' }).click()
    await expect(pct).not.toHaveText(before!)
    await viewer.getByRole('button', { name: 'Zoom out' }).click()
    await expect(pct).toHaveText(before!)
  }
  // 100%: a pixel a pixel.
  await viewer.getByRole('button', { name: 'Actual size, 100%' }).click()
  await expect.poll(async () => Math.round((await pic.boundingBox())!.width)).toBe(TALL.w)

  // Background: Dark as drawn; Light behind a picture's transparency (the foot's on a phone), then Dark again.
  const stage = viewer.getByTestId('viewer-stage')
  const lightness = () =>
    stage.evaluate((e) => {
      const c = getComputedStyle(e).backgroundColor
      const n = c.match(/[\d.]+/g)!.map(Number).slice(0, 3)
      return ((n[0] + n[1] + n[2]) / 3) * (c.startsWith('color(') ? 255 : 1)
    })
  await expect(stage).toHaveAttribute('data-ground', 'dark')
  expect(await lightness()).toBeLessThan(60)
  await viewer.getByRole('radio', { name: 'Light' }).click()
  await expect(stage).toHaveAttribute('data-ground', 'light')
  expect(await lightness()).toBeGreaterThan(180)
  await page.screenshot({ path: at('ground-light') })
  await viewer.getByRole('radio', { name: 'Dark' }).click()

  // Light: the viewer is dark in either theme; axe again.
  await page.emulateMedia({ colorScheme: 'light' })
  await viewer.getByRole('button', { name: 'Fit to the width' }).click()
  await page.screenshot({ path: at('width-map-light') })
  expect((await new AxeBuilder({ page }).include('dialog[data-viewer]').analyze()).violations).toEqual([])
  await page.emulateMedia({ colorScheme: 'dark' })

  // The next picture, and back.
  if (phone) await viewer.getByRole('button', { name: /^Next/ }).click()
  else await viewer.getByTestId('viewer-next').click()
  await expect(viewer.getByTestId('viewer-image')).toHaveAttribute('src', new RegExp(faq))
  await expect(viewer.getByRole('button', { name: 'Fit to the screen' })).toHaveAttribute('aria-pressed', 'true')
  // At the last picture the focus stays in the viewer, once drawn, so the arrow keys still work.
  await page.evaluate(() => new Promise<void>((r) => requestAnimationFrame(() => requestAnimationFrame(() => r()))))
  expect(await viewer.evaluate((d) => d.contains(document.activeElement))).toBe(true)
  await page.keyboard.press('ArrowLeft')
  await expect(viewer.getByTestId('viewer-image')).toHaveAttribute('src', new RegExp(tall))
  // So it does at the first picture, once Previous has reached it.
  await page.keyboard.press('ArrowRight')
  await expect(viewer.getByTestId('viewer-image')).toHaveAttribute('src', new RegExp(faq))
  await viewer.getByRole('button', { name: /^Previous/ }).click()
  await expect(viewer.getByTestId('viewer-image')).toHaveAttribute('src', new RegExp(tall))
  await page.evaluate(() => new Promise<void>((r) => requestAnimationFrame(() => requestAnimationFrame(() => r()))))
  expect(await viewer.evaluate((d) => d.contains(document.activeElement))).toBe(true)

  // Esc closes, the focus back on the Full screen that opened it.
  await page.keyboard.press('Escape')
  await expect(viewer).toHaveCount(0)
  await expect(ctx.getByTestId('picture-full-screen')).toBeFocused()
})
