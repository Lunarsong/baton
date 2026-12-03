// The workflow editor on a phone (slice 2d plan, sections 6 and 7;
// docs/design/blend/workflow-editor-phone.html): Show above the map; a
// column's Edit <state> opening the state's own view at ?state=, its fields
// stacked, Move down, and the breadcrumb back; problems as notices under the
// map with Go to the first; Required fields as a section per state. With
// BATON_SCREENS set, the phone's own views are captured in each look.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { config } from './support/approve'
import { expect, test } from './support/fixtures'
import { LOOKS, lookName, setLook } from './support/ticket'

const col = (page: Page, key: string) => page.getByTestId('wf-lane').locator(`button[data-key="${key}"]`)

async function openEditor(page: Page, path = '/w/PA/admin/workflow') {
  await page.goto(path)
  await expect(page.getByTestId('wf-lane').locator('button[data-key]').first()).toBeVisible()
}

async function edit(page: Page, key: string) {
  await col(page, key).click()
  await page.getByTestId('wf-edit').click()
  await expect(page.getByTestId('wf-state-view')).toBeVisible()
}

test('the board’s way in on a phone is an icon button named Workflow in the tools’ row, and the title row stays as drawn @phone', async ({ leadPage: page }) => {
  await page.goto('/w/PA/board')
  const tools = page.getByTestId('board-tools')
  const way = tools.getByRole('link', { name: 'Workflow', exact: true })
  await expect(way).toBeVisible()
  await expect(way).toHaveAttribute('title', 'Workflow')
  await expect(way, 'an icon, no words').toHaveText('')
  // One way in, in the search's row; the tools keep two rows, View and
  // Lanes under the search (board-3.html's phone).
  await expect(page.getByRole('link', { name: 'Workflow', exact: true })).toHaveCount(1)
  const row = (await tools.boundingBox())!
  const box = (await way.boundingBox())!
  const search = (await page.getByTestId('board-search').boundingBox())!
  expect(box.width, 'a 44-pixel target').toBeGreaterThanOrEqual(44)
  expect(Math.abs(box.y + box.height / 2 - (search.y + search.height / 2)), 'in the search’s row').toBeLessThan(4)
  expect(row.height, 'the tools in two rows').toBeLessThan(3 * box.height)
  await way.click()
  await expect(page).toHaveURL(/\/w\/PA\/admin\/workflow$/)
})

test('a state edited in its own view, opened from the map, saves its name, limit and place @phone', async ({ leadPage: page, lead }) => {
  const c = (await config(lead.web)).config
  const states: any[] = c.workflow.states
  const key: string = states[1].name
  const name: string = states[1].label || key
  await openEditor(page)
  // Show sits above the map, as the drawn page has it.
  const show = page.getByRole('combobox', { name: 'Show' })
  const above = (await show.boundingBox())!.y < (await page.getByTestId('wf-lane').boundingBox())!.y
  expect(above).toBe(true)
  await expect(page.getByTestId('wf-unchanged')).toContainText('the workflow the board uses now')
  // No table of states on a phone: the map's Edit <state> opens the state's own view.
  await expect(page.getByTestId('wf-states')).toHaveCount(0)
  await col(page, key).click()
  await expect(page.getByTestId('wf-edit')).toHaveText(`Edit ${name}`)
  await page.getByTestId('wf-edit').click()
  await expect(page).toHaveURL(new RegExp(`[?&]state=${key}`))
  const view = page.getByTestId('wf-state-view')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(name)
  await expect(page.getByRole('navigation', { name: /breadcrumb/i }).getByRole('link', { name: 'Workflow' })).toBeVisible()
  await expect(view).toContainText(`2 of ${states.length} in board order`)
  await expect(view.getByText(key, { exact: true }).first()).toBeVisible()
  await view.getByLabel('Display name').fill('Picked up')
  await view.getByLabel('WIP limit').fill('3')
  await view.getByRole('button', { name: 'Move down' }).click()
  await expect(view).toContainText(`3 of ${states.length} in board order`)
  await expect(page.getByTestId('wf-bar')).toBeVisible()
  // Back to the map by the breadcrumb: the column has moved, the draft kept.
  await page.getByRole('navigation', { name: /breadcrumb/i }).getByRole('link', { name: 'Workflow' }).click()
  await expect(page.getByTestId('wf-state-view')).toHaveCount(0)
  await expect(page.getByTestId('wf-lane').locator('button[data-key]').nth(2)).toHaveAttribute('data-key', key)
  await expect(page.getByTestId('wf-bar')).toContainText('nothing stops a save')
  await page.getByTestId('wf-review-open').click()
  // R189's FM-4: the review's bar puts its summary on its own line above the
  // buttons, each of its two lines one line, with Show the changes.
  const sum = page.getByTestId('wf-review-sum')
  const [box, save, back] = await Promise.all([sum.boundingBox(), page.getByTestId('wf-save').boundingBox(), page.getByRole('button', { name: 'Back to editing' }).boundingBox()])
  expect(box && save && back && box.y + box.height <= save.y && box.y + box.height <= back.y).toBeTruthy()
  for (const line of [sum.locator('b'), sum.locator('span').first()]) expect((await line.boundingBox())!.height).toBeLessThanOrEqual(24)
  await page.getByTestId('wf-review').getByRole('heading', { name: /^Changes/ }).evaluate((h) => h.closest('[class*="body"]')?.scrollTo(0, 99999))
  await sum.getByRole('button', { name: 'Show the changes' }).click()
  await expect(page.getByTestId('wf-review').getByRole('heading', { name: /^Changes/ })).toBeInViewport()
  await page.getByTestId('wf-save').click()
  await page.getByTestId('wf-confirm-save').click()
  await expect(page.getByTestId('wf-bar')).toHaveCount(0)
  const after = (await config(lead.web)).config
  expect(after.workflow.states[2].name).toBe(key)
  expect(after.workflow.states[2].label).toBe('Picked up')
  expect(after.columns?.[key]?.wip).toBe(3)
})

test('a problem shows under the map with Go to the first, and Required fields is a section per state @phone', async ({ leadPage: page, lead }) => {
  const c = (await config(lead.web)).config
  const states: any[] = c.workflow.states
  const key: string = c.workflow.initial
  const name: string = states.find((s) => s.name === key)?.label || key
  await openEditor(page)
  await edit(page, key)
  await page.getByLabel(`${name} awaits a human`).check()
  await expect(page.getByTestId('wf-state-view').getByTestId('wf-problem')).toContainText(`${name} waits for a person`)
  await page.getByRole('navigation', { name: /breadcrumb/i }).getByRole('link', { name: 'Workflow' }).click()
  // Under the map, in words; the column in the danger's tone; the bar goes to it.
  const notice = page.getByTestId('wf-problem')
  await expect(notice).toContainText(`Make a move from ${name} to an open state human only, or turn Awaits a human off.`)
  await expect(col(page, key)).toHaveClass(/bad/)
  await expect(page.getByTestId('wf-review-open')).toBeVisible()
  await page.getByTestId('wf-go-first').click()
  await expect(page.locator(`#wf-p-${key}`)).toBeFocused()
  await edit(page, key)
  await page.getByLabel(`${name} awaits a human`).uncheck()
  await page.goBack()
  await expect(page.getByTestId('wf-problem')).toHaveCount(0)
  // Required fields: a section for each state that requires one or has
  // field sets (R208), or is selected; the rest behind one button that
  // names them.
  await page.getByRole('combobox', { name: 'Show' }).selectOption('fields')
  const fields = page.getByTestId('wf-fields')
  const shown = states.filter((s) => s.required_fields?.length || s.required_one_of?.length || s.name === key)
  await expect(fields.locator('section')).toHaveCount(shown.length)
  if (shown.length < states.length) {
    await expect(page.getByTestId('wf-fields-more')).toContainText('none:')
    // The button wraps inside the 390 width; unwrapped, it ran off the page and could not be pressed.
    const more = (await page.getByTestId('wf-fields-more').boundingBox())!
    expect(more.x + more.width).toBeLessThanOrEqual(page.viewportSize()!.width)
    await page.getByTestId('wf-fields-more').click()
    await expect(fields.locator('section')).toHaveCount(states.length)
  }
  await expect(fields.getByRole('region', { name })).toBeVisible()
  await expect(page.locator('table')).toHaveCount(0)
})

const out = process.env.BATON_SCREENS
for (const look of LOOKS) {
  const theme = lookName(look)
  test(`phone editor screens, ${theme} @phone`, async ({ leadPage: page, lead }, info) => {
    test.skip(!out, 'captures run with BATON_SCREENS')
    test.setTimeout(120_000)
    const dir = join(out!, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    const shot = async (file: string) => {
      await page.waitForTimeout(200)
      await page.screenshot({ path: join(dir, `${file}.png`), fullPage: true })
    }
    const c = (await config(lead.web)).config
    const key: string = c.workflow.initial
    const name: string = c.workflow.states.find((s: any) => s.name === key)?.label || key
    await setLook(lead, look, { page, path: '/w/PA/admin/workflow' })
    await expect(page.getByTestId('wf-unchanged')).toBeVisible()
    await shot('10-phone-unchanged')
    await edit(page, c.workflow.states[1].name)
    await shot('11-phone-state')
    await page.goBack()
    await edit(page, key)
    await page.getByLabel(`${name} awaits a human`).check()
    await page.goBack()
    await expect(page.getByTestId('wf-problem')).toBeVisible()
    await shot('12-phone-problems')
    await page.getByRole('combobox', { name: 'Show' }).selectOption('fields')
    await shot('13-phone-fields')
  })
}
