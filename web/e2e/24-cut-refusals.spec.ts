// Slice 1 ruling R14: a refusal past its 1.5 KB envelope lists the problems
// that fit and counts the rest under omitted. The UI says how many there
// are in all and shows every one, from the operation the refusal names
// (follow-up review, findings budgets-06 and budgets-07).
import { want } from './support/api'
import { expect, test } from './support/fixtures'
import { pickMove } from './support/ticket'

/** A name of 40 characters, the limit, starting with tag. */
const long = (tag: string) => tag.padEnd(40, 'x')

test('a config with forty problems is titled with all forty and lists each, and Check lists them without saving @desktop', async ({ leadPage: page, lead }) => {
  const got = want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  const bad = structuredClone(got.config)
  for (let i = 0; i < 40; i++) bad.workflow.transitions.push({ from: ['backlog'], to: long(`missing-state-${String(i).padStart(2, '0')}-`) })
  // The server's refusal lists only the problems that fit.
  const refused = await lead.web.call('PUT', '/v1/workspaces/PA/config', { config: bad, expected_version: got.config_version })
  expect(refused.status).toBe(422)
  expect(refused.body.omitted?.violations).toBeGreaterThan(0)
  expect(refused.body.violations.length + refused.body.omitted.violations).toBe(40)

  await page.goto('/w/PA/admin/config#json')
  const area = page.getByLabel('Config (JSON)')
  await expect(area).not.toHaveValue('')
  await area.fill(JSON.stringify(bad, null, 2))
  await page.getByRole('button', { name: 'Save config' }).click()
  const problems = page.getByTestId('config-violations')
  await expect(problems).toContainText('40 problems; nothing was saved.')
  await expect(problems.getByRole('listitem')).toHaveCount(40)
  await expect(problems).toContainText(long('missing-state-39-'))
  await expect(problems).not.toContainText('/v1/')

  // Check runs the same dry run on demand, and saves nothing.
  await page.getByRole('button', { name: 'Check', exact: true }).click()
  const check = page.getByTestId('config-check')
  await expect(check).toContainText('The check found 40 problems; nothing was saved.')
  await expect(check.getByRole('listitem')).toHaveCount(40)
  expect((await lead.web.call('GET', '/v1/workspaces/PA/config')).body.config_version).toBe(got.config_version)
})

test('a move needing thirty fields asks for all thirty, though the refusal lists only some @desktop', async ({ leadPage: page, lead }) => {
  const got = want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  const cfg = structuredClone(got.config)
  const names = Array.from({ length: 30 }, (_, i) => long(`f${String(i).padStart(2, '0')}_`))
  for (const n of names) cfg.fields[n] = { type: 'text' }
  cfg.workflow.states.find((s: { name: string }) => s.name === 'ready').required_fields = names
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { config: cfg, expected_version: got.config_version }), 200, 'config.change')
  const board = want(await lead.web.call('GET', '/v1/workspaces/PA/board'), 200, 'board.get')
  const key = board.columns.find((c: { state: string }) => c.state === 'backlog').cards[0].key
  const version = want(await lead.web.call('GET', `/v1/tickets/${key}`), 200, 'ticket.get').ticket.version
  const refused = await lead.web.call('POST', `/v1/tickets/${key}/transition`, { expected_version: version, to: 'ready' })
  expect(refused.status).toBe(422)
  expect(refused.body.omitted?.violations).toBeGreaterThan(0)

  await page.goto(`/t/${key}`)
  // The header's Move (round 1, R1-19).
  await pickMove(page, key, 'ready')
  const fields = page.getByTestId('missing-fields')
  await expect(fields).toContainText('This move needs 30 more fields:')
  const inputs = fields.getByRole('textbox')
  await expect(inputs).toHaveCount(30)
  for (let i = 0; i < 30; i++) await inputs.nth(i).fill(`filled ${i}`)
  await page.getByRole('dialog').getByRole('button', { name: 'Move to ready' }).click()
  await expect(fields).toBeHidden()
  await expect.poll(async () => (await lead.web.call('GET', `/v1/tickets/${key}`)).body.ticket.state).toBe('ready')
})
