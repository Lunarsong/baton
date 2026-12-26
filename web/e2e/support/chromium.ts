import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { webDir } from './env'

/**
 * The switch that has Chromium hand a page its network answers at once. By
 * default it holds them back after a press or a key until the page's next
 * frame, and Playwright's cut-down Chromium at times draws none for up to a
 * minute: the page stops, with its answers there and unread (BAT-272). Chromium
 * takes the last --disable-features only, so this one repeats Playwright's own,
 * and says so when it cannot read one of them. A spec's own launchOptions
 * replace the config's: one that sets them for the cut-down Chromium names this
 * switch too. A Chromium that knows no such feature passes over it in silence.
 */
export function answersAtOnce(): string {
  const core = readFileSync(join(webDir, 'node_modules/playwright-core/lib/coreBundle.js'), 'utf8')
  const list = core.match(/\bdisabledFeatures = \[\n(.*?)\n\s*\]\.filter\(Boolean\)/s)?.[1] ?? ''
  const lines = list.split('\n').map((l) => l.trim()).filter((l) => !l.startsWith('//'))
  const own = lines.map((l) => l.match(/^"(\w+)",?$/)?.[1])
  if (own.includes(undefined)) throw new Error('Playwright no longer lists the features it switches off as e2e/support/chromium.ts reads them')
  return `--disable-features=${[...own, 'DeferRendererTasksAfterInput'].join(',')}`
}
