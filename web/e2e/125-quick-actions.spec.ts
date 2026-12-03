// The quick-action button (D68; R214, R241): a round floating button on
// every page, desktop and phone, opening New ticket and Ask. It never
// covers the last row (the page leaves room) or a page's own pinned bar
// (it rises over it), and on a phone it sits above the bottom edge.
import type { Locator, Page } from '@playwright/test'
import { expect, test } from './support/fixtures'
import { append, newTicket, openTicket } from './support/ticket'

const box = async (l: Locator) => (await l.boundingBox())!

async function quick(page: Page) {
  const button = page.getByTestId('quick-actions')
  await expect(button).toBeVisible()
  return button
}

test('the button is on the Dashboard, the board and a ticket; its menu opens New ticket and Ask', async ({ leadPage: page, lead }) => {
  const t = await newTicket(lead.web, 'Zorvex the receipts', { goal: 'Receipts exported.' })
  for (const path of ['/?ws=PA', '/w/PA/board']) {
    await page.goto(path)
    const b = await box(await quick(page))
    expect(Math.round(b.width)).toBe(56)
    expect(Math.round(b.height)).toBe(56)
  }
  await openTicket(page, t)
  const button = await quick(page)
  await expect(button).toHaveAttribute('aria-expanded', 'false')
  await button.click()
  await expect(button).toHaveAttribute('aria-expanded', 'true')
  const menu = page.getByTestId('quick-actions-panel')
  await expect(menu.getByRole('button')).toHaveText([/^New ticket\s*c$/, /^Ask a question\s*q$/])
  await menu.getByTestId('quick-ask').click()
  const dlg = page.getByTestId('ask-dialog')
  await expect(dlg).toBeVisible()
  // On a ticket, Ask starts there.
  await expect(dlg.getByTestId('ask-about-this')).toBeChecked()
  await dlg.getByRole('button', { name: 'Cancel' }).click()
  await expect(dlg).toBeHidden()
  await button.click()
  await page.getByTestId('quick-new').click()
  await expect(page).toHaveURL(/\/w\/PA\/new$/)
})

test('the button leaves the last row clear at the foot of a page', async ({ leadPage: page }) => {
  await page.goto('/?ws=PA')
  await expect(page.getByRole('heading', { name: 'Dashboard', level: 1 })).toBeVisible()
  // The Dashboard on a fresh server scrolls, so its rows settle before the
  // scroll to its foot: the quiet tail's line drawn under the sections
  // with rows (its empty kinds are words there, R464), and the live mark
  // past Connecting….
  await expect(page.getByTestId('needs-empty-kinds')).toBeVisible()
  await expect(page.getByTestId('needs-section')).toHaveCount(2)
  await expect(page.getByTestId('live-mark')).not.toHaveAttribute('data-state', 'connecting')
  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight))
  const button = await box(await quick(page))
  const last = await page.evaluate(() => {
    const main = document.querySelector('main')!
    let bottom = 0
    for (const el of Array.from(main.querySelectorAll('*'))) {
      const r = el.getBoundingClientRect()
      if (r.height > 0) bottom = Math.max(bottom, r.bottom)
    }
    return bottom
  })
  expect(last).toBeLessThanOrEqual(button.y)
  // Above the window's bottom edge.
  const height = page.viewportSize()!.height
  expect(button.y + button.height).toBeLessThanOrEqual(height - 12)
})

// A page tall enough to scroll keeps room under its last control, so at the
// foot no control is under the button: a ticket of 24 notes, at 1280 and
// 390 (R268). The Dashboard on a fresh server scrolls by less than a window
// (the test above); the ticket's notes make a page many windows tall. Without
// the page's foot room, at 390 the history's summary, the ticket's last
// control, lies under the button; at 1280 the ticket's own room below its
// columns keeps it clear.
test('a page tall enough to scroll keeps room under its last control: nothing is under the button at its foot', async ({ leadPage: page, lead }) => {
  const t = await newTicket(lead.web, 'Refund rows in the October export', { goal: 'The export lists refunds as their own rows.' })
  for (let i = 1; i <= 24; i++) await append(lead.web, t, { type: 'note', body: `Checked batch ${i} of the October export: its refund rows match the bank.` })
  await openTicket(page, t)
  await expect(page.getByText('Checked batch 24 of the October export')).toBeVisible()
  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight))
  const button = await box(await quick(page))
  const foot = await page.evaluate(({ x, y, width, height }) => {
    const scrolls = document.documentElement.scrollHeight > window.innerHeight
    const main = document.querySelector('main')!
    const controls = Array.from(main.querySelectorAll<HTMLElement>('a[href], button, input, select, textarea, summary, [role=button], [tabindex]'))
    const under: string[] = []
    let last = 0
    for (const el of controls) {
      if (!el.checkVisibility()) continue
      const r = el.getBoundingClientRect()
      if (r.width === 0 || r.height === 0) continue
      last = Math.max(last, r.bottom)
      if (r.right > x && r.left < x + width && r.bottom > y && r.top < y + height) under.push(`${el.tagName.toLowerCase()} ${el.dataset.testid ?? ''} ${(el.textContent ?? '').trim().slice(0, 20)}`)
    }
    return { scrolls, under, last }
  }, button)
  expect(foot.scrolls).toBe(true)
  expect(foot.under).toEqual([])
  expect(foot.last).toBeLessThanOrEqual(button.y)
})

test('@phone the button rises over a pinned bar: New ticket’s actions', async ({ leadPage: page }) => {
  await page.goto('/w/PA/new')
  const bar = page.locator('[data-sticky-actions]')
  await expect(bar).toBeVisible()
  const height = page.viewportSize()!.height
  const b = await box(bar)
  // The bar is pinned at the foot.
  expect(Math.round(b.y + b.height)).toBeGreaterThanOrEqual(height - 1)
  const button = await quick(page)
  await expect.poll(async () => (await box(button)).y + (await box(button)).height).toBeLessThanOrEqual(b.y)
})
