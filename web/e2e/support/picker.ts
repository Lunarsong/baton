// The grouped picker (BAT-226), as a spec drives it: open the field, find
// each value through the search box, press its row, and close the panel
// (one value closes it by itself; chips close with Esc, or the sheet's
// Done on a phone).
import type { Locator } from '@playwright/test'
import { expect } from './fixtures'

/** The picker's open panel, after its button is pressed. */
export async function openPicker(picker: Locator): Promise<Locator> {
  await picker.getByTestId('picker-open').click()
  const panel = picker.getByTestId('picker-panel')
  await expect(panel).toBeVisible()
  return panel
}

/**
 * Picks each value (a handle, `role:<label>` or an extra row's value) in
 * picker, typing search words first when given, and closes it.
 */
export async function pickIn(picker: Locator, values: string | string[], search?: string) {
  const panel = await openPicker(picker)
  const list = Array.isArray(values) ? values : [values]
  for (const v of list) {
    if (search !== undefined) await panel.getByRole('combobox').fill(search)
    await panel.locator(`[role="option"][data-value="${v}"]`).click()
  }
  if (await panel.isVisible()) {
    if (await panel.getByTestId('picker-done').isVisible()) await panel.getByTestId('picker-done').click()
    else await panel.getByRole('combobox').press('Escape')
  }
  await expect(panel).toHaveCount(0)
}

/** The values a chip picker holds, in order. */
export async function chipValues(picker: Locator): Promise<string[]> {
  return picker.getByTestId('picker-chip').evaluateAll((cs) => cs.map((c) => c.getAttribute('data-value') ?? ''))
}
