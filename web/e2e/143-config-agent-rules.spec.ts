// The Config page's agent rules (R297), on the Agents and claims card: an
// admin edits the workspace's rules for agents and sets the agent checks to
// Refuse; both are saved in one config version, config.get returns them,
// and the card shows them again after a reload; desktop and phone, with no
// sideways scroll. With BATON_SCREENS set, the card is captured on a
// desktop, Slate light. A member reads the rules in the same editor and
// cannot change them.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import { humanOn, want } from './support/api'
import { expect, test } from './support/fixtures'
import { scrollsSideways, setLook } from './support/ticket'

const RULES = '- Ask the owner with a question, or a decision when you offer choices; never in a note.\n- Put the pictures in the decision itself.\n- Answer a question with an answer entry.'

test('an admin edits the agent rules and the agent checks on the Config page', async ({ leadPage: page, lead }, info) => {
  if (process.env.BATON_SCREENS) await setLook(lead, 'light')
  const before = want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  await page.goto('/w/PA/admin/config#agents')
  const panel = page.getByTestId('cfg-card-agents')
  const text = panel.getByTestId('agent-rules-text')
  await expect(text).toBeVisible()
  await text.fill(RULES)
  await panel.getByTestId('agent-checks').selectOption('refuse')
  await panel.getByTestId('cfg-save').click()
  await expect(page.getByText(`Agents and claims: saved as config version ${before.config_version + 1}.`)).toBeVisible()

  const after = want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  expect(after.config.agent_rules).toBe(RULES)
  expect(after.config.agent_checks).toBe('refuse')
  await page.reload()
  await page.getByTestId('cfg-edit-agents').click()
  await expect(text).toHaveValue(RULES)
  await expect(panel.getByTestId('agent-checks')).toHaveValue('refuse')
  expect(await scrollsSideways(page)).toBe(false)

  const out = process.env.BATON_SCREENS
  if (out && info.project.name === 'desktop') {
    const dir = join(out, info.project.name, 'slate-light')
    mkdirSync(dir, { recursive: true })
    await panel.scrollIntoViewIfNeeded()
    await page.waitForTimeout(300)
    await panel.screenshot({ path: join(dir, '03-config-agent-rules.png') })
    await page.screenshot({ path: join(dir, '03-config-page.png') })
  }
})

// R408: Use the default agent rules fills the field with config.get's
// agent_rules_default, which the admin edits before saving. With
// BATON_SCREENS set, the card is captured with the button, as the lead sees it.
test('an admin fills the agent rules with the default ones, edits them and saves', async ({ leadPage: page, lead }, info) => {
  const before = want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  expect(before.agent_rules_default).toContain("Open each step's tickets while shaping.")
  await page.goto('/w/PA/admin/config#agents')
  const panel = page.getByTestId('cfg-card-agents')
  const text = panel.getByTestId('agent-rules-text')
  await text.fill('')
  const out = process.env.BATON_SCREENS
  if (out) {
    const dir = join(out, info.project.name)
    mkdirSync(dir, { recursive: true })
    await panel.scrollIntoViewIfNeeded()
    await page.waitForTimeout(300)
    await panel.screenshot({ path: join(dir, 'cfg-agents-built.png') })
  }
  await panel.getByTestId('agent-rules-default').click()
  await expect(text).toHaveValue(before.agent_rules_default)
  const edited = `${before.agent_rules_default}\n- Ask lead before a release.`
  await text.fill(edited)
  await panel.getByTestId('cfg-save').click()
  await expect(page.getByText(`Agents and claims: saved as config version ${before.config_version + 1}.`)).toBeVisible()
  const after = want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  expect(after.config.agent_rules).toBe(edited)
  expect(await scrollsSideways(page)).toBe(false)
})

test('a member reads the agent rules in the same editor and cannot change them', async ({ page, context, lead, baton }) => {
  const before = want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { config: { ...before.config, agent_rules: RULES }, expected_version: before.config_version }), 200, 'config.change')
  const ana = await humanOn(lead.web, 'PA', 'ana', 'member')
  await context.clearCookies()
  await context.addCookies([ana.browserCookie(baton.url)])
  await page.goto('/w/PA/admin/config#agents')
  const panel = page.getByTestId('cfg-card-agents')
  const text = panel.getByTestId('agent-rules-text')
  await expect(text).toHaveValue(RULES)
  await expect(text).not.toBeEditable()
  await expect(panel.getByTestId('agent-checks')).toBeDisabled()
  await expect(panel.getByText('Only an admin of PA may change them.')).toBeVisible()
  await expect(panel.getByTestId('cfg-save')).toHaveCount(0)
  expect(await scrollsSideways(page)).toBe(false)
})
