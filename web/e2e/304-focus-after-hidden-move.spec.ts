// BAT-270: a card moved with the keyboard to where no card is drawn, a column
// whose cards are hidden or a phone's other state, leaves the focus on the
// next card of the column it left, so the next key goes on from there; with
// none left, on what says where it went.
import type { Page } from '@playwright/test'
import { boardReady, column, expect, test } from './support/fixtures'
import { goalTicket } from './support/needs'

const focused = (page: Page) => page.evaluate(() => (document.activeElement as HTMLElement | null)?.dataset?.cardLink ?? document.activeElement?.getAttribute('aria-label') ?? document.activeElement?.textContent ?? null)

/** Moves the focused card to its picker's button of this name, with the keyboard alone. */
async function moveFocused(page: Page, key: string, to: RegExp): Promise<void> {
  await page.keyboard.press('m')
  const picker = page.getByRole('dialog', { name: `Move ${key}` })
  await expect(picker.getByRole('button', { name: /Move to Ready/ })).toBeFocused()
  const target = picker.getByRole('button', { name: to })
  while (!(await target.evaluate((b) => b === document.activeElement))) await page.keyboard.press('j')
  await page.keyboard.press('Enter')
  await expect(picker).toBeHidden()
}

test.describe('@desktop', () => {
  test('to a column whose cards are hidden: the next card, the one before the last, then the column’s Show', async ({ leadPage: page, lead }) => {
    for (let i = 0; i < 3; i++) await goalTicket(lead.web, `Out of sight ${i + 1}`)
    await page.addInitScript(() => localStorage.setItem('baton.hidden-columns:PA', JSON.stringify(['ready'])))
    await page.goto('/w/PA/board')
    await boardReady(page)
    const cards = column(page, 'backlog').locator('[data-card-link]')
    let keys = await cards.evaluateAll((ls) => ls.map((l) => (l as HTMLElement).dataset.cardLink!))
    expect(keys.length).toBeGreaterThanOrEqual(3)
    // One in the middle, then each last one, until the column is empty.
    let at = 1
    while (keys.length) {
      const key = keys[at]
      await page.locator(`[data-card-link="${key}"]`).focus()
      await moveFocused(page, key, /Move to Ready/)
      await expect(page.locator(`[data-card-link="${key}"]`)).toHaveCount(0)
      const next = keys[at + 1] ?? keys[at - 1]
      await expect.poll(() => focused(page), `after ${key}, of ${keys.join(' ')}`).toBe(next ?? 'Show the cards in Ready')
      keys = keys.filter((k) => k !== key)
      at = keys.length - 1
    }
  })

  test('on a phone’s width, which shows one state at a time: the next card, then the state’s tab', async ({ leadPage: page, lead }) => {
    await goalTicket(lead.web, 'One state at a time')
    await page.setViewportSize({ width: 390, height: 800 })
    await page.goto('/w/PA/board')
    await boardReady(page)
    const tab = page.getByRole('tab', { selected: true })
    await expect(tab).toContainText('Backlog')
    const cards = page.locator('[data-card-link]')
    let keys = await cards.evaluateAll((ls) => ls.map((l) => (l as HTMLElement).dataset.cardLink!))
    while (keys.length) {
      const [key, next] = keys
      await page.locator(`[data-card-link="${key}"]`).focus()
      await moveFocused(page, key, /Move to Ready/)
      await expect(page.locator(`[data-card-link="${key}"]`)).toHaveCount(0)
      if (next) await expect.poll(() => focused(page)).toBe(next)
      else await expect(tab).toBeFocused()
      await expect(tab).toContainText('Backlog')
      keys = keys.slice(1)
    }
  })
})
