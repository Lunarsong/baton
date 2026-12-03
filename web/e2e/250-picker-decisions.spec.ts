// Playwright spec 250-picker-decisions (BAT-226, ruling R476): the grouped
// picker where a decision names who answers it and on the board's
// Assignee filter. Raise a decision's Addressed to takes one value from
// Agents, People (you marked) and Roles, then Any human; its hint and its
// refusal describe it, and a refused raise puts focus on it. Delegate's
// Hand to takes one value from Agents, People and Roles, and a person may
// be handed the decision. The board's Assignee filter is chips over Agents
// and People (assignees are handles, so no roles), then No assignee.
// A popover at 1280, a full-screen sheet at 390; Graphite dark and light,
// axe on each open picker.
//
// P2_SHOTS names a folder for the pictures (p2-…), dark.
import AxeBuilder from '@axe-core/playwright'
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Locator, Page } from '@playwright/test'
import { want } from './support/api'
import { assignWorld } from './support/assign'
import { decision, raise } from './support/decision'
import { expect, test } from './support/fixtures'
import { chipValues, openPicker } from './support/picker'
import { setLook, type Theme } from './support/ticket'

const shots = process.env.P2_SHOTS
const onPhone = () => test.info().project.name === 'phone'

async function shot(page: Page, name: string) {
  if (!shots) return
  mkdirSync(shots, { recursive: true })
  await page.evaluate(() => document.fonts.ready)
  await page.screenshot({ path: join(shots, `p2-${name}-${test.info().project.name}-${page.viewportSize()!.width}.png`), animations: 'disabled' })
}

async function axe(page: Page, where: string) {
  expect((await new AxeBuilder({ page }).include(where).analyze()).violations).toEqual([])
}

/** The open picker's group headings, in order, without their counts. */
const heads = (picker: Locator) => picker.locator('[role="group"]').evaluateAll((gs) => gs.map((g) => document.getElementById(g.getAttribute('aria-labelledby')!)!.textContent!.split(' · ')[0]))

/** A popover whose foot the window shows, or a sheet over the whole window. */
async function placed(page: Page, panel: Locator) {
  const box = (await panel.boundingBox())!
  const view = page.viewportSize()!
  if (onPhone()) expect([box.x, box.y, box.width, box.height]).toEqual([0, 0, view.width, view.height])
  else expect(box.y + box.height).toBeLessThanOrEqual(view.height)
}

const close = async (picker: Locator) => {
  if (onPhone()) await picker.getByTestId('picker-done').click()
  else await picker.getByRole('combobox').press('Escape')
  await expect(picker.getByTestId('picker-panel')).toHaveCount(0)
}

test('Raise a decision: Addressed to is the grouped picker over Agents, People and Roles, then Any human; its refusal describes it and takes focus @webkit', async ({ leadPage: page, lead }) => {
  await assignWorld(lead.web)
  for (const theme of ['dark', 'light'] as Theme[]) {
    await setLook(lead, { palette: 'graphite', theme }, { page, path: '/w/PA/decide/new' })
    const form = page.getByTestId('raise-form')
    const to = form.getByTestId('raise-addressee')
    await expect(to.getByTestId('picker-open')).toHaveText('Choose who answers…')
    await expect(to.getByTestId('picker-open')).toHaveAccessibleDescription('Who answers it: a person, an agent, a role or any human.')
    const panel = await openPicker(to)
    await placed(page, panel)
    expect(await heads(to)).toEqual(['Agents', 'People', 'Roles'])
    await expect(to.locator('[role="option"]').last()).toHaveAttribute('data-value', 'any_human')
    await expect(to.locator('[role="option"][data-value="lead"]')).toContainText('you')
    await expect(to.locator('[role="option"][data-value="role:coordinator"]')).toContainText('1 agent')
    await axe(page, '[data-testid="raise-form"]')
    if (theme === 'dark') await shot(page, 'raise')
    await close(to)
  }

  // Refused with no addressee: the error describes the picker's button, which takes focus.
  const form = page.getByTestId('raise-form')
  const to = form.getByTestId('raise-addressee')
  await form.getByTestId('raise-question').fill('Which receipts template: the shop one, or a new one?')
  await form.getByTestId('raise-label-0').fill('The shop template')
  await form.getByTestId('raise-label-1').fill('A new template')
  await form.getByTestId('raise-kind').selectOption('technical')
  await form.getByTestId('raise-submit').click()
  await expect(to.getByTestId('picker-open')).toHaveAttribute('aria-invalid', 'true')
  await expect(to.getByTestId('picker-open')).toHaveAccessibleDescription(/Choose who answers\.$/)
  await expect(to.getByTestId('picker-open')).toBeFocused()
  await axe(page, '[data-testid="raise-form"]')

  // Search spans the groups and Enter takes the first match, Any human after the groups among them.
  await openPicker(to)
  await page.keyboard.type('impl-2')
  await page.keyboard.press('Enter')
  await expect(to.getByTestId('picker-panel')).toHaveCount(0)
  await expect(to.getByTestId('picker-open')).toHaveText('impl-2')
  await expect(to.getByTestId('picker-open')).not.toHaveAttribute('aria-invalid', /.*/)
  // On a phone its clear × is a 44-pixel target.
  if (onPhone()) {
    const x = (await to.getByTestId('picker-clear').boundingBox())!
    expect(Math.min(x.width, x.height)).toBeGreaterThanOrEqual(44)
  }
  await openPicker(to)
  await page.keyboard.type('any')
  await page.keyboard.press('Enter')
  await expect(to.getByTestId('picker-open')).toHaveText('Any human')

  const sent = page.waitForRequest((r) => r.method() === 'POST' && r.url().endsWith('/v1/workspaces/PA/decisions'))
  await form.getByTestId('raise-submit').click()
  expect((await sent).postDataJSON().addressee).toBe('any_human')
})

test('Delegate: Hand to is the grouped picker over Agents, People and Roles, and hands the decision to a person @webkit', async ({ leadPage: page, lead }) => {
  const w = await assignWorld(lead.web)
  const d = await raise(w.impl1.session, { question: 'Which gift card ledger keeps the refunds?' })
  for (const theme of ['dark', 'light'] as Theme[]) {
    await setLook(lead, { palette: 'graphite', theme }, { page, path: `/d/${d.key}` })
    const card = page.getByTestId('decision-card')
    await card.getByTestId('mode-delegate').click()
    const to = card.getByTestId('delegate-to')
    await expect(to.getByTestId('picker-open')).toHaveText('Choose an agent, a person or a role')
    const panel = await openPicker(to)
    await placed(page, panel)
    expect(await heads(to)).toEqual(['Agents', 'People', 'Roles'])
    for (const v of ['impl-2', 'sam', 'role:reviewer']) await expect(to.locator(`[role="option"][data-value="${v}"]`)).toHaveCount(1)
    await axe(page, '[data-testid="decision-card"]')
    if (theme === 'dark') await shot(page, 'handto')
    await close(to)
    await card.getByTestId('mode-delegate').click()
  }

  const card = page.getByTestId('decision-card')
  await card.getByTestId('mode-delegate').click()
  const to = card.getByTestId('delegate-to')
  await openPicker(to)
  await page.keyboard.type('sam')
  await page.keyboard.press('Enter')
  await expect(to.getByTestId('picker-open')).toHaveText('sam')
  await page.getByTestId('send').click()
  await expect.poll(async () => (await decision(lead.web, d.key)).delegated_to, { timeout: 15_000 }).toBe('sam')
})

test('the board’s Assignee filter: chips over Agents and People, no roles, then No assignee; Esc leaves the filter open @webkit', async ({ leadPage: page, lead }) => {
  await assignWorld(lead.web)
  want(await lead.web.call('POST', '/v1/workspaces/PA/tickets', { title: 'Gift card refunds show twice', type: 'task', assignees: ['impl-2'] }), 201, 'ticket.create')
  for (const theme of ['dark', 'light'] as Theme[]) {
    await setLook(lead, { palette: 'graphite', theme }, { page, path: '/w/PA/board' })
    await page.getByTestId('board-filter').click()
    const to = page.getByTestId('board-filter-assignee')
    await expect(to.getByTestId('picker-open')).toHaveText('Anyone')
    const panel = await openPicker(to)
    await placed(page, panel)
    expect(await heads(to)).toEqual(['Agents', 'People'])
    await expect(to.locator('[role="option"][data-value^="role:"]')).toHaveCount(0)
    await expect(to.locator('[role="option"]').last()).toHaveText(/No assignee/)
    await axe(page, '[data-testid="board-filter-assignee"]')
    if (theme === 'dark') await shot(page, 'filter')
    await close(to)
    await expect(page.getByTestId('board-filter-panel')).toBeVisible()
    await page.keyboard.press('Escape')
  }

  await page.getByTestId('board-filter').click()
  const to = page.getByTestId('board-filter-assignee')
  await openPicker(to)
  await page.keyboard.type('impl-2')
  await page.keyboard.press('Enter')
  await close(to)
  expect(await chipValues(to)).toEqual(['impl-2'])
  await expect(page).toHaveURL(/[?&]assignee=impl-2/)
  await expect(page.getByTestId('board-filter-panel')).toBeVisible()
})
