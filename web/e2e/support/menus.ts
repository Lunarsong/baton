// A popover menu shows every option whole (BAT-192): each option inside the
// window and the topmost thing at the middle of each edge and its centre, so
// no box around it cuts it off and nothing covers it. At the window's foot
// it opens just above its button (BAT-193).
import type { Locator, Page } from '@playwright/test'
import { expect, test } from './fixtures'

/** Opens the menu with its button mid-window or at the window's foot, and says what of each option does not show whole; then closes it. */
export async function cutOptions(page: Page, button: Locator, at: 'center' | 'end'): Promise<string[]> {
  await button.evaluate((e, block) => e.scrollIntoView({ block }), at)
  await button.click()
  const panel = page.locator(`[id="${await button.getAttribute('aria-controls')}"]`)
  await expect(panel).toBeVisible()
  const cut = await panel.evaluate((p) => {
    const out: string[] = []
    const w = document.documentElement.clientWidth
    const h = document.documentElement.clientHeight
    const options = Array.from(p.querySelectorAll('button'))
    if (options.length === 0) return ['no options']
    for (const b of options) {
      const r = b.getBoundingClientRect()
      const name = b.textContent?.trim()
      if (r.top < 0 || r.left < 0 || r.bottom > h || r.right > w) {
        out.push(`${name}: outside the window, ${Math.round(r.top)} to ${Math.round(r.bottom)} of ${h}`)
        continue
      }
      // The middle of each edge, clear of the rounded corners, and the centre.
      const x = (r.left + r.right) / 2
      const y = (r.top + r.bottom) / 2
      const at = [
        [x, r.top + 1],
        [x, r.bottom - 1],
        [r.left + 1, y],
        [r.right - 1, y],
        [x, y],
      ]
      for (const [px, py] of at) {
        const top = document.elementFromPoint(px, py)
        if (!top || !b.contains(top)) {
          out.push(`${name}: at ${Math.round(px)},${Math.round(py)} the window shows ${top ? `${top.tagName.toLowerCase()}.${String(top.className).split(' ')[0]}` : 'nothing'}`)
          break
        }
      }
    }
    return out
  })
  await page.keyboard.press('Escape')
  await expect(panel).toBeHidden()
  return cut
}

/** Each menu opened mid-window and at the window's foot shows every option whole. */
export async function expectWhole(page: Page, menus: [string, Locator][]) {
  const cut: Record<string, string[]> = {}
  for (const at of ['center', 'end'] as const) for (const [where, button] of menus) cut[`${where}, ${at}`] = await cutOptions(page, button, at)
  expect(cut).toEqual(Object.fromEntries(Object.keys(cut).map((k) => [k, []])))
}

/**
 * Opens the menu with its button at the window's foot (BAT-193), above
 * anything fixed or sticky drawn over the foot, once its options have come;
 * says what does not hold: an option not whole (as cutOptions), the panel
 * not just above its button, or the button not at the foot (room under it
 * for the panel, so the test proves nothing); then closes it. An option is
 * a button, or a label (a level's radio).
 */
export async function footOptions(page: Page, button: Locator): Promise<string[]> {
  await button.evaluate((e) => {
    e.scrollIntoView({ block: 'end' })
    const r = e.getBoundingClientRect()
    const top = document.elementFromPoint((r.left + r.right) / 2, (r.top + r.bottom) / 2)
    if (top && !e.contains(top)) window.scrollBy(0, r.bottom - top.getBoundingClientRect().top + 4)
  })
  await button.click()
  const panel = page.locator(`[id="${await button.getAttribute('aria-controls')}"]`)
  await expect(panel.locator('button, label').first()).toBeVisible()
  const cut = await panel.evaluate(async (p, b) => {
    // As a person sees it: an open menu follows its button once a frame, before the frame is drawn, so it is measured in a frame and never between two.
    await new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)))
    const out: string[] = []
    const h = document.documentElement.clientHeight
    const w = document.documentElement.clientWidth
    const br = (b as Element).getBoundingClientRect()
    const pr = p.getBoundingClientRect()
    const room = h - 8 - (br.bottom + 6)
    if (room >= pr.height) out.push(`not at the foot: ${Math.round(room)} under the button, at ${Math.round(br.bottom)} of ${h}, for a panel ${Math.round(pr.height)} tall`)
    else if (pr.bottom > br.top || br.top - pr.bottom > 12) out.push(`the panel stands at ${Math.round(pr.top)} to ${Math.round(pr.bottom)}, not just above its button at ${Math.round(br.top)} to ${Math.round(br.bottom)} of ${h}`)
    for (const o of Array.from(p.querySelectorAll('button, label'))) {
      const r = o.getBoundingClientRect()
      const name = o.textContent?.trim().slice(0, 40)
      if (r.top < 0 || r.left < 0 || r.bottom > h || r.right > w) {
        out.push(`${name}: outside the window, ${Math.round(r.top)} to ${Math.round(r.bottom)} of ${h}`)
        continue
      }
      const x = (r.left + r.right) / 2
      const y = (r.top + r.bottom) / 2
      for (const [px, py] of [[x, r.top + 1], [x, r.bottom - 1], [r.left + 1, y], [r.right - 1, y], [x, y]]) {
        const top = document.elementFromPoint(px, py)
        if (!top || !o.contains(top)) {
          out.push(`${name}: at ${Math.round(px)},${Math.round(py)} the window shows ${top ? `${top.tagName.toLowerCase()}.${String(top.className).split(' ')[0]}` : 'nothing'}`)
          break
        }
      }
    }
    return out
  }, await button.elementHandle())
  await page.keyboard.press('Escape')
  await expect(panel).toBeHidden()
  return cut
}

/**
 * Each menu opened at the window's foot opens just above its button, every
 * option whole and inside the window. A menu named in short is one the
 * test's world can't bring to the foot: its options must still show whole,
 * and the room left under it is noted on the test, not failed.
 */
export async function expectAtFoot(page: Page, menus: [string, Locator][], short: string[] = []) {
  const cut: Record<string, string[]> = {}
  for (const [where, button] of menus) {
    cut[where] = (await footOptions(page, button)).filter((c) => {
      if (!short.includes(where) || !c.startsWith('not at the foot')) return true
      test.info().annotations.push({ type: 'short of the foot', description: `${where}: ${c}` })
      return false
    })
  }
  // Soft, so a test's later menus are opened and reported too.
  expect.soft(cut).toEqual(Object.fromEntries(Object.keys(cut).map((k) => [k, []])))
}
