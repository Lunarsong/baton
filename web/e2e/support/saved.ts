// The document's meta line as each viewport says it: "Version 2, saved by
// lead just now" at 1280 (doc.html), "lead · version 2 · just now" on a phone,
// one line (design-docs-phone.html).
import type { Page } from '@playwright/test'

export function savedAs(page: Page, version: number, by = 'lead'): RegExp {
  const phone = (page.viewportSize()?.width ?? 1280) < 700
  return phone ? new RegExp(`^${by} · version ${version} · \\S`) : new RegExp(`^Version ${version}, saved by ${by} \\S`)
}
