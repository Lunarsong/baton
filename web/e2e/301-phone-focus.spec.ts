// A phone's section head stays under the app bar as the Dashboard scrolls,
// and what takes the focus by Tab, either way, is never under it (WCAG
// 2.4.11): in a phone's window, one cut by a keyboard or a zoom, and one so
// short that the head scrolls away instead.
import type { Page } from '@playwright/test'
import { agentOn } from './support/api'
import { raise } from './support/decision'
import { expect, test } from './support/fixtures'

/** What the focused control has over it, at its top, middle and foot; its name when something has. */
const covered = (page: Page) =>
  page.evaluate(async () => {
    await new Promise<void>((r) => requestAnimationFrame(() => requestAnimationFrame(() => r())))
    const e = document.activeElement as HTMLElement | null
    if (!e || !e.closest('[data-testid="needs-section"] ul')) return ''
    const r = e.getBoundingClientRect()
    const over = [r.top + 2, r.top + r.height / 2, r.bottom - 2]
      .filter((y) => y >= 0 && y < innerHeight)
      .map((y) => document.elementFromPoint(r.left + Math.min(12, r.width / 2), y))
      .map((t) => t?.closest('header, [data-testid="needs-section"] > div:first-child'))
      .find((t) => t && !t.contains(e))
    return over ? `${e.dataset.testid ?? e.tagName} at ${Math.round(r.top)}` : ''
  })

for (const [w, h] of [[390, 844], [390, 341], [320, 256], [320, 220], [320, 200]] as const)
  test(`@desktop Tab, either way, lands clear of a section's head at ${w} × ${h}`, async ({ leadPage: page, lead }) => {
    const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
    const keys: string[] = []
    for (let i = 0; i < 6; i++) keys.push((await raise(impl.session, { question: `Do gift cards apply before shipping, case ${i}?` })).key)
    await page.setViewportSize({ width: w, height: h })
    await page.goto('/')
    const head = page.locator('[data-testid="needs-section"][data-section="decide"] > div').first()
    await expect(head).toHaveCSS('position', h > 340 ? 'sticky' : 'static')
    await page.locator(`li[data-object="${keys[2]}"]`).getByTestId('needs-row-link').click()
    await expect(page.getByTestId('send')).toBeVisible()
    const bad: string[] = []
    let inRows = 0
    for (const key of ['Tab', 'Shift+Tab']) {
      if (key === 'Tab') await page.locator('main a, main button').first().focus()
      for (let i = 0; i < 40; i++) {
        await page.keyboard.press(key)
        if (await page.evaluate(() => !!document.activeElement?.closest('[data-testid="needs-section"] ul'))) inRows++
        const c = await covered(page)
        if (c) bad.push(`${key}: ${c}`)
      }
    }
    expect(inRows).toBeGreaterThan(20)
    expect(bad).toEqual([])
  })
