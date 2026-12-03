// Playwright spec 208-proposal-text (BAT-176): a config proposal's Changes
// read as the text. An agent proposes new agent rules, two lines changed
// and one added, and roles for a decision kind; lead opens the proposal
// and sees each value as written: the rules diffed line by line with their
// unchanged lines folded, the roles (a list added whole) as their entries,
// and no \n or \" in the Changes; on a phone, one column. The body as JSON
// stays JSON. A second proposal adds a state whose description has two
// lines and a quote: the state reads as its fields, each under its path,
// the description as its two lines. SHOTS_34B names a folder for the
// pictures (lead's view, Graphite dark).
import { join } from 'node:path'
import { agentOn, want } from './support/api'
import { config, propose } from './support/approve'
import { expect, test } from './support/fixtures'
import { setLook } from './support/ticket'

const shots = process.env.SHOTS_34B

const RULES = [
  '# Agent rules',
  '',
  'Claim one ticket at a time.',
  'Say "done" only when the checks pass.',
  'Ask before you widen a ticket.',
  'Run the focused tests first.',
  'Name the files you touched.',
  'Keep a claim under a day.',
  'Hand off with a note.',
  'Leave the board as you found it.',
].join('\n')
const NEXT = `${RULES.replace('Claim one ticket at a time.', 'Claim one ticket at a time, and say "claimed" in its log.').replace('Keep a claim under a day.', 'Keep a claim under half a day.')}\nAsk the coordinator when stuck.`

test('a proposal’s changed text reads as its lines, diffed line by line, with no \\n or \\" (BAT-176)', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  const size = test.info().project.name === 'phone' ? '390' : '1280'
  if (shots) await setLook(lead, { palette: 'graphite', theme: 'dark' })
  let base = await config(lead.web)
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { config: { ...base.config, agent_rules: RULES }, expected_version: base.config_version }), 200, 'config.change')
  base = await config(lead.web)
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'propose'])
  const kinds = base.config.decision_kinds.map((k: { name: string }) => (k.name === 'merge' ? { ...k, roles: ['owner', 'lead'] } : k))
  const key = await propose(coord.session, 'PA', 'config.change', { expected_version: base.config_version, config: { ...base.config, agent_rules: NEXT, decision_kinds: kinds } }, { ws: 'PA' }, 'Claims say so in their log; a merge needs an owner or a lead.')

  await page.goto(`/p/${key}`)
  const card = page.getByTestId('proposal-card')
  const diff = card.getByTestId('proposal-diff')
  await expect(diff).toBeVisible()
  await expect(diff).toHaveAttribute('data-layout', size === '390' ? 'one-column' : 'two-columns')
  if (shots) {
    await card.getByText('Changes', { exact: true }).scrollIntoViewIfNeeded()
    await page.screenshot({ path: join(shots, `changes-${size}.png`) })
    await diff.screenshot({ path: join(shots, `changes-diff-${size}.png`) })
  }

  // No JSON escapes anywhere in the Changes: a backslash then n, or a backslash then a quote.
  expect(await diff.innerText()).not.toMatch(/\\n|\\"/)
  // The rules line by line: each changed line its old and new text, the added one, the rest folded.
  const plus = diff.locator('[data-sign="+"]')
  const minus = diff.locator('[data-sign="-"]')
  await expect(minus.filter({ hasText: 'Claim one ticket at a time.' })).toHaveCount(1)
  await expect(plus.filter({ hasText: 'Claim one ticket at a time, and say "claimed" in its log.' })).toHaveCount(1)
  await expect(minus.filter({ hasText: 'Keep a claim under a day.' })).toHaveCount(1)
  await expect(plus.filter({ hasText: 'Keep a claim under half a day.' })).toHaveCount(1)
  await expect(plus.filter({ hasText: 'Ask the coordinator when stuck.' })).toHaveCount(1)
  await expect(diff).toContainText('2 unchanged lines')
  await expect(diff).toContainText('4 unchanged lines')
  await expect(diff).not.toContainText('Run the focused tests first.')
  // The kind's roles, a list added whole, as its entries, each under its path and as written.
  await expect(diff).toContainText(/decision_kinds\[\d+\]\.roles\[0\]/)
  await expect(diff).toContainText(/decision_kinds\[\d+\]\.roles\[1\]/)
  await expect(plus.filter({ hasText: /owner$/ })).toHaveCount(1)
  await expect(plus.filter({ hasText: /lead$/ })).toHaveCount(1)
  await expect(diff).not.toContainText('"owner"')

  // The body as JSON stays JSON, escapes and all.
  await card.getByTestId('proposal-json').locator('summary').click()
  await expect(card.getByTestId('proposal-json')).toContainText('say \\"claimed\\" in its log')
})

test('a state added whole reads as its fields, its two-line description as two lines, with no \\n or \\" (BAT-176)', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  const size = test.info().project.name === 'phone' ? '390' : '1280'
  if (shots) await setLook(lead, { palette: 'graphite', theme: 'dark' })
  const base = await config(lead.web)
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'propose'])
  const n = base.config.workflow.states.length
  const state = { name: 'qa', category: 'active', label: 'QA check', description: 'Checked by a person before review.\nSay "ready" when it passes.' }
  const workflow = { ...base.config.workflow, states: [...base.config.workflow.states, state] }
  const key = await propose(coord.session, 'PA', 'config.change', { expected_version: base.config_version, config: { ...base.config, workflow } }, { ws: 'PA' }, 'A person checks the work before review.')

  await page.goto(`/p/${key}`)
  const card = page.getByTestId('proposal-card')
  const diff = card.getByTestId('proposal-diff')
  await expect(diff).toBeVisible()
  if (shots) {
    await card.getByText('Changes', { exact: true }).scrollIntoViewIfNeeded()
    await page.screenshot({ path: join(shots, `state-added-${size}.png`) })
    await diff.screenshot({ path: join(shots, `state-added-diff-${size}.png`) })
  }

  // No JSON escapes, no braces: the state is its fields, each under its path and as written.
  const text = await diff.innerText()
  expect(text).not.toMatch(/\\n|\\"/)
  expect(text).not.toContain('{')
  for (const field of ['category', 'description', 'label', 'name']) await expect(diff).toContainText(`workflow.states[${n}].${field}`)
  const plus = diff.locator('[data-sign="+"]')
  await expect(plus.filter({ hasText: /QA check$/ })).toHaveCount(1)
  // The description as its two lines (innerText follows the Diff's white-space), its quote as a quote.
  expect(await plus.filter({ hasText: 'Checked by a person before review.' }).innerText()).toMatch(/Checked by a person before review\.\nSay "ready" when it passes\./)
})
