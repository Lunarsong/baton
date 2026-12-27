// Playwright test p30 (look step plan, sections 2.4, 2.5 and 7): the
// palette is the account's, beside the theme. Choosing Graphite applies at
// once, says so, and follows the person to a reload, another page and
// another browser; Slate likewise. A refused change is undone, and said at
// the top of Appearance in the person's words; after another browser
// changed the look, the page then shows the look stored, and choosing
// again holds. The arrows choose within a radio group; while a
// change sends the group says so with aria-disabled, an arrow chooses
// nothing, and the focus stays where it was. And web/public/boot.js sets
// this browser's last look on <html> before any module runs.
import { login, want } from './support/api'
import { boardReady, expect, test } from './support/fixtures'

test('the palette follows the account to a reload, another page and another browser, and back to Slate', async ({ leadPage: page, lead, baton, browser }) => {
  await page.goto('/me')
  const html = page.locator('html')
  const graphite = page.getByRole('radio', { name: 'Graphite', exact: true })
  const slate = page.getByRole('radio', { name: 'Slate (default)', exact: true })
  await expect(html).toHaveAttribute('data-palette', 'slate')
  await expect(slate).toBeChecked()
  // Each palette shows its name and its line from palettes.json; the theme's
  // previews draw the palette shown (section 2.4).
  await expect(graphite).toHaveAccessibleDescription('Neutral greys and teal')
  await expect(slate).toHaveAccessibleDescription('Cool blue-greys and a quiet indigo')
  await expect(page.getByTestId('choose-theme').getByTestId('preview-slate-dark')).toBeVisible()

  await graphite.check()
  await expect(html).toHaveAttribute('data-palette', 'graphite')
  await expect(page.getByText('Palette: Graphite. It follows you to every browser.')).toBeVisible()
  await expect(page.getByTestId('choose-theme').getByTestId('preview-graphite-dark')).toBeVisible()
  await expect(page.getByTestId('choose-theme').getByTestId('preview-graphite-light')).toBeVisible()
  expect(want(await lead.web.call('GET', '/v1/auth/session'), 200, 'auth.session').person.palette).toBe('graphite')

  await page.reload()
  await expect(graphite).toBeChecked()
  await expect(html).toHaveAttribute('data-palette', 'graphite')
  await page.goto('/w/PA/board')
  await boardReady(page)
  await expect(html).toHaveAttribute('data-palette', 'graphite')
  await expect(html).toHaveAttribute('data-theme', 'dark')

  // Another browser, a new sign-in: Graphite there too, and remembered there
  // for its next first paint (boot.js's key).
  const other = await login(baton, 'lead', lead.password)
  const ctx = await browser.newContext({ baseURL: baton.url })
  await ctx.addCookies([other.browserCookie(baton.url)])
  const p2 = await ctx.newPage()
  await p2.goto('/workspaces')
  await expect(p2.locator('html')).toHaveAttribute('data-palette', 'graphite')
  expect(await p2.evaluate(() => localStorage.getItem('baton.palette'))).toBe('graphite')
  await ctx.close()

  // And back to Slate.
  await page.goto('/me')
  await slate.check()
  await expect(html).toHaveAttribute('data-palette', 'slate')
  // Saved before the reload: a reload while the save is in flight would cancel it.
  await expect(page.getByText('Palette: Slate. It follows you to every browser.')).toBeVisible()
  await page.reload()
  await expect(slate).toBeChecked()
  await expect(html).toHaveAttribute('data-palette', 'slate')
})

test('a refused palette change is undone and said at the top of Appearance', async ({ leadPage: page, lead }) => {
  await page.goto('/me')
  const html = page.locator('html')
  const appearance = page.getByTestId('setting-appearance')
  await expect(page.getByRole('radio', { name: 'Slate (default)', exact: true })).toBeChecked()
  // The account changes in another browser, so this page's version is
  // behind and me.update refuses the change.
  const me = want(await lead.web.call('GET', '/v1/auth/session'), 200, 'auth.session').person
  want(await lead.web.call('PATCH', '/v1/me', { expected_version: me.version, display_name: 'Lead, elsewhere' }), 200, 'me.update')

  // The refused save is held until Graphite reads as applied, so the check
  // reads the choice applied at once and then undone, never racing the
  // refusal.
  let release = () => {}
  const held = new Promise<void>((r) => (release = r))
  await page.route('**/v1/me', async (route) => {
    if (route.request().method() === 'PATCH') await held
    await route.continue()
  })
  await page.getByRole('radio', { name: 'Graphite', exact: true }).check()
  await expect(html).toHaveAttribute('data-palette', 'graphite')
  release()
  await expect(appearance.getByRole('alert')).toBeVisible()
  await expect(page.getByRole('radio', { name: 'Slate (default)', exact: true })).toBeChecked()
  await expect(page.getByRole('radio', { name: 'Graphite', exact: true })).not.toBeChecked()
  await expect(html).toHaveAttribute('data-palette', 'slate')
  await expect(page.getByText('Palette: Graphite.')).toHaveCount(0)
  // Nothing was stored, and this browser remembers Slate.
  expect(want(await lead.web.call('GET', '/v1/auth/session'), 200, 'auth.session').person.palette).toBe('slate')
  expect(await page.evaluate(() => localStorage.getItem('baton.palette'))).toBe('slate')
})

test('after another browser changes the look, a refused choice shows the account as stored, and choosing again holds', async ({ leadPage: page, lead, baton }) => {
  await page.goto('/me')
  const html = page.locator('html')
  const appearance = page.getByTestId('setting-appearance')
  const light = page.getByRole('radio', { name: 'Light', exact: true })
  await expect(page.getByRole('radio', { name: 'Slate (default)', exact: true })).toBeChecked()
  // Another browser, signed in as the same person, chooses Graphite: this
  // page read Slate, so its version is behind.
  const other = await login(baton, 'lead', lead.password)
  const me = want(await other.call('GET', '/v1/auth/session'), 200, 'auth.session').person
  want(await other.call('PATCH', '/v1/me', { expected_version: me.version, palette: 'graphite' }), 200, 'me.update')

  const statuses: number[] = []
  page.on('response', (r) => {
    if (r.request().method() === 'PATCH' && new URL(r.url()).pathname === '/v1/me') statuses.push(r.status())
  })
  // click, not check: check fails when the refusal is back, and the choice
  // undone, before it has read the radio.
  await light.click()
  await expect(appearance.getByRole('alert')).toContainText('You changed your account in another browser or session since this page read it.')
  await expect(appearance.getByRole('alert')).toContainText('This page now shows what is stored. Choose again.')
  await expect(appearance.getByRole('alert')).not.toContainText('expected_version')
  // The page shows, applies and remembers what the account stores: Graphite, dark.
  await expect(page.getByRole('radio', { name: 'Graphite', exact: true })).toBeChecked()
  await expect(page.getByRole('radio', { name: 'Dark (default)', exact: true })).toBeChecked()
  await expect(html).toHaveAttribute('data-palette', 'graphite')
  await expect(html).toHaveAttribute('data-theme', 'dark')
  expect(await page.evaluate(() => [localStorage.getItem('baton.theme'), localStorage.getItem('baton.palette')])).toEqual(['dark', 'graphite'])
  await expect(page.getByText('Theme: Light.')).toHaveCount(0)
  expect(statuses).toEqual([409])

  // Choosing again holds.
  await light.check()
  await expect(page.getByText('Theme: Light. It follows you to every browser.')).toBeVisible()
  await expect(html).toHaveAttribute('data-theme', 'light')
  await expect(html).toHaveAttribute('data-palette', 'graphite')
  await expect(appearance.getByRole('alert')).toHaveCount(0)
  expect(statuses).toEqual([409, 200])
  const now = want(await lead.web.call('GET', '/v1/auth/session'), 200, 'auth.session').person
  expect([now.theme, now.palette]).toEqual(['light', 'graphite'])
})

test('the arrows choose within a group, and while a change sends the focus stays and an arrow chooses nothing', async ({ leadPage: page }) => {
  await page.goto('/me')
  const html = page.locator('html')
  const dark = page.getByRole('radio', { name: 'Dark (default)', exact: true })
  const light = page.getByRole('radio', { name: 'Light', exact: true })
  const themes = page.getByTestId('choose-theme').getByRole('radio')
  const focusedTheme = () => page.evaluate(() => (document.activeElement as HTMLInputElement | null)?.name === 'theme' && (document.activeElement as HTMLInputElement).value)

  // me.update is held until the test lets it go, so the sending state can be read.
  let release = () => {}
  const held = new Promise<void>((r) => (release = r))
  await page.route('**/v1/me', async (route) => {
    if (route.request().method() === 'PATCH') await held
    await route.continue()
  })

  await dark.focus()
  await page.keyboard.press('ArrowRight')
  // Light applies at once, and the group says it is sending without taking the focus away.
  await expect(light).toBeChecked()
  await expect(html).toHaveAttribute('data-theme', 'light')
  await expect(page.getByTestId('choose-theme').getByRole('status')).toHaveText('Saving…')
  for (const r of await themes.all()) await expect(r).toHaveAttribute('aria-disabled', 'true')
  await expect(page.getByTestId('choose-palette').getByRole('radio').first()).toHaveAttribute('aria-disabled', 'true')
  await expect(page.getByTestId('shortcuts-switch')).toHaveAttribute('aria-disabled', 'true')
  expect(await focusedTheme()).toBe('light')
  // An arrow while it sends chooses nothing, and the focus stays.
  await page.keyboard.press('ArrowRight')
  await expect(light).toBeChecked()
  await expect(html).toHaveAttribute('data-theme', 'light')
  expect(await focusedTheme()).toBe('light')

  release()
  await expect(page.getByText('Theme: Light. It follows you to every browser.')).toBeVisible()
  await expect(light).not.toHaveAttribute('aria-disabled')
  expect(await focusedTheme()).toBe('light')

  // The next arrow in a row chooses again: back to Dark, the focus still in the group.
  await page.keyboard.press('ArrowRight')
  await expect(dark).toBeChecked()
  await expect(html).toHaveAttribute('data-theme', 'dark')
  await expect(page.getByText('Theme: Dark. It follows you to every browser.')).toBeVisible()
  expect(await focusedTheme()).toBe('dark')

  // The palette's group likewise: an arrow chooses Graphite.
  await page.getByRole('radio', { name: 'Slate (default)', exact: true }).focus()
  await page.keyboard.press('ArrowRight')
  await expect(page.getByRole('radio', { name: 'Graphite', exact: true })).toBeChecked()
  await expect(html).toHaveAttribute('data-palette', 'graphite')
  await expect(page.getByText('Palette: Graphite. It follows you to every browser.')).toBeVisible()
  expect(await page.evaluate(() => (document.activeElement as HTMLInputElement | null)?.value)).toBe('graphite')
})

test('boot.js sets this browser’s last look on <html> before any module runs', async ({ leadPage: page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('baton.theme', 'light')
    localStorage.setItem('baton.palette', 'graphite')
  })
  // The module bundle never arrives: only the head's classic script runs.
  let aborted = 0
  await page.route(/\/(assets|src)\/.*\.(js|tsx?)(\?.*)?$/, (route) => {
    aborted++
    return route.abort()
  })
  await page.goto('/w/PA/board')
  const html = page.locator('html')
  await expect(html).toHaveAttribute('data-theme', 'light')
  await expect(html).toHaveAttribute('data-palette', 'graphite')
  expect(aborted, 'the module bundle was asked for and aborted').toBeGreaterThan(0)
  // Nothing of the app rendered.
  await expect(page.locator('#root')).toBeEmpty()

  // With nothing stored, index.html's own look stands: Slate, dark.
  const ctx = await page.context().browser()!.newContext({ baseURL: new URL(page.url()).origin })
  const fresh = await ctx.newPage()
  await fresh.route(/\/(assets|src)\/.*\.(js|tsx?)(\?.*)?$/, (route) => route.abort())
  await fresh.goto('/login')
  await expect(fresh.locator('html')).toHaveAttribute('data-theme', 'dark')
  await expect(fresh.locator('html')).toHaveAttribute('data-palette', 'slate')
  await ctx.close()
})
