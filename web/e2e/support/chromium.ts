import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { webDir } from './env'

/**
 * The switch that has Chromium hand a page its network answers at once. By
 * default it holds them back after a press or a key until the page's next
 * frame, and Playwright's cut-down Chromium at times draws none for up to a
 * minute: the page stops, with its answers there and unread (BAT-272). Chromium
 * takes the last --disable-features only, so this one repeats Playwright's own.
 */
export function answersAtOnce(): string {
  const core = readFileSync(join(webDir, 'node_modules/playwright-core/lib/coreBundle.js'), 'utf8')
  const list = core.match(/\bdisabledFeatures = \[([^\]]*)\]/)?.[1] ?? ''
  const own = [...list.matchAll(/^\s*"(\w+)"/gm)].map((m) => m[1])
  if (!own.includes('Translate')) throw new Error('Playwright no longer lists the features it switches off where e2e/support/chromium.ts reads them')
  return `--disable-features=${[...own, 'DeferRendererTasksAfterInput'].join(',')}`
}
