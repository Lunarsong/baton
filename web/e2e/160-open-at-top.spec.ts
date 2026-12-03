// Playwright test 160 (hotfix batch 20): a phone's board opens at its top,
// though the last ticket opened sits far down its state (BAT-106: every
// page opens at its top; R2-77's choice of that state's tab stays); and
// The Dashboard's frame is the blend's narrow page, 1,240 wide with its gutters,
// as slice 3's needs-3.html draws it (BAT-97, R317). HF20_SHOTS names a
// folder for the pictures, with the design page beside each.
import type { Page } from '@playwright/test'
import { want } from './support/api'
import { move } from './support/decision'
import { boardReady, expect, test } from './support/fixtures'
import { needsWorld } from './support/needs'
import { shot } from './support/shots'
import { newTicket, openTicket, setLook } from './support/ticket'

/** The vertical scroll of the window and of every element in the page: all 0 when a page opens at its top. */
function scrolled(page: Page): Promise<string[]> {
  return page.evaluate(() => {
    const out = window.scrollY !== 0 ? [`window ${window.scrollY}`] : []
    for (const el of Array.from(document.querySelectorAll('#main, #main *'))) if (el.scrollTop !== 0) out.push(`${el.tagName}.${el.className} ${el.scrollTop}`)
    return out
  })
}

test('a phone opens the board at its top, though the last ticket opened sits far down its state @phone', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  let last = ''
  for (let i = 1; i <= 8; i++) {
    last = await newTicket(lead.web, `Receipt line ${i} names its refund`, { goal: 'The receipt names each refund.' })
    want(await move(lead.web, last, 'ready'), 200, 'ticket.transition to ready')
  }
  await setLook(lead, { palette: 'slate', theme: 'light' })
  await openTicket(page, last)
  await page.goto('/w/PA/board')
  await boardReady(page)
  // The board shows the last ticket's state (R2-77), its card among the rest.
  await expect(page.locator(`[data-testid="card"][data-key="${last}"]`)).toBeAttached()
  await page.waitForTimeout(400)
  expect(await scrolled(page)).toEqual([])
  const create = await page.locator('#main a[href="/w/PA/new"]').first().boundingBox()
  expect(create!.y).toBeGreaterThanOrEqual(0)
  await shot(page, 'board-390', 'board-3.html')
})

test('The Dashboard draws its frame at the blend\'s narrow page, 1,240 wide at 1440, and fits the window at 1280 @desktop', async ({ leadPage: page, lead, baton }) => {
  test.setTimeout(120_000)
  await needsWorld(baton, lead)
  await setLook(lead, { palette: 'slate', theme: 'light' })
  const seen: { width: number; frame: number; right: number; room: number }[] = []
  for (const width of [1440, 1280]) {
    await page.setViewportSize({ width, height: 900 })
    await page.goto('/?ws=PA')
    await expect(page.getByTestId('needs-count')).toBeVisible()
    const box = (await page.locator('#main [data-page-frame]').first().boundingBox())!
    const room = await page.evaluate(() => document.documentElement.clientWidth)
    seen.push({ width, frame: Math.round(box.width), right: box.x + box.width, room })
    await shot(page, `needs-${width}`, 'needs-3.html')
  }
  // Both widths are shot before either is judged, so a run before the change draws them too.
  for (const s of seen) {
    expect(s.frame, `the frame at ${s.width}`).toBe(Math.min(1240, s.room))
    expect(s.right, `the frame's right edge at ${s.width}`).toBeLessThanOrEqual(s.room)
  }
})

test('Owed draws its rows in the Dashboard\'s frame, 1,240 wide at 1440, and fits the window at 1280 @desktop', async ({ leadPage: page, lead, baton }) => {
  test.setTimeout(120_000)
  await needsWorld(baton, lead)
  await setLook(lead, { palette: 'slate', theme: 'light' })
  const frame = async () => Math.round((await page.locator('#main [data-page-frame]').first().boundingBox())!.width)
  const room = () => page.evaluate(() => document.documentElement.clientWidth)
  const seen: { width: number; needs: number; owed: number; room: number }[] = []
  for (const width of [1440, 1280]) {
    await page.setViewportSize({ width, height: 900 })
    await page.goto('/?ws=PA')
    await expect(page.locator('#main [role="status"][data-state="live"]')).toHaveText('Live')
    const needs = await frame()
    await shot(page, `needs-${width}-live`)
    await page.goto('/owed')
    await expect(page.getByTestId('owed-row').first()).toBeVisible()
    seen.push({ width, needs, owed: await frame(), room: await room() })
    await shot(page, `owed-${width}`)
  }
  // Both widths are shot before either is judged, so a run before the change draws them too.
  for (const s of seen) {
    expect(s.owed, `Owed's frame at ${s.width}`).toBe(Math.min(1240, s.room))
    expect(s.owed, `Owed's frame against the Dashboard's at ${s.width}`).toBe(s.needs)
  }
})
