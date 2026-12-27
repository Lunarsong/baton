// Your account's sections by their address: /me#keyboard, which the keyboard
// help links to, /me#connections, which Team links to, and /me#signins each
// open with their section in view, its heading under the app bar.
import type { Page } from '@playwright/test'
import { expect, test } from './support/fixtures'

/** Where the section's heading is, once it stays there: its top, and the app bar's foot. */
async function heading(page: Page, id: string) {
  const at = () => page.evaluate((x) => ({ top: document.getElementById(`${x}-title`)?.getBoundingClientRect().top ?? -1, bar: document.querySelector('header')!.getBoundingClientRect().bottom, tall: innerHeight }), id)
  await expect(page.locator(`#${id}-title`)).toBeVisible()
  await expect(page.locator(`#${id}`)).not.toContainText('Loading')
  await expect.poll(async () => JSON.stringify(await at()) === (await page.waitForTimeout(200), JSON.stringify(await at()))).toBe(true)
  return at()
}

test('Your account opens at the section its address names @desktop @webkit', async ({ leadPage: page }) => {
  // Short enough that none of the three is in view at the page's top.
  await page.setViewportSize({ width: 1280, height: 420 })
  for (const id of ['keyboard', 'signins', 'connections']) {
    await page.goto('/w/PA/board')
    await page.goto(`/me#${id}`)
    const h = await heading(page, id)
    expect(h.top, `${id}’s heading is under the bar`).toBeGreaterThanOrEqual(h.bar)
    expect(h.top, `${id}’s heading is in view`).toBeLessThan(h.tall - 60)
    if (id === 'keyboard') expect(h.top, 'Keyboard is at the top').toBeLessThan(h.bar + 80)
  }

  // From the keyboard help on the page itself, again after scrolling away: it links there while single keys are off.
  await page.goto('/me#keyboard')
  await page.getByTestId('shortcuts-switch').click()
  await expect(page.locator('html')).toHaveAttribute('data-shortcuts', 'off')
  await heading(page, 'keyboard')
  await page.evaluate(() => scrollTo(0, document.body.scrollHeight))
  await page.getByRole('button', { name: 'Keyboard shortcuts', exact: true }).click()
  await page.getByRole('dialog', { name: 'Keyboard shortcuts' }).getByRole('link', { name: 'Your account' }).click()
  await expect.poll(async () => (await heading(page, 'keyboard')).top).toBeLessThan(200)
})
