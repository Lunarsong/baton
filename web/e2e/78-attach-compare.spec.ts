// Playwright test 78 (slice 4 plan, sections 6 and 7; AD-10; C5): Compare
// sets any two of a ticket's pictures side by side, each side's menu picking
// another; the slider's divider is a slider control that arrow keys move;
// the ground is light, dark or checkered; nothing in it answers or moves,
// and it has one close.
import AxeBuilder from '@axe-core/playwright'
import { expect, test } from './support/fixtures'
import { attach, ready } from './support/pictures'
import { newTicket, openTicket } from './support/ticket'

test('Compare sets two pictures side by side and with a slider @desktop', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'Compare', { goal: 'Before and after.' })
  const before = await attach(lead.web, ticket, 'receipt-before.png')
  const after = await attach(lead.web, ticket, 'receipt-after.png')
  const third = await attach(lead.web, ticket, 'a-desktop.png')
  for (const id of [before, after, third]) await ready(lead.web, ticket, id)
  await openTicket(page, ticket)
  // The viewer on the newest, then Compare: it on the right, the one before it on the left.
  await page.getByTestId('gallery').locator(`button[data-picture="${after}"]`).click()
  await page.getByTestId('viewer-compare').click()
  const cmp = page.getByTestId('image-compare')
  await expect(cmp.getByRole('heading', { name: 'Compare two pictures' })).toBeVisible()
  // Each at its content's address (v, R212 item 5).
  const file = (id: string) => new RegExp(`^/v1/tickets/${ticket}/attachments/${id}/content\\?v=[0-9a-f]{12}$`)
  await expect(cmp.getByTestId('compare-left').locator('img')).toHaveAttribute('src', file(third))
  await expect(cmp.getByTestId('compare-right').locator('img')).toHaveAttribute('src', file(after))
  // Each side's menu picks any of the ticket's pictures.
  await cmp.getByTestId('compare-left').getByRole('combobox').selectOption({ label: 'receipt-before.png' })
  await expect(cmp.getByTestId('compare-left').locator('img')).toHaveAttribute('src', file(before))
  expect((await new AxeBuilder({ page }).include('[data-testid="image-compare"]').analyze()).violations).toEqual([])

  await cmp.getByRole('radio', { name: 'Slider' }).click()
  const slider = cmp.getByRole('slider')
  await expect(slider).toHaveAttribute('aria-valuenow', '50')
  await slider.focus()
  await page.keyboard.press('ArrowLeft')
  await expect(slider).toHaveAttribute('aria-valuenow', '48')
  await page.keyboard.press('Shift+ArrowRight')
  await expect(slider).toHaveAttribute('aria-valuenow', '58')
  await cmp.getByRole('radio', { name: 'Checkered' }).click()
  await expect(cmp.getByRole('radio', { name: 'Checkered' })).toHaveAttribute('aria-checked', 'true')
  await expect(cmp.getByRole('button', { name: /^(Choose|Send|Move)/ })).toHaveCount(0)
  await page.keyboard.press('Escape')
  await expect(cmp).toHaveCount(0)
})
