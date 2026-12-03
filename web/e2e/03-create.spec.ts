// Playwright test 3 (plan section 9): create a ticket by form and with c.
import { boardReady, card, expect, test } from './support/fixtures'

test('creates a ticket by the form and with c @webkit', async ({ leadPage: page, lead }) => {
  await page.goto('/w/PA/board')
  await boardReady(page)

  // By the form, from the board's New ticket, a link to the form (board.html).
  await page.getByTestId('board-toolbar').getByRole('link', { name: 'New ticket' }).click()
  await expect(page).toHaveURL(/\/w\/PA\/new$/)
  // Submitting with no title is caught before sending.
  await page.getByRole('button', { name: 'Create ticket' }).click()
  await expect(page.getByText('Required.')).toBeVisible()
  await page.getByLabel('Title').fill('Checkout flow: the total ignores the gift card')
  await page.getByLabel('Type').selectOption('bug')
  await page.getByLabel('Priority').selectOption('high')
  await page.getByRole('checkbox', { name: 'checkout' }).check()
  await page.getByRole('button', { name: 'Create ticket' }).click()

  await expect(page).toHaveURL(/\/t\/PA-7$/)
  // The heading is the title alone; the key ends the crumbs (ticket.html).
  await expect(page.getByRole('heading', { level: 1, name: 'Checkout flow: the total ignores the gift card' })).toBeVisible()
  await expect(page.getByTestId('ticket-crumbs').locator('[aria-current="page"]')).toHaveText('PA-7')
  await expect(page.getByTestId('ticket-state')).toContainText('backlog')
  await expect(page.getByTestId('ticket-labels')).toContainText('checkout')
  // Details names who as ticket.html's Details do, the full identity line in its title
  // (the owner's report F3).
  await expect(page.getByTestId('last-change')).toContainText('by lead')
  await expect(page.getByTestId('last-change')).toHaveAttribute('title', /lead \(human, web\)/)

  // The server holds what the form sent.
  const t = (await lead.web.call('GET', '/v1/tickets/PA-7')).body.ticket
  expect(t).toMatchObject({ title: 'Checkout flow: the total ignores the gift card', type: 'bug', priority: 'high', labels: ['checkout'], state: 'backlog' })

  // With c, from the board: the form opens with the title focused.
  await page.goto('/w/PA/board')
  await boardReady(page)
  await expect(card(page, 'PA-7')).toBeVisible()
  await page.keyboard.press('c')
  await expect(page).toHaveURL(/\/w\/PA\/new$/)
  await expect(page.getByLabel('Title')).toBeFocused()
  // Typing c in the title is text, not a shortcut.
  await page.keyboard.type('Docs: describe the checkout flow')
  await expect(page.getByLabel('Title')).toHaveValue('Docs: describe the checkout flow')
  await page.keyboard.press('Enter')

  await expect(page).toHaveURL(/\/t\/PA-8$/)
  await page.goto('/w/PA/board')
  await expect(card(page, 'PA-8')).toBeVisible()
  await expect(card(page, 'PA-8')).toContainText('Docs: describe the checkout flow')
  await expect(page.locator('[data-testid="column"][data-state="backlog"] [data-testid="card"]')).toHaveCount(4)
})
