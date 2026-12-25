// A phone's section head stays under the app bar as the Dashboard scrolls,
// and what takes the focus by Tab, either way, is never under it (WCAG
// 2.4.11): in a phone's window, one cut by a keyboard or a zoom, and one so
// short that the head scrolls away instead.
import type { Page } from '@playwright/test'
import { agentOn, humanOn } from './support/api'
import { newArc, shape } from './support/arcs'
import { raise } from './support/decision'
import { expect, test } from './support/fixtures'
import { goalTicket } from './support/needs'
import { append } from './support/ticket'

/** What the focused control has over it, at its top, middle and foot; its name when something has. */
const covered = (page: Page) =>
  page.evaluate(async () => {
    await new Promise<void>((r) => requestAnimationFrame(() => requestAnimationFrame(() => r())))
    const e = document.activeElement as HTMLElement | null
    const sec = e?.closest('[data-testid="needs-section"]')
    if (!e || !sec || sec.firstElementChild?.contains(e)) return ''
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

// Each control on its own, scrolled to where the head would be over it: a
// row's, and those a section has outside its rows (another's decisions, and
// what you asked).
for (const [w, h] of [[390, 844], [320, 568]] as const)
  test(`@desktop every control of a section takes the focus clear of its head at ${w} × ${h}`, async ({ leadPage: page, lead }) => {
    const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
    await humanOn(lead.web, 'PA', 'ana', 'member', ['implementer'])
    for (const addressee of ['lead', 'lead', 'ana']) await raise(impl.session, { question: `Do gift cards apply before shipping, for ${addressee}?`, addressee })
    const t = await goalTicket(lead.web, 'Gift cards at checkout')
    await append(impl.session, t, { type: 'question', body: 'Which receipt shows the balance?', fields: { addressee: 'lead' } })
    await append(lead.web, t, { type: 'question', body: 'Is the balance read once?', fields: { addressee: 'impl-1' } })
    await page.setViewportSize({ width: w, height: h })
    await page.goto('/')
    await expect(page.getByTestId('needs-quiet-show')).toBeVisible()
    await expect(page.getByTestId('needs-asked')).toBeVisible()
    // Room to scroll the last of them up to the head too.
    await page.evaluate(() => (document.body.style.paddingBottom = '100vh'))
    // A head of three lines, as a larger text makes it: the rows keep clear of it as drawn.
    if (w === 320) await page.evaluate(() => document.querySelectorAll<HTMLElement>('[data-testid="needs-section"] > div:first-child').forEach((e) => (e.style.minHeight = '96px')))
    const bad: string[] = []
    const seen = new Set<string>()
    for (let i = 0; ; i++) {
      // The control after the i-th has the focus, and the i-th is 10 pixels under the app bar.
      const more = await page.evaluate((n) => {
        const all = Array.from(document.querySelectorAll<HTMLElement>('a[href], button:not([disabled]), input, select, textarea, summary')).filter((e) => e.tabIndex >= 0 && e.getClientRects().length > 0)
        const at = all.findIndex((e) => e.closest('[data-testid="needs-section"]')) + n
        if (!all[at]?.closest('[data-testid="needs-section"]') || !all[at + 1]) return false
        window.scrollTo(0, all[at].getBoundingClientRect().top + scrollY - 66)
        all[at + 1].focus({ preventScroll: true })
        return true
      }, i)
      if (!more) break
      await page.keyboard.press('Shift+Tab')
      const c = await covered(page)
      if (c) bad.push(c)
      seen.add(await page.evaluate(() => (document.activeElement as HTMLElement).dataset.testid ?? ''))
    }
    expect([...seen]).toEqual(expect.arrayContaining(['needs-row-link', 'needs-quiet-show', 'needs-asked']))
    expect(bad).toEqual([])
  })

/** Tabs through the page both ways: what fits between the app bar and the row pinned at the foot, yet lies under the app bar. */
async function underAppBar(page: Page) {
  const bad: string[] = []
  let fits = 0
  for (const key of ['Tab', 'Shift+Tab'])
    for (let i = 0; i < 40; i++) {
      await page.keyboard.press(key)
      const at = await page.evaluate(async () => {
        await new Promise<void>((r) => requestAnimationFrame(() => requestAnimationFrame(() => r())))
        const e = document.activeElement as HTMLElement
        const pinned = (x: Element) => ['sticky', 'fixed'].includes(getComputedStyle(x).position) && getComputedStyle(x).bottom === '0px'
        const bar = Array.from(document.querySelectorAll('main *')).find(pinned)!
        const top = document.querySelector('header')!.getBoundingClientRect().bottom
        const r = e.getBoundingClientRect()
        if (!e.closest('main') || bar.contains(e) || r.height > bar.getBoundingClientRect().top - top) return
        return { name: e.dataset.testid ?? e.tagName, under: Math.round(top - r.top) }
      })
      if (!at) continue
      fits++
      if (at.under > 0) bad.push(`${key}: ${at.name} by ${at.under}`)
    }
  expect(fits).toBeGreaterThan(20)
  return bad
}

// Windows with just room for a control between the app bar and the row
// pinned at the foot: an arc's approval, and a long form's actions.
test('@desktop Tab, either way, lands clear of the app bar over an arc’s pinned approval', async ({ leadPage: page, lead }) => {
  const planner = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'arcs_propose'])
  const arc = await newArc(lead.web, 'Gift wrap at checkout')
  await shape(lead.web, planner, arc, ['A wrap option on the payment step'])
  await page.setViewportSize({ width: 320, height: 230 })
  await page.goto(`/t/${arc}`)
  await expect(page.getByTestId('arc-approve')).toBeVisible()
  expect(await underAppBar(page)).toEqual([])
})

test('@desktop Tab, either way, lands clear of the app bar over a long form’s pinned actions', async ({ leadPage: page }) => {
  await page.setViewportSize({ width: 320, height: 176 })
  await page.goto('/w/PA/new')
  await expect(page.getByTestId('new-goal')).toBeVisible()
  expect(await underAppBar(page)).toEqual([])
})
