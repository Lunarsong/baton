// Playwright spec 249-picker-assignees (BAT-226, ruling R476): the
// grouped picker at Edit details' Assignees and the board's Assign dialog.
// The field shows the assignees as chips; its button opens a search box
// over Agents and People (roles are not assignees, and Automatic is New
// ticket's), each A to Z by handle, an agent with its role and a person
// with name and handle. Search spans both groups and Enter takes the first
// match; Esc closes the picker and leaves the dialog open. A popover at
// 1280 that the dialog's body never clips; a full-screen sheet with Done
// at 390. Graphite dark and light, axe on each open picker.
//
// P1_SHOTS names a folder for the pictures beside the design's
// assign-picker-1280 and -390 (p1-…), dark.
import AxeBuilder from '@axe-core/playwright'
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Locator, Page } from '@playwright/test'
import { want, type WebClient } from './support/api'
import { assignWorld } from './support/assign'
import { expect, test } from './support/fixtures'
import { setLook, type Theme } from './support/ticket'

const shots = process.env.P1_SHOTS
const onPhone = () => test.info().project.name === 'phone'

async function shot(page: Page, name: string) {
  if (!shots) return
  mkdirSync(shots, { recursive: true })
  await page.evaluate(() => document.fonts.ready)
  const at = `${test.info().project.name}-${page.viewportSize()!.width}`
  await page.screenshot({ path: join(shots, `p1-${name}-${at}.png`), animations: 'disabled' })
}

async function axe(page: Page, where: string) {
  expect((await new AxeBuilder({ page }).include(where).analyze()).violations).toEqual([])
}

async function ticket(lead: WebClient, title: string, assignees: string[]): Promise<string> {
  return want(await lead.call('POST', '/v1/workspaces/PA/tickets', { title, type: 'task', assignees }), 201, 'ticket.create').ticket.key
}

const options = (picker: Locator) => picker.locator('[role="option"]')

/** The open picker: a popover whose rows the window shows whole, or a sheet over the whole window. */
async function openPicker(page: Page, picker: Locator): Promise<Locator> {
  await picker.getByTestId('picker-open').click()
  const panel = picker.getByTestId('picker-panel')
  await expect(panel).toBeVisible()
  await expect(picker.getByRole('combobox')).toBeFocused()
  const box = (await panel.boundingBox())!
  const view = page.viewportSize()!
  if (onPhone()) {
    await expect(panel).toHaveAttribute('data-sheet', 'true')
    expect([box.x, box.y, box.width, box.height]).toEqual([0, 0, view.width, view.height])
  } else {
    await expect(panel).not.toHaveAttribute('data-sheet', /.*/)
    expect(box.y + box.height).toBeLessThanOrEqual(view.height)
    // The last row is hit by a press, not clipped by the dialog's body.
    const last = options(picker).last()
    await last.scrollIntoViewIfNeeded()
    await last.click({ trial: true })
  }
  return panel
}

/** Agents then People, each A to Z by handle; no Roles and no Automatic here. */
async function groupsInOrder(picker: Locator) {
  const heads = await picker.locator('[role="group"]').evaluateAll((gs) => gs.map((g) => document.getElementById(g.getAttribute('aria-labelledby')!)!.textContent!.split(' · ')[0]))
  expect(heads).toEqual(['Agents', 'People'])
  const agents = await picker.locator('[role="group"]').nth(0).locator('[role="option"]').evaluateAll((os) => os.map((o) => o.getAttribute('data-value')!))
  const people = await picker.locator('[role="group"]').nth(1).locator('[role="option"]').evaluateAll((os) => os.map((o) => o.getAttribute('data-value')!))
  expect(agents).toEqual([...agents].sort())
  expect(people).toEqual([...people].sort())
  expect(agents).toEqual(expect.arrayContaining(['impl-1', 'impl-2', 'plan-1', 'rev-1']))
  expect(people).toEqual(expect.arrayContaining(['lead', 'sam']))
  await expect(picker.locator('[role="option"][data-value^="role:"]')).toHaveCount(0)
  await expect(picker.locator('[role="option"][data-value="@automatic"]')).toHaveCount(0)
  await expect(picker.locator('[role="option"][data-value="impl-2"]')).toContainText('implementer')
}

test('Edit details: Assignees is the grouped picker, chips for the assignees, search over Agents and People, Enter and Esc; dark and light, axe on it @webkit', async ({ leadPage: page, lead }) => {
  await assignWorld(lead.web)
  const key = await ticket(lead.web, 'Gift card balance rounds the refund', ['impl-2'])

  for (const theme of ['dark', 'light'] as Theme[]) {
    await setLook(lead, { palette: 'graphite', theme }, { page, path: `/t/${key}` })
    await page.getByTestId('edit-ticket').click()
    const form = page.getByTestId('edit-form')
    const picker = form.getByTestId('assignees-picker')
    await expect(picker.locator('[data-testid="picker-chip"][data-value="impl-2"]')).toBeVisible()
    await openPicker(page, picker)
    await groupsInOrder(picker)
    await expect(picker.locator('[role="option"][data-value="impl-2"]')).toHaveAttribute('aria-selected', 'true')
    await axe(page, '[data-testid="edit-form"]')
    if (theme === 'dark') await shot(page, 'edit')
    // Esc closes the picker alone: the dialog stays, focus on the picker's button.
    await page.keyboard.press('Escape')
    await expect(picker.getByTestId('picker-panel')).toHaveCount(0)
    await expect(form).toBeVisible()
    await expect(picker.getByTestId('picker-open')).toBeFocused()
    await form.getByRole('button', { name: 'Cancel' }).click()
    await expect(form).toBeHidden()
  }

  await page.getByTestId('edit-ticket').click()
  const form = page.getByTestId('edit-form')
  const picker = form.getByTestId('assignees-picker')
  await openPicker(page, picker)
  // Tab leaves the popover, closing it, the dialog staying; the sheet holds Tab between its search box and Done.
  if (onPhone()) {
    await page.keyboard.press('Tab')
    await expect(picker.getByTestId('picker-done')).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(picker.getByRole('combobox')).toBeFocused()
  } else {
    await page.keyboard.press('Tab')
    await expect(picker.getByTestId('picker-panel')).toHaveCount(0)
    await expect(form).toBeVisible()
    await openPicker(page, picker)
  }
  // Search spans both groups; a group with no match hides; Enter takes the first match.
  await page.keyboard.type('rev')
  await expect(options(picker)).toHaveCount(1)
  await expect(picker.locator('[role="group"]')).toHaveCount(1)
  await page.keyboard.press('Enter')
  await expect(picker.locator('[data-testid="picker-chip"][data-value="rev-1"]')).toBeVisible()
  await expect(form).toBeVisible()
  // The arrow keys cross from Agents into People.
  await picker.getByRole('combobox').fill('')
  const agents = await picker.locator('[role="group"]').nth(0).locator('[role="option"]').count()
  const firstPerson = (await picker.locator('[role="group"]').nth(1).locator('[role="option"]').first().getAttribute('data-value'))!
  for (let i = 0; i < agents; i++) await page.keyboard.press('ArrowDown')
  const active = await picker.getByRole('combobox').getAttribute('aria-activedescendant')
  await expect(page.locator(`[id="${active}"]`)).toHaveAttribute('data-value', firstPerson)
  await page.keyboard.press('Enter')
  if (onPhone()) await picker.getByTestId('picker-done').click()
  else await page.keyboard.press('Escape')
  await expect(picker.getByTestId('picker-panel')).toHaveCount(0)
  await picker.getByRole('button', { name: 'Remove impl-2' }).click()
  await expect(picker.locator('[data-testid="picker-chip"]')).toHaveCount(2)
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(form).toBeHidden()
  expect(want(await lead.web.call('GET', `/v1/tickets/${key}`), 200, 'ticket.get').ticket.assignees).toEqual([firstPerson, 'rev-1'].sort())
})

test('the board’s Assign dialog: the same picker, a popover at 1280 and a sheet with Done at 390; Esc leaves the dialog open; dark and light, axe on it @webkit', async ({ leadPage: page, lead }) => {
  await assignWorld(lead.web)
  const key = await ticket(lead.web, 'Refund receipt shows the old gift card balance', [])

  for (const theme of ['dark', 'light'] as Theme[]) {
    await setLook(lead, { palette: 'graphite', theme }, { page, path: `/w/PA/board?peek=${key}` })
    await page.getByTestId('ticket-peek').getByTestId('peek-assign').click()
    const assign = page.getByTestId('assign-form')
    const picker = assign.getByTestId('assignees-picker')
    await expect(picker.getByTestId('picker-open')).toContainText('None')
    await openPicker(page, picker)
    await groupsInOrder(picker)
    await axe(page, '[data-testid="assign-form"]')
    if (theme === 'dark') await shot(page, 'assign')
    // No match says so, outside the list.
    await page.keyboard.type('nobody here')
    await expect(picker.getByTestId('picker-none')).toContainText('nobody here')
    await axe(page, '[data-testid="assign-form"]')
    await page.keyboard.press('Escape')
    await expect(picker.getByTestId('picker-panel')).toHaveCount(0)
    await expect(assign).toBeVisible()
    await assign.getByRole('button', { name: 'Cancel' }).click()
    await expect(assign).toBeHidden()
  }

  await page.getByTestId('ticket-peek').getByTestId('peek-assign').click()
  const assign = page.getByTestId('assign-form')
  const picker = assign.getByTestId('assignees-picker')
  await openPicker(page, picker)
  await picker.locator('[role="option"][data-value="impl-2"]').click()
  await picker.locator('[role="option"][data-value="sam"]').click()
  await expect(picker.locator('[role="option"][data-value="sam"]')).toHaveAttribute('aria-selected', 'true')
  if (onPhone()) await picker.getByTestId('picker-done').click()
  else await page.keyboard.press('Escape')
  await expect(picker.locator('[data-testid="picker-chip"]')).toHaveCount(2)
  await assign.getByTestId('assign-save').click()
  await expect(assign).toBeHidden()
  expect(want(await lead.web.call('GET', `/v1/tickets/${key}`), 200, 'ticket.get').ticket.assignees).toEqual(['impl-2', 'sam'])
})
