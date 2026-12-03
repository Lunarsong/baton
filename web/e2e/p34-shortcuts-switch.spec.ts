// Playwright test p34 (look step plan, sections 2.4 and 7; R121c's R1-35;
// WCAG 2.1.4): the account's switch for single-key shortcuts. Turned off,
// c and ? do nothing and j moves to no card, while Enter on a focused card
// still opens it, as a control's own Enter does; the help, opened by its
// button, says they are off and names the account page. Turned on again,
// they act. The setting is the account's, so another browser signed in as
// the same person has them off too.
import type { Page } from '@playwright/test'
import { login, want } from './support/api'
import { boardReady, expect, test } from './support/fixtures'

/** Turns the account's single-key shortcuts on or off on the account page, and waits for the save. */
async function turn(page: Page, on: boolean) {
  await page.goto('/me')
  const sw = page.getByRole('switch', { name: 'Single-key shortcuts' })
  await expect(sw).toBeChecked({ checked: !on })
  await sw.click()
  await expect(sw).toBeChecked({ checked: on })
  await expect(page.getByText(on ? 'Single-key shortcuts on. They stay on in every browser.' : 'Single-key shortcuts off. They stay off in every browser.')).toBeVisible()
  await expect(page.locator('html')).toHaveAttribute('data-shortcuts', on ? 'on' : 'off')
}

/** The board, with nothing focused but the page. */
async function board(page: Page) {
  await page.goto('/w/PA/board')
  await boardReady(page)
  await page.locator('main').focus()
}

test('single keys turned off act on nothing, the help says so, and they act again once turned on @desktop @webkit', async ({ leadPage: page, lead, baton, browser }) => {
  const help = page.getByRole('dialog', { name: 'Keyboard shortcuts' })
  // On by default.
  expect(want(await lead.web.call('GET', '/v1/auth/session'), 200, 'auth.session').person.shortcuts).toBe(true)
  await turn(page, false)
  expect(want(await lead.web.call('GET', '/v1/auth/session'), 200, 'auth.session').person.shortcuts).toBe(false)

  await board(page)
  await page.keyboard.press('?')
  await page.keyboard.press('c')
  await page.keyboard.press('j')
  await page.waitForTimeout(400)
  await expect(help).toHaveCount(0)
  await expect(page).toHaveURL(/\/w\/PA\/board$/)
  expect(await page.evaluate(() => (document.activeElement as HTMLElement | null)?.dataset.cardLink ?? null), 'j moved to no card').toBeNull()
  // New ticket's drawn key hides with them.
  await expect(page.getByTestId('board-toolbar').getByRole('link', { name: 'New ticket', exact: true })).not.toHaveAttribute('aria-keyshortcuts', /./)
  // Enter on a focused card still opens it in place: it is the card's own key.
  await page.locator('[data-card-link]').first().focus()
  await page.keyboard.press('Enter')
  await expect(page.getByTestId('ticket-peek')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByTestId('ticket-peek')).toBeHidden()

  // The help, opened by its button, says they are off and names where to turn them on.
  await page.getByRole('button', { name: 'Keyboard shortcuts', exact: true }).click()
  await expect(help).toBeVisible()
  await expect(help.getByTestId('shortcuts-off-note')).toHaveText('Single-key shortcuts are off. Turn them on in Your account.')
  await expect(help.getByRole('link', { name: 'Your account' })).toHaveAttribute('href', '/me#keyboard')
  await expect(help.getByText('Create a ticket')).toHaveCount(0)
  await page.keyboard.press('Escape')
  await expect(help).toBeHidden()

  // Another browser, a new sign-in: off there too.
  const other = await login(baton, 'lead', lead.password)
  const ctx = await browser.newContext({ baseURL: baton.url })
  await ctx.addCookies([other.browserCookie(baton.url)])
  const p2 = await ctx.newPage()
  await board(p2)
  await expect(p2.locator('html')).toHaveAttribute('data-shortcuts', 'off')
  await p2.keyboard.press('?')
  await p2.waitForTimeout(400)
  await expect(p2.getByRole('dialog', { name: 'Keyboard shortcuts' })).toHaveCount(0)
  await ctx.close()

  // On again: ? opens the help, and c the form.
  await turn(page, true)
  await board(page)
  await page.keyboard.press('?')
  await expect(help).toBeVisible()
  await expect(help.getByText('Create a ticket')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(help).toBeHidden()
  await page.locator('main').focus()
  await page.keyboard.press('c')
  await expect(page).toHaveURL(/\/w\/PA\/new$/)
})
