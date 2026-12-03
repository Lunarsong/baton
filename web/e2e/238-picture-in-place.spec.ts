// Playwright test 238 (R473; bat9 ask 3, A): a picture in a decision's
// context opens in place, at the column's width after its line, the words
// around it kept and no chip covering another; a tall one is cut at its top
// with Show all of it; its chip again folds it. A picture in an entry grows
// from its thumbnail and folds on a click. Both themes; axe on the opened
// picture. The pictures are left in the test's output folder.
import AxeBuilder from '@axe-core/playwright'
import { agentOn, want } from './support/api'
import { raise } from './support/decision'
import { expect, test } from './support/fixtures'
import { goalTicket } from './support/needs'
import { attach, ready } from './support/pictures'
import { tallScreenshot } from './support/tall'

const meets = (a: DOMRect, b: DOMRect) => a.x < b.x + b.width - 0.5 && b.x < a.x + a.width - 0.5 && a.y < b.y + b.height - 0.5 && b.y < a.y + a.height - 0.5

test('a context’s picture opens in place and folds back; an entry’s grows from its thumbnail @webkit', async ({ leadPage: page, lead }, testInfo) => {
  test.setTimeout(120_000)
  const phone = (page.viewportSize()?.width ?? 1280) < 700
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'attach'])
  const ticket = await goalTicket(lead.web, 'Gift cards: which comes off first')
  const tall = want(await impl.session.upload(ticket, tallScreenshot()), 201, 'attachment.upload').attachment.id as string
  const faq = await attach(impl.session, ticket, 'a-desktop.png')
  for (const id of [tall, faq]) await ready(lead.web, ticket, id)
  const d = await raise(impl.session, {
    question: 'Should a discount code come off before or after the gift card?',
    addressee: 'lead',
    blocks: [ticket],
    context: `The terms page takes the code off first; the FAQ takes the card off first.\n\nOrder 10482 in the shop admin today, with both on one order: the card came off first ![Order 10482 in the shop admin: the gift card taken before the discount code](attachment:${tall}) and the FAQ says the same ![The FAQ page on gift cards and discount codes](attachment:${faq}).\n\nUndo: put the code back first.`,
  })

  await page.goto(`/d/${d.key}`)
  const ctx = page.getByTestId('decision-card').getByTestId('card-context-above')
  const chips = ctx.locator('button[data-picture]')
  await expect(chips).toHaveCount(2)
  const toggle = ctx.getByTestId('card-context-toggle')
  if (await toggle.isVisible()) await toggle.click()
  await expect(chips.first()).toHaveAttribute('aria-expanded', 'false')

  await chips.first().click()
  const fig = ctx.getByTestId('picture-in-place')
  await expect(fig).toHaveCount(1)
  await expect(chips.first()).toHaveAttribute('aria-expanded', 'true')
  await expect.poll(() => fig.locator('img').evaluate((i: HTMLImageElement) => i.complete && i.naturalWidth)).toBe(1280)
  const geo = await ctx.evaluate((root) => {
    const chip = root.querySelector('button[data-picture]')!
    const para = chip.closest('p')!
    const f = root.querySelector('[data-testid="picture-in-place"]')!
    const after = f.parentElement!.nextElementSibling!
    const crop = f.firstElementChild!
    return {
      para: para.getBoundingClientRect().toJSON(),
      fig: f.getBoundingClientRect().toJSON(),
      crop: crop.getBoundingClientRect().toJSON(),
      after: { text: after.textContent, top: after.getBoundingClientRect().top },
      chips: Array.from(root.querySelectorAll('button[data-picture]'), (c) => c.getBoundingClientRect().toJSON()),
    }
  })
  // The column's width, under the chip's paragraph, the words after it under the picture.
  expect(Math.abs(geo.fig.width - geo.para.width), 'the picture is the column’s width').toBeLessThanOrEqual(2)
  expect(geo.fig.top).toBeGreaterThanOrEqual(geo.para.bottom - 0.5)
  expect(geo.fig.top).toBeLessThan(geo.para.bottom + 24)
  expect(geo.after.text).toContain('Undo: put the code back first.')
  expect(geo.after.top).toBeGreaterThanOrEqual(geo.fig.bottom)
  // A tall picture is cut at its top: 520 pixels, 420 on a phone.
  expect(Math.round(geo.crop.height)).toBe(phone ? 420 : 520)
  expect(geo.chips.length).toBe(2)
  expect(meets(geo.chips[0] as DOMRect, geo.chips[1] as DOMRect), 'the chips do not cover each other').toBe(false)
  for (const c of geo.chips) expect(meets(c as DOMRect, geo.fig as DOMRect), 'no chip covers the picture').toBe(false)
  await page.screenshot({ path: testInfo.outputPath(`238-page-${phone ? 390 : 1280}-dark.png`) })
  await fig.screenshot({ path: testInfo.outputPath(`238-context-open-${phone ? 390 : 1280}-dark.png`) })
  expect((await new AxeBuilder({ page }).include('[data-testid="picture-in-place"]').analyze()).violations).toEqual([])

  // Show all of it, and back to its top.
  await fig.getByTestId('picture-show-all').click()
  await expect.poll(async () => (await fig.boundingBox())!.height).toBeGreaterThan(phone ? 900 : 2500)
  await fig.getByTestId('picture-show-all').click()
  await expect.poll(async () => Math.round((await fig.locator('div').first().boundingBox())!.height)).toBe(phone ? 420 : 520)

  // Light: the same picture, and axe again.
  await page.emulateMedia({ colorScheme: 'light' })
  await chips.first().scrollIntoViewIfNeeded()
  await page.screenshot({ path: testInfo.outputPath(`238-page-${phone ? 390 : 1280}-light.png`) })
  expect((await new AxeBuilder({ page }).include('[data-testid="picture-in-place"]').analyze()).violations).toEqual([])
  await page.emulateMedia({ colorScheme: 'dark' })

  // Its chip again folds it back.
  await chips.first().click()
  await expect(fig).toHaveCount(0)
  await expect(chips.first()).toHaveAttribute('aria-expanded', 'false')

  // An entry's picture: its thumbnail grows into the picture; a click on it folds it.
  want(await impl.session.call('POST', `/v1/tickets/${ticket}/entries`, { idempotency_key: `238:${Math.random()}`, type: 'status', body: `The order page now: ![Order 10482 after the change](attachment:${tall})` }), 201, 'entry.append')
  await page.goto(`/t/${ticket}`)
  const thumb = page.locator(`[data-testid="entry"] button[data-picture="${tall}"]`).last()
  // The click scrolls to it, and finds it again if the refs' read redraws it.
  await thumb.click()
  const grown = page.getByTestId('picture-in-place')
  await expect(grown).toHaveCount(1)
  await expect(thumb).toBeHidden()
  await expect(grown.getByTestId('picture-fold')).toBeFocused()
  await grown.screenshot({ path: testInfo.outputPath(`238-entry-open-${phone ? 390 : 1280}-dark.png`) })
  await grown.locator('img').click()
  await expect(grown).toHaveCount(0)
  await expect(thumb).toBeVisible()
})
