import { expect, type Locator, type Page } from '@playwright/test'

/** The app bar's Manage, opened where the whole nav shows: its list of places. */
export async function openManage(page: Page): Promise<Locator> {
  const button = page.getByTestId('nav-manage')
  await expect(button).toBeVisible()
  if ((await button.getAttribute('aria-expanded')) !== 'true') await button.click()
  const list = page.locator('#appbar-manage')
  await expect(list).toBeVisible()
  return list
}
