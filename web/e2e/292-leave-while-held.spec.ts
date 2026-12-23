// An answer held for the undo window when Baton is left (BAT-217): the tab
// closed on the decision's page, or on a page the person went on to, no
// question asked, and the server has the answer; another site and back, and
// the card shows the answer, never the Undo. A link in the app sends nothing
// yet: 298-undo-follows. After Undo nothing is sent, whatever leaves.
import type { Locator, Page } from '@playwright/test'
import { decision } from './support/decision'
import { expect, test } from './support/fixtures'
import { readabilityWorld } from './support/readability'

test.use({ demo: false })

const pick = (card: Locator, k: string) => card.locator(`[data-testid="option"][data-option="${k}"]`).click()

/** Opens a decision's page, picks B and presses Send; the window runs. */
async function hold(page: Page, d: string) {
  await page.goto(`/d/${d}`)
  await pick(page.getByTestId('decision-card'), 'B')
  await page.getByTestId('send').click()
  await expect(page.getByTestId('undo')).toBeVisible()
}

test('a held answer goes when its tab closes, there or on the next page; after Undo it never goes @webkit', async ({ leadPage: _, lead, context, browserName }) => {
  test.setTimeout(120_000)
  const w = await readabilityWorld(lead.web)
  const state = async (d: string) => (await decision(lead.web, d)).state
  // Undone, then left: nothing goes.
  const tab = await context.newPage()
  const asked: string[] = []
  tab.on('dialog', (d) => (asked.push(d.type()), void d.accept()))
  await hold(tab, w.D4)
  await tab.getByTestId('undo').click()
  await tab.getByRole('link', { name: /^Dashboard/ }).first().click()
  await expect(tab.getByRole('heading', { name: 'Dashboard', level: 1 })).toBeVisible()
  expect(await state(w.D4)).toBe('open')
  // Held, then the tab closed: the answer is stored, with no question asked.
  await hold(tab, w.D4)
  expect(await state(w.D4)).toBe('open')
  // Playwright's WebKit tells the page nothing when it is asked to run beforeunload.
  await tab.close(browserName === 'webkit' ? {} : { runBeforeUnload: true })
  await expect.poll(() => state(w.D4)).toBe('answered')
  expect(asked).toEqual([])

  // Held, then a link in the app to its ticket, where it counts on, then the tab closed.
  const next = await context.newPage()
  next.on('dialog', (d) => (asked.push(d.type()), void d.accept()))
  await hold(next, w.D3)
  await next.locator('main a[href^="/t/"]').first().click()
  await expect(next.getByTestId('held-words')).toContainText(`Sending ${w.D3}, B`)
  expect(await state(w.D3)).toBe('open')
  await next.close(browserName === 'webkit' ? {} : { runBeforeUnload: true })
  await expect.poll(() => state(w.D3)).toBe('answered')
  expect(asked).toEqual([])
})

test('an answer held on the Dashboard counts on past a link, then says it was sent, and one held as the page goes shows as sent when it is back @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  const w = await readabilityWorld(lead.web)
  const state = async (d: string) => (await decision(lead.web, d)).state
  await page.goto('/')
  const row = page.locator(`li[data-object="${w.D3}"]`)
  await row.getByTestId('needs-row-link').click()
  await pick(row.getByTestId('needs-open-item'), 'B')
  await row.getByTestId('send').click()
  await expect(page.getByTestId('needs-sent')).toContainText(`Sending ${w.D3} in`)
  expect(await state(w.D3)).toBe('open')
  await page.evaluate(() => document.querySelector<HTMLAnchorElement>('main a[href^="/t/"]')!.click())
  await expect(page).toHaveURL(/\/t\//)
  await expect(page.getByTestId('held-words')).toContainText(`Sending ${w.D3}, B`)
  expect(await state(w.D3)).toBe('open')
  await expect(page.getByTestId('toast')).toContainText(`Sent: ${w.D3}, B`, { timeout: 15_000 })
  expect(await state(w.D3)).toBe('answered')
  await page.goto(`/d/${w.D4}`)

  await pick(page.getByTestId('decision-card'), 'B')
  await page.getByTestId('send').click()
  await expect(page.getByTestId('undo')).toBeVisible()
  await page.goto('about:blank')
  await expect.poll(() => state(w.D4)).toBe('answered')
  await page.goBack()
  await expect(page.getByTestId('undo')).toHaveCount(0)
  await expect(page.getByText('Sending in')).toHaveCount(0)
  expect((await decision(lead.web, w.D4)).answers).toHaveLength(1)
})
