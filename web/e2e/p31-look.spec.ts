// Playwright test p31 (look step plan, sections 3 and 7): the blend's type
// and sizes as baton serve's own UI serves them, never the test UI server.
// The fonts come from the origin as font/woff2, cached as immutable; body
// text is Nunito Sans at 15 / 22 and a key JetBrains Mono, with
// document.fonts.check true for both; the app bar is 56 pixels tall; a
// control is 36 pixels with a mouse and 44 on touch (the blend's
// --control-h and its target query, (max-width: 699px), (pointer: coarse));
// and no request leaves the origin.
import { uiMode } from './support/env'
import { boardReady, card, expect, test } from './support/fixtures'

test('the fonts, the type and the sizes, as baton serve serves them @webkit', async ({ leadPage: page, baton }, info) => {
  test.skip(uiMode() !== 'direct', 'p31 reads baton serve’s own UI, not the test UI server')
  const origin = new URL(baton.url).origin
  const requests: string[] = []
  const fonts: { url: string; type: string; cache: string; status: number }[] = []
  page.on('request', (r) => requests.push(r.url()))
  page.on('response', async (r) => {
    if (!/\.woff2(\?.*)?$/.test(r.url())) return
    const h = await r.allHeaders()
    fonts.push({ url: r.url(), type: h['content-type'] ?? '', cache: h['cache-control'] ?? '', status: r.status() })
  })

  await page.goto('/w/PA/board')
  await boardReady(page)
  const ready = await page.evaluate(async () => {
    await Promise.all([document.fonts.load('400 15px "Nunito Sans"'), document.fonts.load('500 12px "JetBrains Mono"')])
    await document.fonts.ready
    return { nunito: document.fonts.check('15px "Nunito Sans"'), mono: document.fonts.check('12px "JetBrains Mono"') }
  })
  expect(ready, 'both families rendered').toEqual({ nunito: true, mono: true })

  // The upright files of both families, from the origin, as font/woff2 and immutable.
  await expect.poll(() => fonts.length, { message: 'the fonts were fetched' }).toBeGreaterThanOrEqual(2)
  for (const f of fonts) {
    expect(new URL(f.url).origin, f.url).toBe(origin)
    expect(new URL(f.url).pathname, f.url).toMatch(/^\/assets\//)
    // A preloaded font may come back from the memory cache as 200 or 304.
    expect([200, 304], f.url).toContain(f.status)
    expect(f.type, f.url).toBe('font/woff2')
    expect(f.cache, f.url).toContain('immutable')
  }
  const names = fonts.map((f) => new URL(f.url).pathname)
  expect(names.some((n) => /nunito-sans-latin-[^/]*\.woff2$/.test(n) && !/italic/.test(n)), 'Nunito Sans upright').toBe(true)
  expect(names.some((n) => /jetbrains-mono-latin-[^/]*\.woff2$/.test(n)), 'JetBrains Mono').toBe(true)

  // Body text: Nunito Sans at 15 / 22. A key: JetBrains Mono.
  const body = await page.evaluate(() => {
    const s = getComputedStyle(document.body)
    return { family: s.fontFamily, size: s.fontSize, line: s.lineHeight }
  })
  expect(body.family).toMatch(/^"?Nunito Sans"?,/)
  expect(body.size).toBe('15px')
  expect(body.line).toBe('22px')
  const key = card(page, 'PA-1').getByText('PA-1', { exact: true })
  expect(await key.evaluate((e) => getComputedStyle(e).fontFamily)).toMatch(/^"?JetBrains Mono"?,/)

  // The app bar: 56 pixels.
  const bar = await page.locator('header').first().boundingBox()
  expect(bar?.height).toBe(56)

  // A control: 36 pixels with a mouse, 44 on touch. New ticket is a
  // button-sized link and the account button a button, both of the kit.
  const touch = info.project.name === 'phone'
  const control = touch ? 44 : 36
  const newTicket = page.getByTestId('board-toolbar').getByRole('link', { name: 'New ticket', exact: true })
  await expect(newTicket).toBeVisible()
  expect((await newTicket.boundingBox())?.height).toBe(control)
  const filter = page.getByTestId('board-filter')
  await expect(filter).toBeVisible()
  expect((await filter.boundingBox())?.height).toBe(control)

  // Nothing left the origin, on the board or on the account page.
  await page.goto('/me')
  await expect(page.getByRole('heading', { name: 'Appearance' })).toBeVisible()
  const off = requests.filter((u) => !u.startsWith('data:') && !u.startsWith('blob:') && !u.startsWith('about:') && new URL(u).origin !== origin)
  expect(off, 'no request leaves the origin').toEqual([])
  expect(requests.length).toBeGreaterThan(5)
})
