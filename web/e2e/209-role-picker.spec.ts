// Playwright spec 209-role-picker (BAT-180, BAT-179): an admin gives a
// member a role from the Roles field's list of the roles the workspace
// uses, each with what the config lets it do, and types a new one; on a
// phone an arc step's Done panel, and a shaped plan's step "…" menu, open
// fully on screen. SHOTS_35D names a folder for the pictures (lead's view).
import type { Locator } from '@playwright/test'
import { want } from './support/api'
import { arcsWorld, newArc, shape } from './support/arcs'
import { move } from './support/decision'
import { expect, test } from './support/fixtures'
import { key, setLook } from './support/ticket'

const shots = process.env.SHOTS_35D

test('an admin gives a member a role from the list, with what it allows, and types a new one', async ({ leadPage: page, lead }, info) => {
  const c = want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: c.config_version, config: { ...c.config, grants: { ...(c.config.grants ?? {}), finding_decline: ['keeper'] } } }), 200, 'config.change keeper declines findings')
  want(await lead.web.call('POST', '/v1/agents', { handle: 'scribe-1' }), 201, 'agent.create')
  want(await lead.web.call('POST', '/v1/workspaces/PA/members', { handle: 'scribe-1', access: 'agent', roles: ['implementer'], idempotency_key: key('member') }), 201, 'member.add')
  await setLook(lead, { palette: 'graphite', theme: 'dark' })

  await page.goto('/team?ws=PA')
  await page.locator('[data-testid="team-row"][data-row="scribe-1"]').getByTestId('team-row-toggle').click()
  await page.getByRole('button', { name: 'Edit scribe-1 in PA' }).click()
  const edit = page.getByRole('dialog', { name: 'Edit scribe-1' })
  const roles = edit.getByRole('combobox', { name: 'Roles' })
  await expect(roles).toHaveValue('implementer')
  await roles.click()
  // Edit opens on every other role, not only those whose name holds "implementer".
  const list = edit.getByRole('listbox', { name: 'Labels in use in PA' })
  await expect(list.getByRole('option', { name: /^keeper/ })).toBeVisible()
  await expect(list.getByRole('option', { name: /^implementer/ })).toHaveCount(0)
  await roles.press('End')
  await roles.pressSequentially(', kee')
  await expect(list).toBeVisible()
  // The list says what each role allows where the config says, and who holds it.
  const keeper = list.getByRole('option', { name: /^keeper/ })
  await expect(keeper).toContainText('may decline a finding')
  await expect(keeper).toContainText('no member holds it yet')
  await expect(roles).toHaveAttribute('aria-activedescendant', (await keeper.getAttribute('id'))!)
  await roles.press('Backspace')
  await roles.press('Backspace')
  await roles.press('Backspace')
  await expect(list.getByRole('option', { name: /^coordinator.*may take over a stalled claim/ })).toBeVisible()
  if (shots) await page.screenshot({ path: `${shots}/role-picker-${info.project.name}.png` })
  await roles.pressSequentially('kee')
  await roles.press('Enter')
  await expect(roles).toHaveValue('implementer, keeper, ')
  // A new role is typed; the list offers it as new.
  await roles.pressSequentially('scribe')
  await expect(list.getByRole('option', { name: /^A new role “scribe”/ })).toBeVisible()
  await roles.press('Enter')
  await expect(roles).toHaveValue('implementer, keeper, scribe, ')
  // Esc closes the list, not the dialog.
  await roles.press('ArrowDown')
  await expect(list).toBeVisible()
  await roles.press('Escape')
  await expect(list).toBeHidden()
  await expect(edit).toBeVisible()
  await edit.getByRole('button', { name: 'Save' }).click()
  await expect(edit).toBeHidden()
  const m = (await lead.web.call('GET', '/v1/workspaces/PA/members')).body.members.find((x: { handle: string }) => x.handle === 'scribe-1')
  expect(m.roles).toEqual(['implementer', 'keeper', 'scribe'])

  // Enter on the list as opened saves the dialog: no role is active until an arrow or typing makes one.
  await page.getByRole('button', { name: 'Edit scribe-1 in PA' }).click()
  await expect(roles).toHaveValue('implementer, keeper, scribe')
  await roles.click()
  await expect(list).toBeVisible()
  await roles.press('Enter')
  await expect(edit).toBeHidden()
  const kept = (await lead.web.call('GET', '/v1/workspaces/PA/members')).body.members.find((x: { handle: string }) => x.handle === 'scribe-1')
  expect(kept.roles).toEqual(['implementer', 'keeper', 'scribe'])
})

test.describe('a touch screen at the desktop width, where the dialog is centred', () => {
  test.use({ hasTouch: true })
  test('a tap on Save with the role list open saves @desktop', async ({ leadPage: page, lead }) => {
    const c = want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
    want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: c.config_version, config: { ...c.config, grants: { ...(c.config.grants ?? {}), finding_decline: ['keeper'] } } }), 200, 'config.change keeper declines findings')
    want(await lead.web.call('POST', '/v1/agents', { handle: 'scribe-1' }), 201, 'agent.create')
    want(await lead.web.call('POST', '/v1/workspaces/PA/members', { handle: 'scribe-1', access: 'agent', roles: ['implementer'], idempotency_key: key('member') }), 201, 'member.add')
    await page.goto('/team?ws=PA')
    await page.locator('[data-testid="team-row"][data-row="scribe-1"]').getByTestId('team-row-toggle').click()
    await page.getByRole('button', { name: 'Edit scribe-1 in PA' }).click()
    const edit = page.getByRole('dialog', { name: 'Edit scribe-1' })
    const roles = edit.getByRole('combobox', { name: 'Roles' })
    await roles.focus()
    await roles.fill('implementer, keeper, ')
    await expect(edit.getByRole('listbox', { name: 'Labels in use in PA' }).getByRole('option')).toHaveCount(2)
    // A tap's blur comes after its press ends; the list closes after the tap's click, so Save does not move under it.
    await edit.getByRole('button', { name: 'Save' }).tap()
    await expect(edit).toBeHidden()
    const m = (await lead.web.call('GET', '/v1/workspaces/PA/members')).body.members.find((x: { handle: string }) => x.handle === 'scribe-1')
    expect(m.roles).toEqual(['implementer', 'keeper'])
  })
})

test('on a phone an arc step’s Done panel and its … menu open fully on screen @phone', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  const w = await arcsWorld(lead.web)
  const arc = await newArc(lead.web, 'Gift wrap at checkout')
  await shape(lead.web, w.planner, arc, ['A wrap option on the payment step', 'The receipt lists the wrap'])
  want(await move(lead.web, arc, 'building', { place: 'now:1' }), 200, 'approve plan into Now 1')
  const items = (want(await lead.web.call('GET', `/v1/tickets/${arc}/items`, undefined, { state: 'all' }), 200, 'item.list').items as { id: string; version: number; position: number }[]).sort((a, b) => a.position - b.position)
  want(await w.planner.session.call('PATCH', `/v1/tickets/${arc}/items/${items[1]!.id}`, { expected_version: items[1]!.version, state: 'done', fields: { confidence: 'verified', evidence: [{ url: 'https://git.example.com/project-a/shop/pull/412', url_kind: 'pull_request' }] }, idempotency_key: key('met') }), 200, 'item.update done')

  await page.goto(`/t/${arc}`)
  const step = page.getByTestId('arc-plan').getByTestId('arc-item').nth(1)
  const width = page.viewportSize()!.width
  const onScreen = async (panel: Locator) => {
    await expect(panel).toBeVisible()
    // It settles a frame after what loads beside its button moves it.
    await expect.poll(async () => Math.round((await panel.boundingBox())!.x)).toBeGreaterThanOrEqual(8)
    const box = (await panel.boundingBox())!
    expect(Math.round(box.x + box.width)).toBeLessThanOrEqual(width - 8)
  }
  // The step's link arrives after the panel opens: it moves the button, and the panel with it, which comes back inside.
  const done = step.getByTestId('arc-step-done')
  const link = step.locator('a', { hasText: 'pull request #412' })
  await expect(link).toBeVisible()
  await link.evaluate((a) => (a.style.display = 'none'))
  await done.click()
  await onScreen(step.getByTestId('arc-step-done-panel'))
  const before = (await done.boundingBox())!.x
  await link.evaluate((a) => (a.style.display = ''))
  expect((await done.boundingBox())!.x).toBeLessThan(before - 50)
  await onScreen(step.getByTestId('arc-step-done-panel'))
  if (shots) await page.screenshot({ path: `${shots}/done-panel-phone.png` })
  await page.keyboard.press('Escape')

  // A step's "…" menu shows while the plan is shaped.
  const draft = await newArc(lead.web, 'Wrap paper choices')
  await shape(lead.web, w.planner, draft, ['Three papers to pick from', 'A preview of the wrap'])
  await page.goto(`/t/${draft}`)
  const drafted = page.getByTestId('arc-plan').getByTestId('arc-item').nth(1)
  await drafted.getByTestId('arc-step-menu').click()
  await onScreen(drafted.getByTestId('arc-step-menu-panel'))
})
