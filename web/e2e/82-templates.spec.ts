// Playwright test 82 (slice 4 plan, sections 2, 6 and 7; F7, R87;
// templates.md): the templates pages. The list holds Baton's six seeds,
// newest change first, each with its last change; Bug
// report shows its fields, its checklist's items with their done-when, and
// its sections; the editor orders sections with the kit's Reorder (Move up,
// announced), shows what changes in the kit's Diff, and Save version makes
// the next version, active; the versions list Diff and Activate. New ticket
// takes the template above Title: its sections into the description, its
// items listed with their done-when; a create missing a required field is
// refused, naming it; the ticket made from it starts with its items.
import AxeBuilder from '@axe-core/playwright'
import { want } from './support/api'
import { expect, test } from './support/fixtures'

test('the list, a template, the editor with Reorder and Diff, and versions @desktop', async ({ leadPage: page }) => {
  await page.goto('/w/PA/templates')
  const rows = page.getByTestId('template-row')
  await expect(rows).toHaveCount(6)
  await expect(page.locator('[data-testid="template-row"][data-key="bug-report"]')).toContainText('v0 · built in')
  await page.getByRole('link', { name: 'Bug report' }).click()
  await expect(page.getByTestId('template-facts')).toContainText('a ticket of type bug')
  await expect(page.getByTestId('template-items')).toContainText('Done when A failing test or a recorded run shows it')
  await expect(page.getByTestId('template-sections')).toContainText('## Steps to reproduce')
  expect((await new AxeBuilder({ page }).include('[data-testid="template-page"]').analyze()).violations).toEqual([])

  await page.getByTestId('template-edit').click()
  const sections = page.getByTestId('template-edit-section')
  await expect(sections).toHaveCount(3)
  // Reorder: Actual up above Expected, announced.
  await sections.nth(2).getByRole('button', { name: 'Move Actual up' }).click()
  await expect(page.getByTestId('reorder-live')).toHaveText('Actual, 2 of 3')
  await expect(sections.nth(1).getByLabel('Heading')).toHaveValue('Actual')
  await expect(sections.nth(0).getByRole('button', { name: 'Move Steps to reproduce up' })).toBeDisabled()
  // The environment field made required: What changes says so.
  await page.getByTestId('template-edit-field').first().getByLabel('Required').check()
  await expect(page.getByTestId('template-draft-diff')).toContainText('required')
  await page.getByTestId('template-save').click()
  await expect(page).toHaveURL(/\/w\/PA\/templates\/bug-report$/)
  await expect(page.getByTestId('template-facts')).toContainText('v1, active')
  const versions = page.getByTestId('template-version')
  await expect(versions).toHaveCount(2)
  await page.locator('[data-testid="template-version"][data-version="0"]').getByTestId('template-diff').click()
  await expect(page.getByTestId('template-version-diff')).toContainText('environment')
  await page.keyboard.press('Escape')

  // The list, newest change first: the template just changed, its last
  // change who and when; a seed nobody has changed "Built in"; and every
  // cell of a row in that row (templates.md).
  await page.goto('/w/PA/templates')
  await expect(rows.first()).toHaveAttribute('data-key', 'bug-report')
  await expect(rows.first().getByTestId('template-changed')).toContainText(/^lead · /)
  await expect(rows.nth(1).getByTestId('template-changed')).toHaveText('Built in')
  const row = (await rows.first().boundingBox())!
  for (const cell of await rows.first().locator('td').all()) {
    const b = (await cell.boundingBox())!
    expect(Math.abs(b.y - row.y), 'a cell’s top').toBeLessThanOrEqual(1)
    expect(Math.abs(b.height - row.height), 'a cell’s height').toBeLessThanOrEqual(1)
  }
})

test('New ticket from a template: its sections, its items, a required field refused, then made @desktop', async ({ leadPage: page, lead }) => {
  await page.goto('/w/PA/new')
  await page.getByTestId('new-template').selectOption('measurement')
  await page.getByLabel('Title').fill('Checkout time on a phone')
  await page.getByRole('button', { name: 'Create ticket' }).click()
  // The template's required fields join the form and are refused empty.
  await expect(page.getByLabel('Metric')).toBeVisible()
  await expect(page.getByLabel('Pass rule')).toBeVisible()
  await expect(page.getByText('Required.')).toHaveCount(2)

  await page.goto('/w/PA/new?template=bug-report')
  await expect(page.getByTestId('new-template-items')).toContainText('Reproduce the bug')
  await expect(page.getByTestId('new-template-items')).toContainText('Done when The failing test passes and no other test fails')
  await expect(page.getByLabel(/Description/)).toHaveValue(/^## Steps to reproduce\n\n## Expected\n\n## Actual\n\n$/)
  await page.getByLabel('Title').fill('Totals wrong with two codes')
  await page.getByLabel(/Description/).fill('## Steps to reproduce\n\n1. Add a discount code\n2. Add a gift card\n\n## Expected\n\nThe discount first.\n\n## Actual\n\nThe gift card first.\n')
  await page.getByRole('button', { name: 'Create ticket' }).click()
  await expect(page).toHaveURL(/\/t\/PA-\d+$/)
  const key = page.url().split('/t/')[1]
  const items = want(await lead.web.call('GET', `/v1/tickets/${key}/items`), 200, 'item.list').items
  expect(items.map((i: { text: string; done_when?: string }) => [i.text, i.done_when])).toEqual([
    ['Reproduce the bug', 'A failing test or a recorded run shows it'],
    ['Fix it and verify the fix', 'The failing test passes and no other test fails'],
  ])
})
