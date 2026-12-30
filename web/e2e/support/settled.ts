// A control that has just changed eases into its colours (the kit's
// transitions, 120 ms): Save turning into Discard, or a button that a typed
// field makes ready. Colours read meanwhile are neither the ones before nor
// the ones after, so a check of contrast reads them once they have settled.
import type { Page } from '@playwright/test'

/** Waits until no transition runs on the page. */
export async function settled(page: Page): Promise<void> {
  await page.waitForFunction(() => document.getAnimations().every((a) => !(a instanceof CSSTransition) || a.playState !== 'running'))
}
