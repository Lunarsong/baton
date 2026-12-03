// Pictures for a batch's record. HF20_SHOTS names a folder; HF20_PHASE
// (before or after, after by default) ends each picture's name, and after
// the change the design page's first mock-up is shot beside it.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { repoDir } from './env'

const shots = process.env.HF20_SHOTS
const phase = process.env.HF20_PHASE ?? 'after'

/**
 * The window as it stands, as `<name>-<phase>.png`; after, `design`'s first
 * mock-up as `<name>-design.png`, or the first element `part` finds in it.
 */
export async function shot(page: Page, name: string, design?: string, part = 'section.mock-view .screen-frame') {
  if (!shots) return
  mkdirSync(shots, { recursive: true })
  await page.evaluate(() => document.fonts.ready)
  await page.screenshot({ path: join(shots, `${name}-${phase}.png`), animations: 'disabled' })
  // The design page opens in a page of its own, outside the test's origin checks (it loads its fonts from off the origin).
  if (design && phase === 'after') {
    // Slate light, as the app's pictures; the app frame of the page's first mock-up, without its caption.
    const d = await page.context().browser()!.newPage({ viewport: page.viewportSize()!, colorScheme: 'light' })
    await d.goto(`file://${repoDir}docs/design/blend/${design}?p=c&t=light`)
    await d.evaluate(() => document.fonts.ready)
    await d.locator(part).first().screenshot({ path: join(shots, `${name}-design.png`), animations: 'disabled' })
    await d.close()
  }
}
