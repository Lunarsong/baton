// Playwright test 13 (plan section 9): the theme persists across reloads.
// It is stored per account, so another browser signed in as the same
// person gets it too. The palette's attribute stands beside it at its
// default, Slate, through every change of theme (look step plan, section 7).
import { login } from './support/api'
import { expect, test } from './support/fixtures'

test('the theme persists across reloads and follows the account', async ({ leadPage: page, lead, baton, browser }) => {
  await page.goto('/me')
  const html = page.locator('html')
  await expect(html).toHaveAttribute('data-theme', 'dark')
  await expect(html).toHaveAttribute('data-palette', 'slate')
  await expect(page.getByRole('radio', { name: 'Dark (default)' })).toBeChecked()
  await expect(page.getByRole('radio', { name: 'Slate (default)' })).toBeChecked()

  await page.getByRole('radio', { name: 'Light' }).check()
  await expect(html).toHaveAttribute('data-theme', 'light')
  await expect(page.getByText('Theme: light.')).toBeVisible()

  await page.reload()
  await expect(page.getByRole('radio', { name: 'Light' })).toBeChecked()
  await expect(html).toHaveAttribute('data-theme', 'light')
  await page.goto('/w/PA/board')
  await expect(html).toHaveAttribute('data-theme', 'light')
  await expect(html).toHaveAttribute('data-palette', 'slate')

  // Another browser, a new sign-in: light too.
  const other = await login(baton, 'lead', lead.password)
  const ctx = await browser.newContext({ baseURL: baton.url })
  await ctx.addCookies([other.browserCookie(baton.url)])
  const p2 = await ctx.newPage()
  await p2.goto('/workspaces')
  await expect(p2.locator('html')).toHaveAttribute('data-theme', 'light')
  await expect(p2.locator('html')).toHaveAttribute('data-palette', 'slate')
  await ctx.close()

  // And back to dark.
  await page.goto('/me')
  await page.getByRole('radio', { name: 'Dark (default)' }).check()
  await expect(html).toHaveAttribute('data-theme', 'dark')
  // Saved before the reload: a reload while the save is in flight would cancel it.
  await expect(page.getByText('Theme: dark.')).toBeVisible()
  await page.reload()
  await expect(html).toHaveAttribute('data-theme', 'dark')
  await expect(html).toHaveAttribute('data-palette', 'slate')
})
