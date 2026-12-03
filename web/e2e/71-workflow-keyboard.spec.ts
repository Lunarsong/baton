// The workflow editor by keyboard and to a screen reader (slice 2d plan,
// sections 6 and 7): a state reordered with Alt+arrows in the table and on
// the map, and announced; a move allowed from the moves table with Space;
// focus back on the opener after each dialog; and axe finding nothing on
// each tab and in an open dialog, on a desktop and a phone.
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { config } from './support/approve'
import { expect, test } from './support/fixtures'

const lane = (page: Page) => page.getByTestId('wf-lane').locator('button[data-key]')

async function openEditor(page: Page) {
  await page.goto('/w/PA/admin/workflow')
  await expect(lane(page).first()).toBeVisible()
}

async function axe(page: Page, where: string) {
  const r = await new AxeBuilder({ page }).include('#main').analyze()
  expect(
    r.violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join(', ')}`),
    where,
  ).toEqual([])
}

test('Alt+arrows reorder a state in the table and on the map, and say where it went @desktop', async ({ leadPage: page, lead }) => {
  const states: any[] = (await config(lead.web)).config.workflow.states
  const key: string = states[1].name
  const name: string = states[1].label || key
  await openEditor(page)
  const rows = page.getByTestId('wf-states').locator('tbody tr[data-key]')
  await page.getByLabel(`Display name of ${key}`).focus()
  await page.keyboard.press('Alt+ArrowDown')
  await expect(rows.nth(2)).toHaveAttribute('data-key', key)
  await expect(page.getByText(new RegExp(`${name}.*3 of ${states.length}`)).first()).toBeAttached()
  await page.keyboard.press('Alt+ArrowUp')
  await expect(rows.nth(1)).toHaveAttribute('data-key', key)
  // On the map, a column moves right and left with Alt+→ and Alt+←.
  await lane(page).nth(1).focus()
  await page.keyboard.press('Alt+ArrowRight')
  await expect(lane(page).nth(2)).toHaveAttribute('data-key', key)
  await expect(lane(page).nth(2)).toBeFocused()
  await page.keyboard.press('Alt+ArrowLeft')
  await expect(lane(page).nth(1)).toHaveAttribute('data-key', key)
})

test('a move allowed from the moves table with Space opens its rules, and focus comes back to it @desktop', async ({ leadPage: page }) => {
  await openEditor(page)
  await page.getByRole('tab', { name: 'States and columns' }).focus()
  await page.keyboard.press('ArrowRight')
  await expect(page.getByRole('tab', { name: 'Moves' })).toHaveAttribute('aria-selected', 'true')
  const box = page.getByTestId('wf-moves').getByRole('checkbox', { checked: false }).first()
  const words = (await box.getAttribute('aria-label'))!
  await box.focus()
  await page.keyboard.press('Space')
  await expect(page.getByTestId('wf-rules')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByTestId('wf-rules')).toHaveCount(0)
  await expect(page.getByRole('checkbox', { name: words })).toBeChecked()
  await expect(page.getByRole('checkbox', { name: words })).toBeFocused()
})

test('focus comes back to the opener after the add, remove and review dialogs', async ({ leadPage: page }, info) => {
  const phone = info.project.name.includes('phone')
  await openEditor(page)
  await lane(page).nth(1).click()
  const add = page.getByTestId('wf-add')
  await add.focus()
  await page.keyboard.press('Enter')
  await expect(page.getByTestId('wf-add-dialog')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(add).toBeFocused()
  if (phone) await page.getByTestId('wf-edit').click()
  const remove = page.getByTestId('wf-remove')
  await remove.focus()
  await page.keyboard.press('Enter')
  await expect(page.getByTestId('wf-remove-dialog')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(remove).toBeFocused()
  // A change, then the review sheet.
  if (phone) await page.getByLabel('Display name').fill('Renamed')
  else await page.getByTestId('wf-states').getByRole('textbox').nth(1).fill('Renamed')
  const review = page.getByTestId('wf-review-open')
  await expect(page.getByTestId('wf-bar')).toContainText('nothing stops a save')
  await expect(review).toBeEnabled()
  await review.focus()
  await page.keyboard.press('Enter')
  await expect(page.getByTestId('wf-review')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(review).toBeFocused()
})

test('axe finds nothing on each tab and in an open dialog', async ({ leadPage: page }, info) => {
  const phone = info.project.name.includes('phone')
  await openEditor(page)
  for (const [id, tab] of [
    ['states', 'States and columns'],
    ['moves', 'Moves'],
    ['fields', 'Required fields'],
    ['authority', 'Authority'],
  ]) {
    if (phone) await page.getByRole('combobox', { name: 'Show' }).selectOption(id)
    else await page.getByRole('tab', { name: tab }).click()
    await expect(page.getByRole('tabpanel', { name: tab }).or(page.getByTestId('wf-lane'))).not.toHaveCount(0)
    await axe(page, tab)
  }
  await lane(page).nth(1).click()
  if (phone) {
    await page.getByTestId('wf-edit').click()
    await axe(page, 'the state’s own view')
  }
  await page.getByTestId('wf-remove').click()
  await expect(page.getByTestId('wf-remove-dialog')).toBeVisible()
  const r = await new AxeBuilder({ page }).include('[data-testid="wf-remove-dialog"]').analyze()
  expect(r.violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join(', ')}`)).toEqual([])
})
