// Playwright test 112 (slice 4 plan, sections 6 and 7; R133; S4R-14; rulings
// 10 and 18): the viewer steps through all of a decision's pictures in the
// card's order: the context's chips, above the options (R416), the options,
// then the Links' (R467); a context with a picture comes above the options; a picture on a ticket the decision neither blocks nor is about
// links that ticket into about at the raise (R223.3); a picture redacted after the raise shows "Redacted"
// in its place and the card keeps its layout; the viewer fills the window
// (R473), Esc closes, and Open in a new tab opens the picture's file at its content's
// address (R212 items 5 and 6).
import { want } from './support/api'
import { raise } from './support/decision'
import { pictureDecision } from './support/decisionPictures'
import { expect, test } from './support/fixtures'
import { goalTicket } from './support/needs'
import { attach, ready } from './support/pictures'

test('the viewer goes through every picture in the card’s order, the context’s chip included @desktop', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  const { d } = await pictureDecision(lead.web, { context: true })
  await page.goto(`/d/${d.key}`)
  const card = page.getByTestId('decision-card')
  // The context, then the options, then the Links, as the card draws them (R416, R467).
  await expect(card.getByTestId('card-context-above')).toHaveCount(1)
  // The context's chip opens its picture in place; its Full screen opens the viewer.
  await card.getByTestId('card-context').locator('button[data-picture]').click()
  await card.getByTestId('card-context').getByTestId('picture-full-screen').click()
  const viewer = page.getByTestId('decision-viewer')
  const seen: string[] = []
  for (let i = 0; i < 6; i++) {
    seen.push((await viewer.getByTestId('viewer-place').textContent()) ?? '')
    await page.keyboard.press('ArrowRight')
  }
  expect(seen).toEqual(['Why this is asked · 1 of 1', 'Option A · 1 of 2', 'Option A · 2 of 2', 'Option B · 1 of 2', 'Option B · 2 of 2', 'Links · 1 of 1'])
  // At 1280 × 800 the picture is fitted to the window under the viewer's
  // bar (R473), ‹ stepping back from the Links to Option A's first.
  await page.setViewportSize({ width: 1280, height: 800 })
  for (let i = 0; i < 4; i++) await viewer.getByTestId('viewer-prev').click()
  await expect(viewer.getByTestId('viewer-place')).toHaveText('Option A · 1 of 2')
  const img = viewer.getByTestId('viewer-image')
  await expect.poll(() => img.evaluate((e) => (e as HTMLImageElement).complete && (e as HTMLImageElement).naturalWidth > 0)).toBe(true)
  const [pic, bar] = await Promise.all([img.boundingBox(), viewer.locator('#iview-title').locator('../..').boundingBox()])
  expect(pic!.y, 'the picture’s top, under the bar').toBeGreaterThanOrEqual(bar!.y + bar!.height - 1)
  expect(pic!.y + pic!.height, 'the picture’s bottom').toBeLessThanOrEqual(800 + 1)
  expect(pic!.x).toBeGreaterThanOrEqual(0)
  expect(pic!.x + pic!.width).toBeLessThanOrEqual(1280 + 1)
  await page.keyboard.press('Escape')
  await card.getByTestId('look-picture').click()
  await expect(viewer).toContainText('Links · 1 of 1')
})

test('a context with a picture and no looks comes above the options; a picture from another ticket links that ticket into about @desktop', async ({ leadPage: page, lead }) => {
  const { impl, ticket, ids } = await pictureDecision(lead.web)
  const d = await raise(impl.session, {
    question: 'Is the refused-code message clear enough to ship?',
    addressee: 'lead',
    about: [ticket],
    context: `A customer who types a wrong code sees this: ![The refusal on a phone](attachment:${ids['a-phone.png']})`,
  })
  await page.goto(`/d/${d.key}`)
  const card = page.getByTestId('decision-card')
  const above = await card.getByTestId('card-context-above').boundingBox()
  const first = await card.locator('[data-testid="option"]').first().boundingBox()
  expect(above!.y).toBeLessThan(first!.y)
  await expect(card.getByTestId('card-context-above').locator('button[data-picture]')).toHaveText('The refusal on a phone')

  // A picture on a ticket the decision neither blocks nor is about: that
  // ticket joins about, and the reply's pictures_linked names it (R223.3);
  // pictures_missing comes first, since option B shows none (R203); then
  // pictures_not_in_decision, since the pictures impl-1 attached to the
  // ticket it is about are cited nowhere (R297, R298).
  const other = await goalTicket(lead.web, 'Pictures: elsewhere')
  const stray = await attach(impl.session, other, 'elsewhere.png')
  const r = await impl.session.call('POST', '/v1/workspaces/PA/decisions', {
    question: 'Which one?',
    addressee: 'lead',
    kind: 'scope',
    idempotency_key: `e2e:stray:${Date.now()}`,
    recommendation: { option: 'A' },
    options: [
      { key: 'A', label: 'This', images: [{ image: `attachment:${stray}` }] },
      { key: 'B', label: 'That' },
    ],
    fields: { about: [ticket], context: 'The refusal reads the same on every page today.' },
  })
  expect(r.status).toBe(201)
  expect(r.body.warnings?.map((w: { code: string }) => w.code)).toEqual(['pictures_missing', 'pictures_linked', 'pictures_not_in_decision'])
  expect(r.body.warnings[1].detail).toContain(other)
  const got = want(await lead.web.call('GET', `/v1/decisions/${r.body.decision.key}`), 200, 'decision.get').decision
  expect(got.about).toEqual([ticket, other])
})

test('a picture redacted after the raise shows Redacted in its place, and the card keeps its layout @desktop', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  const { d, ids, ticket } = await pictureDecision(lead.web)
  await page.goto(`/d/${d.key}`)
  const strip = page.locator('[data-option="A"] [data-testid="option-pictures"]')
  const before = await strip.boundingBox()
  const plan = want(await lead.web.call('POST', '/v1/workspaces/PA/redactions/plan', { targets: [{ object: 'attachment', id: ids['a-phone.png'], field: 'content' }] }), 200, 'redaction.plan')
  want(
    await lead.web.call('POST', '/v1/workspaces/PA/redactions', { targets: [{ object: 'attachment', id: ids['a-phone.png'], field: 'content' }], reason: 'a token in the screenshot', as_of_seq: plan.as_of_seq, idempotency_key: `e2e:redact:${Date.now()}` }),
    201,
    'redaction.apply',
  )
  await page.reload()
  const off = strip.locator(`[data-picture="${ids['a-phone.png']}"]`)
  await expect(off).toHaveAttribute('data-state', 'redacted')
  await expect(off).toContainText('Redacted')
  const after = await strip.boundingBox()
  expect(Math.round(after!.height)).toBe(Math.round(before!.height))
  // Its content answers 410 now.
  const gone = await lead.web.call('GET', `/v1/tickets/${ticket}/attachments/${ids['a-phone.png']}/content`)
  expect(gone.status).toBe(410)
  await ready(lead.web, ticket, ids['a-desktop.png'])
})

test('the viewer fills the window and Esc closes; Open in a new tab opens the picture’s file, kept by its content (R212 items 5 and 6; R473) @desktop', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  const { d } = await pictureDecision(lead.web)
  await page.goto(`/d/${d.key}`)
  await page.getByTestId('decision-card').getByTestId('look-picture').click()
  const viewer = page.getByTestId('decision-viewer')
  const img = viewer.getByTestId('viewer-image')
  await expect.poll(() => img.evaluate((e) => (e as HTMLImageElement).complete && (e as HTMLImageElement).naturalWidth > 0)).toBe(true)
  const box = async () => {
    const b = (await viewer.boundingBox())!
    return [b.x, b.y, b.width, b.height].map(Math.round)
  }
  // The picture's drawn size, fitted to the window.
  const drawn = async () => {
    const b = (await img.boundingBox())!
    return [b.width, b.height].map(Math.round)
  }
  // It fills the window at once, and a larger window shows the picture larger.
  await expect.poll(box).toEqual([0, 0, 1280, 800])
  await expect(viewer.getByRole('button', { name: 'Fit to the screen' })).toHaveAttribute('aria-pressed', 'true')
  const small = await drawn()
  await page.setViewportSize({ width: 1920, height: 1080 })
  await expect.poll(box).toEqual([0, 0, 1920, 1080])
  await expect.poll(async () => (await drawn())[0], `drawn larger than ${small} on a larger window`).toBeGreaterThan(small[0])
  // The picture's address names its content, so the browser keeps it.
  const src = (await img.getAttribute('src'))!
  expect(src).toMatch(/\/content\?v=[0-9a-f]{12}$/)
  expect((await page.request.get(src)).headers()['cache-control']).toBe('private, max-age=31536000, immutable')
  const link = viewer.getByTestId('viewer-new-tab')
  await expect(link).toHaveAttribute('rel', 'noopener')
  await expect(link).toHaveAttribute('target', '_blank')
  const [tab] = await Promise.all([page.context().waitForEvent('page'), link.click()])
  await tab.waitForLoadState()
  const opened = new URL(tab.url())
  expect(opened.pathname + opened.search).toBe(src)
  expect(await tab.evaluate(() => window.opener)).toBeNull()
  await tab.close()
  await page.bringToFront()
  await page.keyboard.press('Escape')
  await expect(viewer).toBeHidden()
})
