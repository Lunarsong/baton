// BAT-D118 (the owner's answer: "Yes, as a setting each workspace can turn
// on"): an admin turns on Agents may save changes to documents on the
// Config page's Agents and claims card, Save asks first because it lowers
// the human-only floor, and then an agent that may write saves a
// document's next version itself. History names the agent, with no
// approval, and a person restores the version before. Off, the same agent
// is refused human_only, and told to propose.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import AxeBuilder from '@axe-core/playwright'
import { agentOn, want } from './support/api'
import { config } from './support/approve'
import { expect, test } from './support/fixtures'

const TEXT = '## The problem\n\nA shopper without an account stops at the sign-up step.\n\n## What a guest sees\n\nThe payment step offers Continue as a guest.\n'
const NEXT = TEXT.replace('offers Continue as a guest', 'asks for an email first')
const WORDS = "Agents may now save changes to documents at once. Before, an agent's change waited for someone to approve it."
const out = process.env.BATON_SCREENS

test('an admin turns on Agents may save changes to documents, an agent saves, History names it, and a person restores', async ({ leadPage: page, lead }, info) => {
  const shot = async (file: string) => {
    if (!out) return
    const dir = join(out, info.project.name)
    mkdirSync(dir, { recursive: true })
    await page.waitForTimeout(300)
    await page.screenshot({ path: join(dir, `${file}.png`) })
  }
  const made = want(await lead.web.call('POST', '/v1/workspaces/PA/docs', { title: 'Guest checkout', text: TEXT }), 201, 'doc.create') as { doc: string }
  const plan = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write'])
  const saves = (n: number) =>
    plan.session.call('PUT', `/v1/workspaces/PA/docs/${made.doc}`, { expected_version: 1, text: NEXT, note: 'The guest gives an email first.', idempotency_key: `s${n}-${made.doc}` })
  const refused = await saves(1)
  expect(refused.status).toBe(403)
  expect(refused.body.code).toBe('human_only')
  expect(refused.body.fix).toContain('doc.propose')

  const before = await config(lead.web)
  expect(before.config.agents_may_save_docs).toBeUndefined()
  await page.goto('/w/PA/admin/config#agents')
  const setting = page.getByTestId('agents-may-save-docs')
  const sw = setting.getByRole('switch', { name: 'Agents may save changes to documents' })
  await expect(setting).toHaveAttribute('data-on', 'false')
  await expect(setting).toContainText('An agent’s change waits for someone to approve it. On, it is saved at once, and a person who can write can restore an earlier version.')
  await setting.scrollIntoViewIfNeeded()
  await shot('config-off')
  await sw.click()
  await expect(setting).toHaveAttribute('data-on', 'true')
  await expect(setting).toContainText('An agent’s change is saved at once. The document’s history names the agent, and a person who can write can restore an earlier version.')
  await shot('config-on')
  // The row keeps inside the page at every width.
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)
  const axe = await new AxeBuilder({ page }).include('[data-testid="agents-may-save-docs"]').analyze()
  expect(axe.violations).toEqual([])
  await page.getByTestId('cfg-card-agents').getByTestId('cfg-save').click()
  const ask = page.getByTestId('cfg-floor-confirm')
  await expect(ask).toContainText(WORDS)
  await expect(ask).toContainText('An agent may propose it only on its own, with a reason, for an admin to approve.')
  await shot('config-confirm')
  await ask.getByRole('button', { name: 'Save anyway' }).click()
  await expect(ask).toHaveCount(0)
  await expect(page.getByTestId('cfg-sum-agents')).toContainText('agents save documents')
  const after = await config(lead.web)
  expect(after.config).toEqual({ ...before.config, agents_may_save_docs: true })

  want(await saves(2), 200, 'the agent’s doc.save')
  await page.goto(`/w/PA/docs/${made.doc}/history`)
  const row = (n: number) => page.locator(`[data-testid="doc-version"][data-version="${n}"]`)
  await expect(page.getByTestId('doc-version')).toHaveCount(2)
  await expect(row(2)).toContainText('plan-1')
  await expect(row(2)).toContainText('The guest gives an email first.')
  await expect(row(2)).toContainText('current')
  await expect(row(2)).not.toContainText('approved')
  await expect(row(2).getByTestId('doc-version-session')).toHaveCount(0)
  await shot('history')
  // The page keeps inside the width.
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)

  await row(1).getByRole('button', { name: 'More for version 1' }).click()
  await page.getByTestId('doc-restore-open').click()
  await page.getByTestId('doc-restore-confirm').click()
  await expect(page.getByTestId('doc-restored')).toContainText('Version 3 restores version 1')
  await expect(row(3)).toContainText('lead')
  await expect(row(2)).toContainText('plan-1')
  const read = want(await lead.web.call('GET', `/v1/workspaces/PA/docs/${made.doc}`), 200, 'doc.read') as { version: number; saved_by: string }
  expect([read.version, read.saved_by]).toEqual([3, 'lead'])
})

test('off again, the switch leaves nothing to approve and the agent’s next save is refused', async ({ leadPage: page, lead }) => {
  const before = await config(lead.web)
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: before.config_version, config: { ...before.config, agents_may_save_docs: true } }), 200, 'config.change')
  const made = want(await lead.web.call('POST', '/v1/workspaces/PA/docs', { title: 'Guest checkout', text: TEXT }), 201, 'doc.create') as { doc: string }
  const plan = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write'])
  await page.goto('/w/PA/admin/config#agents')
  const setting = page.getByTestId('agents-may-save-docs')
  await expect(setting).toHaveAttribute('data-on', 'true')
  await setting.getByRole('switch').click()
  await page.getByTestId('cfg-card-agents').getByTestId('cfg-save').click()
  // Turning it off lowers nothing, so Save asks nothing.
  await expect(page.getByTestId('cfg-sum-agents')).not.toContainText('agents save documents')
  await expect(page.getByTestId('cfg-floor-confirm')).toHaveCount(0)
  await expect.poll(async () => (await config(lead.web)).config.agents_may_save_docs).toBe(false)
  const refused = await plan.session.call('PUT', `/v1/workspaces/PA/docs/${made.doc}`, { expected_version: 1, text: NEXT, idempotency_key: `off-${made.doc}` })
  expect(refused.status).toBe(403)
  expect(refused.body.code).toBe('human_only')
})
