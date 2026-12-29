// Playwright spec 204-config-cards (R391, BAT-166 part 1): the Config page
// is one column of summary cards. An admin opens Capacity, sets Agents at
// once to 4 and back to No limit; adds and removes a label; sees a label
// listed twice on its own row, before and after the server refuses it;
// opens Edit as JSON and comes back. In Fields an admin adds a field,
// sets its type, values and who writes it; once a state requires it,
// removing it is refused on its row, naming the state. In Findings an
// admin reorders the severities and adds a role that may decline. In
// Decisions an admin gives a kind's agents another role and turns Others
// may answer off; a role no person holds on a kind only people answer is
// refused on its row. In Agents and claims an admin edits the agent rules
// and the checks and turns Assign on claim off. A member reads the cards
// with no Edit, and opens Decisions and Agents and claims read-only.
// The keyboard: opening a card moves the focus to its first field; Cancel,
// Save and Escape give it back to Edit, and Escape on a card with changes
// asks first. Removing a kind agents may raise takes it out of the raise
// rules written out, Undo puts it back, and reversal has no Remove. Edit
// as JSON asks before it drops a card's changes, and the JSON's edits are
// an open draft. The Decisions line fits its card at 1280. An edit that
// lowers the human-only floor shows an amber line on its row in Decisions
// and Fields, and Save asks first, naming it: Cancel keeps the draft, Save
// anyway saves (R398).
// Desktop and phone alike, with no sideways scroll.
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { humanOn, want } from './support/api'
import { expect, test } from './support/fixtures'
import { chipValues, pickIn } from './support/picker'
import { settled } from './support/settled'

const NAMES = ['Workflow', 'Capacity', 'Labels', 'Types and priorities', 'Fields', 'Agents and claims', 'Coordinators', 'Approve by review', 'Decisions', 'Findings', 'Files and templates', 'Names']

async function noSidewaysScroll(page: Page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(0)
}

test('an admin edits Capacity and Labels in their cards, sees a duplicate on its row, and opens Edit as JSON', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  const read = async () => want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  // The Basic workflow sets limits.workspace; the test starts from no limit.
  const seeded = await read()
  const limits = { ...(seeded.config.limits ?? {}) }
  delete limits.workspace
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: seeded.config_version, config: { ...seeded.config, limits } }), 200, 'config.change')
  const before = (await read()).config as { labels: string[]; limits?: { workspace?: number } }
  expect(before.limits?.workspace).toBeUndefined()
  const first = before.labels[0]

  await page.goto('/w/PA/admin/config')
  const cards = page.getByTestId('cfg-cards')
  await expect(cards.locator('h2')).toHaveText(NAMES)
  await expect(page.getByTestId('cfg-open-editor')).toHaveAttribute('href', '/w/PA/admin/workflow')
  await expect(page.getByTestId('cfg-sum-capacity')).toContainText('agents at once: no limit')
  await expect(page.getByLabel('Config (JSON)')).toHaveCount(0)
  await noSidewaysScroll(page)

  // Capacity: Edit opens the form in place, at #capacity.
  await page.getByTestId('cfg-edit-capacity').click()
  await expect(page).toHaveURL(/#capacity$/)
  const cap = page.getByTestId('cfg-card-capacity')
  const agents = cap.getByLabel('Agents at once')
  // Opening a card moves the focus to its first field (option B's keyboard).
  await expect(agents).toBeFocused()
  await expect(agents).toHaveValue('')
  await expect(agents).toHaveAttribute('placeholder', 'No limit')
  await expect(cap.getByTestId('cfg-change-focus')).toHaveAttribute('href', '/w/PA/arcs/focus')
  await expect(cap.getByTestId('cfg-limits-link')).toHaveAttribute('href', '/w/PA/admin/workflow?tab=limits')
  await agents.fill('4')
  await expect(cap).toContainText('was: no limit')
  await expect(cap.getByTestId('cfg-changes')).toHaveText('1 change')
  // One card is open at a time: another's Edit waits while this one has changes.
  await expect(page.getByTestId('cfg-edit-labels')).toBeDisabled()
  await expect(cap).toHaveAttribute('data-open', 'true')
  await new AxeBuilder({ page }).include('[data-testid="cfg-cards"]').analyze().then((r) => expect(r.violations).toEqual([]))
  await noSidewaysScroll(page)
  await cap.getByTestId('cfg-save').click()
  await expect(page.getByTestId('cfg-sum-capacity')).toContainText('agents at once: 4')
  // Save gives the focus back to the card's Edit.
  await expect(page.getByTestId('cfg-edit-capacity')).toBeFocused()
  expect(((await read()).config as typeof before).limits?.workspace).toBe(4)
  await page.getByTestId('cfg-edit-capacity').click()
  await cap.getByLabel('Agents at once').fill('')
  await cap.getByTestId('cfg-save').click()
  await expect(page.getByTestId('cfg-sum-capacity')).toContainText('agents at once: no limit')
  const back = (await read()).config as typeof before
  expect(back.limits?.workspace).toBeUndefined()

  // Labels: add one and remove one, then save both.
  await page.getByTestId('cfg-edit-labels').click()
  const labels = page.getByTestId('cfg-card-labels')
  await labels.getByLabel('A new label').fill('security')
  await labels.getByRole('button', { name: 'Add label' }).click()
  await labels.getByRole('button', { name: `Remove ${first}` }).click()
  await expect(labels.locator(`[data-testid="cfg-labels-row"][data-name="${first}"]`)).toContainText('removed when you save')
  await expect(labels.locator('[data-testid="cfg-labels-row"][data-name="security"]')).toContainText('new')
  await expect(labels.getByTestId('cfg-changes')).toHaveText('2 changes')
  await noSidewaysScroll(page)
  await labels.getByRole('button', { name: 'Save labels' }).click()
  await expect(page.getByTestId('cfg-sum-labels')).toBeVisible()
  const saved = ((await read()).config as typeof before).labels
  expect(saved).toEqual([...before.labels.slice(1), 'security'])

  // A label listed twice: said on its row as typed, and after the server's refusal.
  await page.getByTestId('cfg-edit-labels').click()
  await labels.getByLabel('A new label').fill('security')
  await labels.getByLabel('A new label').press('Enter')
  const dup = labels.locator('[data-testid="cfg-labels-row"][data-bad="true"]')
  await expect(dup).toHaveCount(1)
  await expect(dup).toContainText('The label “security” is listed twice. Remove one.')
  await labels.getByRole('button', { name: 'Save labels' }).click()
  await expect(labels.getByTestId('cfg-card-problems')).toHaveText('1 problem; nothing was saved.')
  await expect(dup).toHaveCount(1)
  expect(((await read()).config as typeof before).labels).toEqual(saved)
  await labels.getByRole('button', { name: 'Cancel' }).click()
  await expect(page.getByTestId('cfg-card-labels')).not.toHaveAttribute('data-open', 'true')
  await expect(page.getByTestId('cfg-edit-labels')).toBeFocused()

  // Escape is Cancel: at once with no changes; with changes it asks first, and Escape again keeps editing.
  await page.keyboard.press('Enter')
  await expect(labels.getByLabel('A new label')).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(labels).not.toHaveAttribute('data-open', 'true')
  await expect(page.getByTestId('cfg-edit-labels')).toBeFocused()
  await page.keyboard.press('Enter')
  await labels.getByLabel('A new label').fill('ops')
  await labels.getByLabel('A new label').press('Enter')
  await expect(labels.getByTestId('cfg-changes')).toHaveText('1 change')
  await page.keyboard.press('Escape')
  const ask = labels.getByTestId('cfg-discard')
  await expect(ask).toContainText('Discard your changes?')
  await settled(page)
  await new AxeBuilder({ page }).include('[data-testid="cfg-cards"]').analyze().then((r) => expect(r.violations).toEqual([]))
  await page.keyboard.press('Escape')
  await expect(ask).toHaveCount(0)
  await expect(labels.getByTestId('cfg-changes')).toHaveText('1 change')
  await page.keyboard.press('Escape')
  await ask.getByRole('button', { name: 'Discard' }).click()
  await expect(labels).not.toHaveAttribute('data-open', 'true')
  await expect(page.getByTestId('cfg-edit-labels')).toBeFocused()

  // Edit as JSON: today's editor with Check and Save, and back to the forms.
  await page.getByTestId('cfg-json').click()
  await expect(page).toHaveURL(/#json$/)
  await expect(page.getByLabel('Config (JSON)')).toHaveValue(/"security"/)
  await expect(page.getByRole('button', { name: 'Check' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Save config' })).toBeVisible()
  await noSidewaysScroll(page)
  await page.getByTestId('cfg-back').click()
  await expect(page.getByTestId('cfg-cards')).toBeVisible()
})

test('an admin edits Fields and Findings in their cards; removing a field a state requires is refused on its row', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  type Cfg = { fields: Record<string, unknown>; severities?: string[]; grants?: { finding_decline?: string[] }; workflow: { states: { name: string; label?: string; required_fields?: string[] }[] } }
  const read = async () => want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get') as { config: Cfg; config_version: number }
  const before = (await read()).config
  expect(before.fields.risk).toBeUndefined()

  // Fields: Edit opens the form in place, not the JSON.
  await page.goto('/w/PA/admin/config')
  await page.getByTestId('cfg-edit-fields').click()
  await expect(page).toHaveURL(/#fields$/)
  await expect(page.getByLabel('Config (JSON)')).toHaveCount(0)
  const fields = page.getByTestId('cfg-card-fields')
  await expect(fields.getByTestId('cfg-fields-row')).toHaveCount(Object.keys(before.fields).length)
  await fields.getByLabel('A new field').fill('risk')
  await fields.getByRole('button', { name: 'Add field' }).click()
  await fields.getByLabel('Type of risk').selectOption('enum')
  await fields.getByLabel('Allowed values of risk').fill('low, high')
  await fields.getByLabel('Who writes risk').selectOption('people')
  await expect(fields.locator('[data-testid="cfg-fields-row"][data-name="risk"]')).toContainText('new')
  await expect(fields.getByTestId('cfg-changes')).toHaveText('1 change')
  await new AxeBuilder({ page }).include('[data-testid="cfg-cards"]').analyze().then((r) => expect(r.violations).toEqual([]))
  await noSidewaysScroll(page)
  await fields.getByRole('button', { name: 'Save fields' }).click()
  await expect(page.getByTestId('cfg-sum-fields')).toContainText(`${Object.keys(before.fields).length + 1} fields`)
  expect((await read()).config.fields.risk).toEqual({ type: 'enum', values: ['low', 'high'], writable_by: 'human' })

  // A state requires it, as the workflow editor's Required fields tab sets.
  const c = await read()
  const state = c.config.workflow.states[1].label
  const states = c.config.workflow.states.map((st, i) => (i === 1 ? { ...st, required_fields: [...(st.required_fields ?? []), 'risk'] } : st))
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: c.config_version, config: { ...c.config, workflow: { ...c.config.workflow, states } } }), 200, 'config.change')
  await page.reload()
  await page.getByTestId('cfg-edit-fields').click()
  const risk = fields.locator('[data-testid="cfg-fields-row"][data-name="risk"]')
  await fields.getByRole('button', { name: 'Remove risk' }).click()
  await expect(risk).toContainText('removed when you save')
  await fields.getByRole('button', { name: 'Save fields' }).click()
  await expect(fields.getByTestId('cfg-card-problems')).toHaveText('1 problem; nothing was saved.')
  await expect(risk).toHaveAttribute('data-bad', 'true')
  await expect(risk).toContainText(`Required in the state “${state}”. Take it out of its required fields in the workflow editor first.`)
  await expect(page.getByTestId('cfg-elsewhere')).toHaveCount(0)
  await noSidewaysScroll(page)
  expect((await read()).config.fields.risk).toBeDefined()
  await fields.getByRole('button', { name: 'Undo removing risk' }).click()
  await fields.getByRole('button', { name: 'Cancel' }).click()

  // Findings: the severities reordered, and a role that may decline (no order to set).
  const sevs = before.severities ?? ['blocker', 'major', 'minor', 'nit']
  const [second, last] = sevs.slice(-2)
  await page.getByTestId('cfg-edit-findings').click()
  await expect(page).toHaveURL(/#findings$/)
  const findings = page.getByTestId('cfg-card-findings')
  await findings.getByRole('button', { name: `Move ${last} up` }).click()
  // No one holds lead yet: the picker offers it as typed.
  await pickIn(findings.getByTestId('cfg-decline'), 'role:lead', 'lead')
  expect(await chipValues(findings.getByTestId('cfg-decline'))).toEqual(['role:lead'])
  await expect(findings.getByTestId('cfg-decline').getByRole('button', { name: /^Move / })).toHaveCount(0)
  await expect(findings.getByTestId('cfg-changes')).toHaveText('2 changes')
  await new AxeBuilder({ page }).include('[data-testid="cfg-cards"]').analyze().then((r) => expect(r.violations).toEqual([]))
  await noSidewaysScroll(page)
  await findings.getByRole('button', { name: 'Save findings' }).click()
  // A role that may decline another's finding lowers the floor: Save asks first (R398).
  await expect(page.getByTestId('cfg-floor-confirm')).toContainText('Holders of the role lead may now decline another\'s finding.')
  await page.getByTestId('cfg-floor-save').click()
  await expect(page.getByTestId('cfg-sum-findings')).toContainText('who may decline: lead')
  const after = (await read()).config
  expect(after.severities).toEqual([...sevs.slice(0, -2), last, second])
  expect(after.grants?.finding_decline).toEqual(['lead'])
})

test('an admin edits Decisions and Agents and claims in their cards; a kind no person could answer is refused on its row', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  const read = async () => want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  const before = (await read()).config
  const names = before.decision_kinds.map((k: { name: string }) => k.name)
  const at = names.indexOf('process')

  await page.goto('/w/PA/admin/config')
  // The line fits its card at 1280, as drawn.
  if (test.info().project.name === 'desktop') expect(await page.getByTestId('cfg-sum-decisions').evaluate((e) => e.scrollWidth - e.clientWidth)).toBeLessThanOrEqual(0)
  await page.getByTestId('cfg-edit-decisions').click()
  await expect(page).toHaveURL(/#decisions$/)
  const dec = page.getByTestId('cfg-card-decisions')
  const kind = (name: string) => dec.locator(`[data-testid="cfg-kinds-row"][data-name="${name}"]`)
  await expect(dec.getByTestId('cfg-kinds-row')).toHaveCount(names.length)
  await expect(dec.getByLabel('Who answers process')).toHaveValue('agents')
  await dec.getByLabel('Agents with the role, for process').fill('coordinator, reviewer')
  await dec.getByTestId('others-may-answer').getByRole('switch').click()
  await expect(dec.getByTestId('others-may-answer')).toHaveAttribute('data-on', 'false')
  await expect(dec.getByTestId('cfg-changes')).toHaveText('2 changes')
  await settled(page)
  await new AxeBuilder({ page }).include('[data-testid="cfg-cards"]').analyze().then((r) => expect(r.violations).toEqual([]))
  await noSidewaysScroll(page)
  await dec.getByRole('button', { name: 'Save decisions' }).click()
  // Agents with the role reviewer gain process: Save asks first (R398).
  await expect(page.getByTestId('cfg-floor-confirm')).toContainText('Agents with the role reviewer may now answer process decisions too.')
  await page.getByTestId('cfg-floor-save').click()
  // The whole line says it: the card shows the longest of its lines its width holds, and a shortened one has the whole as its title.
  const sum = page.getByTestId('cfg-sum-decisions')
  await expect.poll(async () => (await sum.getAttribute('title')) ?? (await sum.textContent())).toContain('reviewer: process')
  await expect(sum).toContainText('only the one asked answers')
  // At 1280 the whole line is too long: the card keeps the leading role groups and says how many roles more, not counts only (review 42b S1).
  if (test.info().project.name === 'desktop') await expect(sum).toHaveText(/^6 kinds · owner: reversal, product-direction · .*\d+ more roles? · only the one asked answers$/)
  if (test.info().project.name === 'desktop') expect(await sum.evaluate((e) => e.scrollWidth - e.clientWidth)).toBeLessThanOrEqual(0)
  const saved = (await read()).config
  // Only process changed; each kind's keys the row does not show are kept.
  expect(saved.decision_kinds).toEqual(before.decision_kinds.map((k: { name: string }, i: number) => (i === at ? { ...k, answerable_by: ['human', 'role:coordinator', 'role:reviewer'] } : k)))
  expect(saved.others_may_answer).toBe(false)
  expect(saved.raise_rules).toEqual(before.raise_rules)

  // A role no person holds, on the kind only people answer: refused on its row.
  await page.getByTestId('cfg-edit-decisions').click()
  await dec.getByLabel('People with the role, for reversal').fill('nobody')
  await dec.getByRole('button', { name: 'Save decisions' }).click()
  await expect(dec.getByTestId('cfg-card-problems')).toHaveText('1 problem; nothing was saved.')
  await expect(kind('reversal')).toHaveAttribute('data-bad', 'true')
  await expect(kind('reversal')).toContainText('No human member can answer the human-only kind "reversal": none holds nobody.')
  await expect(page.getByTestId('cfg-elsewhere')).toHaveCount(0)
  await noSidewaysScroll(page)
  expect((await read()).config.decision_kinds).toEqual(saved.decision_kinds)
  await dec.getByRole('button', { name: 'Cancel' }).click()

  // Agents and claims: the rules, the checks, and Assign on claim.
  await page.getByTestId('cfg-edit-agents').click()
  await expect(page).toHaveURL(/#agents$/)
  const agents = page.getByTestId('cfg-card-agents')
  await agents.getByTestId('agent-rules-text').fill('- Read the plan first.\n- Run the tests.')
  await expect(agents).toContainText('39 of 2,000 characters.')
  await agents.getByTestId('agent-checks').selectOption('refuse')
  await agents.getByTestId('assign-on-claim').getByRole('switch').click()
  await expect(agents.getByTestId('cfg-changes')).toHaveText('3 changes')
  await settled(page)
  await new AxeBuilder({ page }).include('[data-testid="cfg-cards"]').analyze().then((r) => expect(r.violations).toEqual([]))
  await noSidewaysScroll(page)
  await agents.getByRole('button', { name: 'Save agents and claims' }).click()
  await expect(page.getByTestId('cfg-sum-agents')).toHaveText('2 agent rules; checks refuse; assign on claim: off')
  const after = (await read()).config
  expect(after).toMatchObject({ agent_rules: '- Read the plan first.\n- Run the tests.', agent_checks: 'refuse', assign_on_claim: false })
  expect(after.decision_kinds).toEqual(saved.decision_kinds)
})

test('removing a kind agents may raise takes it out of the written raise rules too; Undo puts it back; reversal has no Remove', async ({ leadPage: page, lead }) => {
  const read = async () => want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  const cur = await read()
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: cur.config_version, config: { ...cur.config, raise_rules: { agent_default_kind: 'scope', agent_kinds: ['technical', 'process'] } } }), 200, 'config.change')
  await page.goto('/w/PA/admin/config')
  await page.getByTestId('cfg-edit-decisions').click()
  const dec = page.getByTestId('cfg-card-decisions')
  await expect(dec.getByTestId('cfg-raise-technical')).toBeChecked()
  // reversal is required whenever kinds are named: it has no Remove.
  await expect(dec.getByRole('button', { name: 'Remove merge' })).toHaveCount(1)
  await expect(dec.getByRole('button', { name: 'Remove reversal' })).toHaveCount(0)
  await dec.getByRole('button', { name: 'Remove technical' }).click()
  await expect(dec.getByTestId('cfg-raise-technical')).toHaveCount(0)
  await expect(dec.getByTestId('cfg-changes')).toHaveText('2 changes')
  await dec.getByRole('button', { name: 'Undo removing technical' }).click()
  await expect(dec.getByTestId('cfg-raise-technical')).toBeChecked()
  await expect(dec.getByTestId('cfg-changes')).toHaveText('')
  await dec.getByRole('button', { name: 'Remove technical' }).click()
  await dec.getByRole('button', { name: 'Save decisions' }).click()
  await expect(dec).not.toHaveAttribute('data-open', 'true')
  const last = (await read()).config
  expect(last.decision_kinds.map((k: { name: string }) => k.name)).not.toContain('technical')
  expect(last.raise_rules).toEqual({ agent_default_kind: 'scope', agent_kinds: ['process'] })
})

test('Edit as JSON asks first while a card has changes; the JSON’s edits are an open draft (R361)', async ({ leadPage: page }) => {
  await page.goto('/w/PA/admin/config')
  await page.getByTestId('cfg-edit-labels').click()
  const labels = page.getByTestId('cfg-card-labels')
  await labels.getByLabel('A new label').fill('ops')
  await labels.getByRole('button', { name: 'Add label' }).click()
  await expect(labels.getByTestId('cfg-changes')).toHaveText('1 change')

  // Keep editing stays, the focus back on Edit as JSON; Discard opens the JSON.
  await page.getByTestId('cfg-json').click()
  const jask = page.getByTestId('cfg-json-ask')
  await expect(jask).toContainText('Discard your changes to Labels?')
  await expect(page).toHaveURL(/#labels$/)
  await new AxeBuilder({ page }).analyze().then((r) => expect(r.violations).toEqual([]))
  await noSidewaysScroll(page)
  await jask.getByRole('button', { name: 'Keep editing' }).click()
  await expect(jask).toHaveCount(0)
  await expect(labels.getByTestId('cfg-changes')).toHaveText('1 change')
  await expect(page.getByTestId('cfg-json')).toBeFocused()
  // The ask goes with the card's changes: the card cancelled while it asks, another card's change asks nothing until Edit as JSON.
  await page.getByTestId('cfg-json').click()
  await expect(jask).toBeVisible()
  await labels.getByRole('button', { name: 'Cancel' }).click()
  await expect(jask).toHaveCount(0)
  await page.getByTestId('cfg-edit-capacity').click()
  const cap = page.getByTestId('cfg-card-capacity')
  await cap.getByLabel('Agents at once').fill('4')
  await expect(cap.getByTestId('cfg-changes')).toHaveText('1 change')
  await expect(jask).toHaveCount(0)
  await expect(cap.getByLabel('Agents at once')).toBeFocused()
  await page.getByTestId('cfg-json').click()
  await expect(jask).toContainText('Discard your changes to Capacity?')
  await jask.getByRole('button', { name: 'Discard and open the JSON' }).click()
  await expect(page).toHaveURL(/#json$/)
  const area = page.getByLabel('Config (JSON)')
  await expect(area).not.toHaveValue(/"workspace": 4/)

  // Edits in the JSON: a link away asks first, and Keep editing keeps them.
  await area.fill((await area.inputValue()).replace('"labels": [', '"labels": [\n    "secure",'))
  await page.getByTestId('config-workflow').click()
  await expect(page.getByTestId('leave-discard')).toBeVisible()
  await page.getByTestId('leave-discard').getByRole('button', { name: 'Keep editing' }).click()
  await expect(page).toHaveURL(/#json$/)
  await expect(area).toHaveValue(/"secure"/)
  await page.getByRole('button', { name: 'Discard and reload' }).click()
  await expect(area).not.toHaveValue(/"secure"/)
  await page.getByTestId('config-workflow').click()
  await expect(page).toHaveURL(/\/admin\/workflow/)
})

test('a member reads the cards with no Edit, and the JSON read-only', async ({ page, context, baton, lead }) => {
  const pat = await humanOn(lead.web, 'PA', 'pat', 'member', ['owner'])
  await context.addCookies([pat.browserCookie(baton.url)])
  await page.goto('/w/PA/admin/config')
  await expect(page.getByTestId('cfg-cards').locator('h2')).toHaveText(NAMES)
  await expect(page.getByTestId('cfg-sum-labels')).not.toBeEmpty()
  await expect(page.locator('[data-testid^="cfg-edit-"]')).toHaveCount(0)
  // #capacity opens no form for a member.
  await page.goto('/w/PA/admin/config#capacity')
  await expect(page.getByTestId('cfg-card-capacity').getByLabel('Agents at once')).toHaveCount(0)
  await expect(page.getByTestId('cfg-save')).toHaveCount(0)
  await noSidewaysScroll(page)
  // Decisions and Agents and claims open read-only with Show.
  await page.goto('/w/PA/admin/config')
  await page.getByTestId('cfg-show-decisions').click()
  const dec = page.getByTestId('cfg-card-decisions')
  await expect(dec.getByLabel('People with the role, for reversal')).toBeDisabled()
  await expect(dec.getByTestId('others-may-answer')).toContainText('Others may answer: on')
  await expect(dec.getByTestId('cfg-kinds-new')).toHaveCount(0)
  await expect(dec.getByTestId('cfg-save')).toHaveCount(0)
  await noSidewaysScroll(page)
  await dec.getByTestId('cfg-close-decisions').click()
  await page.getByTestId('cfg-show-agents').click()
  const agents = page.getByTestId('cfg-card-agents')
  await expect(agents.getByTestId('agent-rules-text')).not.toBeEditable()
  await expect(agents.getByTestId('agent-checks')).toBeDisabled()
  await expect(agents.getByTestId('assign-on-claim')).toContainText('Assign on claim: on')
  await expect(agents.getByTestId('cfg-save')).toHaveCount(0)
  await page.getByTestId('cfg-json').click()
  await expect(page.getByLabel('Config (JSON)')).not.toBeEditable()
  await expect(page.getByRole('button', { name: 'Save config' })).toHaveCount(0)
})

test('an edit that lowers the human-only floor shows its line on the row, and Save asks first (R398)', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  const read = async () => want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get') as { config: Record<string, any>; config_version: number }
  // merge as strict as process (Required, 24 h), so agents with a role may be given it in one change.
  const c = await read()
  const decision_kinds = c.config.decision_kinds.map((k: { name: string }) => (k.name === 'merge' ? { ...k, ratification: 'required', min_deadline: 86400 } : k))
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { config: { ...c.config, decision_kinds }, expected_version: c.config_version }), 200, 'config.change')

  // Decisions: merge, People only, to agents with the role coordinator.
  await page.goto('/w/PA/admin/config')
  await page.getByTestId('cfg-edit-decisions').click()
  const dec = page.getByTestId('cfg-card-decisions')
  await dec.getByLabel('Who answers merge').selectOption('agents')
  await dec.getByLabel('Agents with the role, for merge').fill('coordinator')
  const line = dec.getByTestId('cfg-floor-merge')
  await expect(line).toHaveText('Agents with the role coordinator may now answer merge decisions. Only people could before.')
  await expect(dec.locator('[data-testid^="cfg-floor"]')).toHaveCount(1)
  await new AxeBuilder({ page }).include('[data-testid="cfg-cards"]').analyze().then((r) => expect(r.violations).toEqual([]))
  await noSidewaysScroll(page)
  await dec.getByRole('button', { name: 'Save decisions' }).click()
  const ask = page.getByTestId('cfg-floor-confirm')
  await expect(ask.getByRole('heading', { name: 'Save decisions?' })).toBeVisible()
  await expect(ask).toContainText('Agents with the role coordinator may now answer merge decisions. Only people could before.')
  // Cancel keeps the draft; nothing is saved.
  await ask.getByRole('button', { name: 'Cancel' }).click()
  await expect(ask).toHaveCount(0)
  await expect(dec.getByTestId('cfg-changes')).toHaveText('1 change')
  await expect(line).toBeVisible()
  expect((await read()).config.decision_kinds.find((k: { name: string }) => k.name === 'merge').answerable_by).toEqual(['human'])
  // Save anyway saves.
  await dec.getByRole('button', { name: 'Save decisions' }).click()
  await ask.getByRole('button', { name: 'Save anyway' }).click()
  await expect(ask).toHaveCount(0)
  await expect(page.getByTestId('cfg-card-decisions')).not.toHaveAttribute('data-open', 'true')
  expect((await read()).config.decision_kinds.find((k: { name: string }) => k.name === 'merge').answerable_by).toContain('role:coordinator')

  // Fields: wont_fix_reason, people only, to Anyone.
  await page.getByTestId('cfg-edit-fields').click()
  const fields = page.getByTestId('cfg-card-fields')
  await fields.getByLabel('Who writes wont_fix_reason').selectOption('anyone')
  await expect(fields.getByTestId('cfg-floor-wont_fix_reason')).toHaveText('Agents may now write wont_fix_reason. Only people could before.')
  await noSidewaysScroll(page)
  await fields.getByRole('button', { name: 'Save fields' }).click()
  await expect(ask.getByRole('heading', { name: 'Save fields?' })).toBeVisible()
  await expect(ask).toContainText('Agents may now write wont_fix_reason. Only people could before.')
  await ask.getByRole('button', { name: 'Cancel' }).click()
  await expect(fields.getByTestId('cfg-changes')).toHaveText('1 change')
  expect((await read()).config.fields.wont_fix_reason.writable_by).toBe('human')
  await fields.getByRole('button', { name: 'Save fields' }).click()
  await ask.getByRole('button', { name: 'Save anyway' }).click()
  await expect(page.getByTestId('cfg-card-fields')).not.toHaveAttribute('data-open', 'true')
  expect((await read()).config.fields.wont_fix_reason.writable_by).toBeUndefined()
})
