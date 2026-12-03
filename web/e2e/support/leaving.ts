// Leaving a page while an editor has changes (R361): each way of leaving
// asks first. An in-app link, Back and Forward get the house "Discard your
// text?", and Keep editing (or Esc) stays on the page with the text as it
// was; a reload and a closed tab get the browser's own prompt. Discard
// leaves. The page must have been reached in the app, with a page behind it
// and one ahead of it in the history.
import AxeBuilder from '@axe-core/playwright'
import type { Locator, Page } from '@playwright/test'
import { expect } from './fixtures'

/** The page's crumbs, whose links leave it in the app. */
export function crumbs(page: Page): Locator {
  return page.getByRole('navigation', { name: 'Breadcrumb' })
}

/**
 * Reaches the page from the Docs list in the app (`reach`), and puts the
 * Docs list ahead of it too, so Back and Forward each leave it.
 */
export async function arriveWithHistory(page: Page, reach: () => Promise<void>, at: RegExp) {
  await page.goto('/w/PA/docs')
  await reach()
  await expect(page).toHaveURL(at)
  await crumbs(page).getByRole('link', { name: 'Docs', exact: true }).click()
  await expect(page).toHaveURL(/\/w\/PA\/docs$/)
  await page.goBack()
  await expect(page).toHaveURL(at)
}

/** Every way of leaving asks first and keeps the text; then Discard on Back leaves, for `back`. */
export async function leavingAsks(page: Page, field: Locator, typed: string, back: RegExp) {
  const here = page.url()
  const ask = page.getByTestId('leave-discard')
  const keep = ask.getByRole('button', { name: 'Keep editing' })
  const stays = async () => {
    await expect(ask).toBeHidden()
    expect(page.url()).toBe(here)
    await expect(field).toHaveValue(typed)
  }
  // An in-app link: the house ask, with Keep editing focused.
  await crumbs(page).getByRole('link', { name: 'Docs', exact: true }).click()
  await expect(ask).toBeVisible()
  await expect(ask.getByText('Discard your text?')).toBeVisible()
  await expect(keep).toBeFocused()
  expect(page.url()).toBe(here)
  expect((await new AxeBuilder({ page }).include('[data-testid="leave-discard"]').analyze()).violations).toEqual([])
  await keep.click()
  await stays()
  // Back: the address comes back while it asks; Esc keeps editing, as Keep editing does.
  await page.goBack()
  await expect(ask).toBeVisible()
  await expect(keep).toBeFocused()
  expect(page.url()).toBe(here)
  await page.keyboard.press('Escape')
  await stays()
  // Forward.
  await page.goForward()
  await expect(ask).toBeVisible()
  await keep.click()
  await stays()
  // A reload, then closing the tab: the browser's own prompt; staying keeps the text.
  for (const leave of [() => page.evaluate(() => void setTimeout(() => location.reload(), 0)), () => page.close({ runBeforeUnload: true })]) {
    const asked = page.waitForEvent('dialog', { timeout: 5000 })
    await leave()
    const d = await asked
    expect(d.type()).toBe('beforeunload')
    await d.dismiss()
    await stays()
  }
  // Discard leaves: Back goes on.
  await page.goBack()
  await expect(ask).toBeVisible()
  await ask.getByRole('button', { name: 'Discard' }).click()
  await expect(page).toHaveURL(back)
  await expect(ask).toBeHidden()
}
