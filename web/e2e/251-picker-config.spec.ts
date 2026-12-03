// Playwright spec 251-picker-config (BAT-226, ruling R476): the grouped
// picker where people and roles are named in groups. Share takes chips
// from People and Roles (an agent is asked through a role it holds, and the
// server refuses one there). Config's Goes to and Weighs in take chips from
// People and the roles a writer holds, and save the strings the config
// keeps: a handle, or role:<label>. As the chips wrap the field grows, and
// the popover moves with it. A popover at 1280, a full-screen sheet at
// 390; Graphite dark and light, axe on each open picker.
//
// P2_SHOTS names a folder for the pictures (p2-…), dark.
import AxeBuilder from '@axe-core/playwright'
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Locator, Page } from '@playwright/test'
import { humanOn, want } from './support/api'
import { assignWorld } from './support/assign'
import { decision, raise } from './support/decision'
import { expect, test } from './support/fixtures'
import { chipValues, openPicker, pickIn } from './support/picker'
import { setLook, type Theme } from './support/ticket'

const shots = process.env.P2_SHOTS
const onPhone = () => test.info().project.name === 'phone'

async function shot(page: Page, name: string) {
  if (!shots) return
  mkdirSync(shots, { recursive: true })
  await page.evaluate(() => document.fonts.ready)
  await page.screenshot({ path: join(shots, `p2-${name}-${test.info().project.name}-${page.viewportSize()!.width}.png`), animations: 'disabled' })
}

/** axe on where; skip names rules a check leaves to its own follow-up. */
async function axe(page: Page, where: string, skip: string[] = []) {
  expect((await new AxeBuilder({ page }).include(where).disableRules(skip).analyze()).violations).toEqual([])
}

const heads = (picker: Locator) => picker.locator('[role="group"]').evaluateAll((gs) => gs.map((g) => document.getElementById(g.getAttribute('aria-labelledby')!)!.textContent!.split(' · ')[0]))

const close = async (picker: Locator) => {
  if (onPhone()) await picker.getByTestId('picker-done').click()
  else await picker.getByRole('combobox').press('Escape')
  await expect(picker.getByTestId('picker-panel')).toHaveCount(0)
}

test('Share: the grouped picker over People and Roles, never an agent; the chips are whom it is shared with @webkit', async ({ leadPage: page, lead }) => {
  const w = await assignWorld(lead.web)
  const d = await raise(w.impl1.session, { question: 'Which gift card ledger keeps the refunds?' })
  for (const theme of ['dark', 'light'] as Theme[]) {
    await setLook(lead, { palette: 'graphite', theme }, { page, path: `/d/${d.key}` })
    await page.getByTestId('action-share').click()
    const to = page.getByTestId('share-panel').getByTestId('share-to')
    await expect(to.getByTestId('picker-open')).toHaveText('No one yet')
    await openPicker(to)
    expect((await heads(to))[0]).toBe('People')
    expect(await heads(to)).not.toContain('Agents')
    await expect(to.locator('[role="option"][data-value="sam"]')).toHaveCount(1)
    await expect(to.locator('[role="option"][data-value="impl-1"]')).toHaveCount(0)
    // The panel's h3 under the page's h1 is heading-order's, apart from the picker.
    await axe(page, '[data-testid="share-panel"]', ['heading-order'])
    if (theme === 'dark') await shot(page, 'share')
    await close(to)
  }

  const panel = page.getByTestId('share-panel')
  const to = panel.getByTestId('share-to')
  await pickIn(to, 'sam', 'sam')
  expect(await chipValues(to)).toEqual(['sam'])
  await panel.getByTestId('share-level-weigh_in').click()
  await panel.getByTestId('share-send').click()
  await expect(panel).toHaveCount(0)
  expect(((await decision(lead.web, d.key)).shared ?? []).map((s: { to: string; level: string }) => `${s.to}:${s.level}`)).toEqual(['sam:weigh_in'])
})

test('Config: Goes to and Weighs in are grouped pickers of People and roles that save handles and role:<label>; the popover follows the field as its chips wrap @webkit', async ({ leadPage: page, lead }) => {
  await assignWorld(lead.web)
  const scopeOf = async () => want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get').config.decision_kinds.find((k: { name: string }) => k.name === 'scope')
  for (const theme of ['dark', 'light'] as Theme[]) {
    await setLook(lead, { palette: 'graphite', theme }, { page, path: '/w/PA/admin/config' })
    await page.getByTestId('cfg-edit-decisions').click()
    const weighs = page.getByTestId('cfg-card-decisions').getByTestId('cfg-kind-weighs-scope')
    await expect(weighs.getByTestId('picker-open')).toHaveText('No one')
    await openPicker(weighs)
    expect(await heads(weighs)).toEqual(['People', 'Roles'])
    for (const v of ['sam', 'role:implementer', 'role:coordinator']) await expect(weighs.locator(`[role="option"][data-value="${v}"]`)).toHaveCount(1)
    await expect(weighs.locator('[role="option"][data-value="impl-2"]')).toHaveCount(0)
    await axe(page, '[data-testid="cfg-card-decisions"]')
    if (theme === 'dark') await shot(page, 'config')
    await close(weighs)
    await page.getByTestId('cfg-card-decisions').getByRole('button', { name: 'Cancel' }).click()
  }

  await page.getByTestId('cfg-edit-decisions').click()
  const dec = page.getByTestId('cfg-card-decisions')
  const weighs = dec.getByTestId('cfg-kind-weighs-scope')
  // Four chips wrap onto more lines: the open popover sits under the field as it grows.
  const panel = await openPicker(weighs)
  for (const v of ['sam', 'role:implementer', 'role:coordinator', 'role:reviewer']) await panel.locator(`[role="option"][data-value="${v}"]`).click()
  const field = weighs.getByTestId('picker-open').locator('..')
  if (!onPhone()) {
    const f = (await field.boundingBox())!
    const p = (await panel.boundingBox())!
    expect(f.height).toBeGreaterThan(40)
    if (p.y > f.y) expect(Math.abs(p.y - (f.y + f.height + 4))).toBeLessThanOrEqual(1)
    else expect(Math.abs(p.y + p.height - (f.y - 4))).toBeLessThanOrEqual(1)
  }
  await close(weighs)
  expect(await chipValues(weighs)).toEqual(['sam', 'role:implementer', 'role:coordinator', 'role:reviewer'])
  await weighs.getByRole('button', { name: 'Remove role reviewer' }).click()
  await pickIn(dec.getByTestId('cfg-kind-goes-scope'), 'lead', 'lead')
  await dec.getByRole('button', { name: 'Save decisions' }).click()
  await expect(page.getByTestId('cfg-sum-decisions')).toBeVisible()
  const scope = await scopeOf()
  expect(scope.goes_to).toEqual(['lead'])
  expect(scope.weighs_in).toEqual(['sam', 'role:implementer', 'role:coordinator'])
})

test("Config: a 40-character handle's chip wraps inside Goes to's 200-pixel field, the whole handle shown and its Remove inside the field @webkit", async ({ leadPage: page, lead }) => {
  await assignWorld(lead.web)
  // No hyphen to break at: the chip breaks the handle where it must.
  const long = 'reviewerofthegiftcardledgerandtaxrefunds'
  expect(long).toHaveLength(40)
  await humanOn(lead.web, 'PA', long, 'member')
  await setLook(lead, { palette: 'graphite', theme: 'dark' }, { page, path: '/w/PA/admin/config' })
  await page.getByTestId('cfg-edit-decisions').click()
  const goes = page.getByTestId('cfg-card-decisions').getByTestId('cfg-kind-goes-scope')
  await pickIn(goes, long, 'ledger')
  const field = (await goes.getByTestId('picker-open').locator('..').boundingBox())!
  const chip = goes.locator(`[data-testid="picker-chip"][data-value="${long}"]`)
  const c = (await chip.boundingBox())!
  const x = (await chip.getByRole('button', { name: `Remove ${long}` }).boundingBox())!
  expect(c.x + c.width).toBeLessThanOrEqual(field.x + field.width)
  expect(x.x + x.width).toBeLessThanOrEqual(field.x + field.width)
  expect(c.height).toBeGreaterThan(30)
  // On a phone a chip's × is a 44-pixel target.
  if (onPhone()) expect(Math.min(x.width, x.height)).toBeGreaterThanOrEqual(44)
  await expect(chip).toContainText(long)
  await shot(page, 'config-long')
})
