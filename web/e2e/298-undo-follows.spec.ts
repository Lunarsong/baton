// The undo countdown follows the person to the next page (BAT-217, the
// owner's choice in BAT-D119): the same ten seconds, with Undo, in the
// toasts' place, then Sent. Undone there, nothing is sent and the link leads
// back to the decision with the answer as it was. Back on the decision while
// it counts, it is held there and not twice. The line is over the page's
// bars and clear of the + button, at 1280 and 390 pixels, dark and light.
import type { Page } from '@playwright/test'
import { decision } from './support/decision'
import { expect, test } from './support/fixtures'
import { readabilityWorld } from './support/readability'
import { graphite, shot } from './support/weighIn'

test.use({ demo: false })

const line = (page: Page) => page.getByTestId('held-line')

/** The decision's page, B with a comment, Send pressed; then a link in the app to its ticket's board. */
async function leave(page: Page, d: string) {
  await page.goto(`/d/${d}`)
  await page.getByTestId('decision-card').locator('[data-testid="option"][data-option="B"]').click()
  await page.getByTestId('send').click()
  await expect(page.getByTestId('undo')).toBeVisible()
  await expect(line(page)).toHaveCount(0)
  await page.evaluate(() => document.querySelector<HTMLAnchorElement>('main a[href^="/t/"]')!.click())
  await expect(page).toHaveURL(/\/t\//)
  await expect(line(page)).toContainText(new RegExp(`Sending ${d}, B: .*, in [4-9] s\\.`))
}

for (const theme of ['light', 'dark'] as const)
  test(`the line stands in the toasts’ place, whole, clear of the + button, ${theme} @desktop @phone @webkit`, async ({ leadPage: page, lead }) => {
    const w = await readabilityWorld(lead.web)
    await graphite(lead.web, theme)
    await leave(page, w.D3)
    await shot(page, `u-follow-${theme}`)
    const [at, plus] = [await line(page).boundingBox(), await page.locator('[data-quick-actions] button').first().boundingBox()]
    const width = page.viewportSize()!.width
    expect(at!.x).toBeGreaterThanOrEqual(0)
    expect(at!.x + at!.width).toBeLessThanOrEqual(width)
    expect(at!.y + at!.height).toBeLessThanOrEqual(plus!.y)
    for (const b of await line(page).getByRole('button').all()) {
      const size = await b.boundingBox()
      expect(Math.min(size!.height, size!.width)).toBeGreaterThanOrEqual(width < 700 ? 44 : 24)
      expect(await b.evaluate((el) => { const r = el.getBoundingClientRect(); return el.contains(document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2)) })).toBe(true)
    }
    expect((await decision(lead.web, w.D3)).state).toBe('open')
    await expect(page.getByTestId('toast')).toContainText(`Sent: ${w.D3}, B`, { timeout: 15_000 })
    await shot(page, `u-sent-${theme}`)
    expect((await decision(lead.web, w.D3)).answers).toHaveLength(1)
  })

test('Undo by the keyboard on the next page sends nothing, and its link leads back to the answer as it was @desktop', async ({ leadPage: page, lead }) => {
  const w = await readabilityWorld(lead.web)
  await leave(page, w.D3)
  await expect(page.getByTestId('held-said')).toHaveText(new RegExp(`Sending ${w.D3}, B: .*, in \\d+ seconds\\. Press U to undo\\.`))
  await page.getByTestId('held-undo').focus()
  await page.keyboard.press('Enter')
  await expect(page.getByTestId('held-back')).toBeFocused()
  await shot(page, 'u-undone')
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(`/d/${w.D3}`)
  await expect(page.getByTestId('send-summary')).toContainText('B')
  await expect(page.getByTestId('send')).toBeEnabled()
  await page.waitForTimeout(10_500)
  expect((await decision(lead.web, w.D3)).state).toBe('open')
})

test('back on the decision while it counts, it is held there and not twice; two held at once each have their Undo @desktop @phone', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  const w = await readabilityWorld(lead.web)
  await leave(page, w.D3)
  await page.goBack()
  await expect(page.getByTestId('undo')).toBeVisible()
  await expect(line(page)).toHaveCount(0)
  await page.getByTestId('undo').click()
  await page.getByTestId('send').click()
  await page.evaluate((to) => { history.pushState(null, '', to); dispatchEvent(new PopStateEvent('popstate')) }, `/d/${w.D4}`)
  await page.getByTestId('decision-card').locator('[data-testid="option"][data-option="A"]').click()
  await page.getByTestId('send').click()
  await page.evaluate(() => { history.pushState(null, '', '/me'); dispatchEvent(new PopStateEvent('popstate')) })
  await expect(line(page)).toHaveCount(2)
  for (const u of await page.getByTestId('held-undo').all()) await expect(u).toBeVisible()
  await shot(page, 'u-two')
  await page.getByTestId('held-undo').first().click()
  await expect(line(page)).toHaveCount(1)
  await expect.poll(async () => (await decision(lead.web, w.D4)).state, { timeout: 15_000 }).toBe('answered')
  expect((await decision(lead.web, w.D3)).state).toBe('open')
})
