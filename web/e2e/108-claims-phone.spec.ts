// Claims on a phone (plan section 6; board-3.html): the Agents strip is one
// line, "1 agent · 1 claim", a 44-pixel target that opens the agents as a
// dialog; a held card says so in its held chip, with the lease.
import { agentOn } from './support/api'
import { heldTicket, oneHeld } from './support/claims'
import { boardReady, expect, test } from './support/fixtures'
import { openTicket } from './support/ticket'

test('@phone the Agents strip is one line opening a dialog, and the card shows its held chip', async ({ leadPage: page, lead }) => {
  const { held } = await oneHeld(lead.web)
  await page.goto('/w/PA/board')
  await boardReady(page)
  const one = page.getByTestId('agents-one')
  await expect(one).toHaveText(/1 agent · 1 claim/)
  expect((await one.boundingBox())!.height).toBeGreaterThanOrEqual(44)
  await one.click()
  const dialog = page.getByTestId('agents-dialog')
  await expect(dialog.getByTestId('agent-chip')).toContainText('impl-1')
  await page.keyboard.press('Escape')
  await page.getByRole('tab', { name: /in-progress/ }).click()
  const card = page.locator(`[data-testid="card"][data-key="${held}"]`)
  await expect(card.getByTestId('card-held')).toHaveText(/^held · \d+ min$/)
  await expect(card.getByTestId('card-held')).toHaveAccessibleName(/^Held by impl-1 on box-b, lead’s agent; lease \d+ min left$/)
  await expect(card.getByTestId('card-holder')).toHaveCount(0)
})

// The ticket's claim line on a phone (ticket-3.html at 390): its actions take
// a row of their own across the line, inside the screen; Take over is
// confirmed in its dialog, forced while the holder renews; the composer's
// after-row offers Release and Park as on a desktop.
test('@phone the claim line puts its actions in a row across it, and Take over and the after-row work', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-b', 'implementer')
  const t = await heldTicket(lead.web, impl, 'Keep the receipt’s total on one line')
  await openTicket(page, t)
  const line = page.getByTestId('hold-line')
  await expect(line.getByTestId('hold-holder')).toContainText('impl-1 lead’s agent · box-b')
  const box = (await line.boundingBox())!
  const take = (await line.getByTestId('hold-takeover').boundingBox())!
  const brk = (await line.getByTestId('hold-break').boundingBox())!
  // One row, under the holder, sharing the line's width and inside the screen.
  expect(Math.abs(take.y - brk.y)).toBeLessThan(2)
  expect(take.y).toBeGreaterThan((await line.getByTestId('hold-holder').boundingBox())!.y)
  expect(brk.x + brk.width).toBeLessThanOrEqual(box.x + box.width + 1)
  // The two share the row in equal halves, as drawn.
  expect(Math.abs(take.width - brk.width)).toBeLessThan(3)
  expect(take.width + brk.width).toBeGreaterThan(box.width * 0.8)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)

  await line.getByTestId('hold-takeover').click()
  const d = page.getByTestId('claim-dialog-takeover')
  await expect(d.getByTestId('claim-forced')).toBeVisible()
  await d.getByLabel('Reason').fill('impl-1 is stuck on the old branch.')
  await d.getByTestId('claim-dialog-go').click()
  await expect(d).toBeHidden()
  await expect(line.getByTestId('hold-holder')).toContainText('You hold it')

  const card = page.getByTestId('composer-inline')
  await card.getByLabel('Type').selectOption('handoff')
  const after = card.getByTestId('handoff-after')
  await expect(after.getByRole('radio', { name: 'Release' })).toBeChecked()
  await expect(after.getByRole('radio', { name: 'Park' })).toBeDisabled()
  await expect(card.getByTestId('composer-add')).toHaveText('Hand off and release')
  await card.getByLabel('Stopped at').fill('The total is on one line at 390.')
  await card.getByTestId('composer-add').click()
  // The release moves it back to Ready (BAT-D50 B), where nobody holding it shows no line.
  await expect(line).toHaveCount(0)
})
