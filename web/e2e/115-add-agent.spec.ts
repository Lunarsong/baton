// Playwright test 115 (R214, BAT-60): adding an agent that already exists
// to a workspace, from the web, as lead (an operator, an admin of each
// workspace). Team's Add agent opens a picker that finds an agent by its
// host; its role and its connection's permissions start as held; left as
// they are, the connection gains the workspace once its powers are
// confirmed (connection.add_workspace); changed, the agent gets a separate
// connection with its code shown once. An agent's row offers Add to a
// workspace…, and a new workspace's second step asks Who works here?.
import { agentOn, connectionPath, enrolAndStart, humanOn, want, type WebClient } from './support/api'
import type { Baton } from './support/server'
import { expect, test } from './support/fixtures'

/** PB and ATLAS beside PA; impl-2 on win-1 in PA; coord-1 on mac-2 in PA and PB, holding decide and propose. */
async function world(lead: WebClient, baton: Baton) {
  for (const [key, name] of [['PB', 'Project B'], ['ATLAS', 'Atlas']]) want(await lead.call('POST', '/v1/workspaces', { key, name, admin: 'lead' }), 201, `workspace.create ${key}`)
  const impl = await agentOn(lead, 'PA', 'impl-2', 'win-1', 'implementer')
  want(await lead.call('POST', '/v1/agents', { handle: 'coord-1' }), 201, 'agent.create')
  for (const ws of ['PA', 'PB']) want(await lead.call('POST', `/v1/workspaces/${ws}/members`, { handle: 'coord-1', access: 'agent', roles: ['coordinator'] }), 201, `member.add ${ws}`)
  const added = want(
    await lead.call('POST', '/v1/agents/coord-1/connections', { host_label: 'mac-2', workspaces: ['PA', 'PB'], scopes: ['read', 'write', 'decide', 'propose'], confirm: ['decide', 'propose'], responsible: 'lead' }),
    201,
    'connection.add',
  )
  const coord = await enrolAndStart(baton, added.enrolment_code, 'mac-2', { PA: 'coordinator', PB: 'coordinator' })
  return { impl, coord }
}

test('Add agent finds coord-1 by its host, starts its ticks as held, and its connection gains ATLAS once decide and propose are confirmed', async ({ leadPage: page, lead, baton }) => {
  const { coord } = await world(lead.web, baton)
  await page.goto('/team?ws=ATLAS')
  await page.getByRole('button', { name: 'Add agent', exact: true }).click()
  const dialog = page.getByTestId('add-agent')
  await expect(dialog.getByRole('heading', { name: 'Add agents to Atlas', exact: true })).toBeVisible()
  // Every agent lead may see, with its workspaces and hosts, and A new agent… last.
  const rows = dialog.getByTestId('agent-picker-row')
  await expect(rows).toHaveText([/^C1coord-1in PA and PB · on mac-2$/, /^I2impl-2in PA · on win-1$/, /^A new agent…/])
  // The server filters by host; Space ticks the active row.
  await dialog.getByTestId('agent-picker-search').fill('MAC')
  await expect(rows).toHaveText([/^C1coord-1/, /^A new agent named “MAC”…/])
  await dialog.getByTestId('agent-picker-search').press('Space')
  await expect(dialog.locator('[data-agent="coord-1"][role="option"]')).toHaveAttribute('aria-selected', 'true')
  await expect(dialog.getByTestId('agent-picker-count')).toHaveText('1 agent matches “MAC”, 1 ticked')
  await dialog.getByTestId('add-agent-next').click()
  await expect(dialog.getByRole('heading', { name: 'Add coord-1 to Atlas', exact: true })).toBeVisible()

  // Its role as it holds it elsewhere; every permission mac-2 holds, ticked.
  const part = dialog.locator('[data-testid="add-agent-join"][data-agent="coord-1"]')
  await expect(part).toHaveAttribute('data-way', 'extend')
  await expect(part.getByLabel('Role in Atlas', { exact: true })).toHaveValue('coordinator')
  await expect(part).toContainText('mac-2, its one connection, which holds PA and PB')
  for (const p of ['read', 'write', 'decide', 'propose']) await expect(part.getByRole('checkbox', { name: p, exact: true })).toBeChecked()
  for (const p of ['attach', 'provision']) await expect(part.getByRole('checkbox', { name: p, exact: true })).not.toBeChecked()
  await expect(part.getByTestId('add-agent-way')).toHaveText('Left as they are, so mac-2’s connection gains Atlas, and its permissions apply there too.')
  // Changed, it would be a separate connection; ticked again, the one it has.
  await part.getByRole('checkbox', { name: 'propose', exact: true }).uncheck()
  await expect(part).toHaveAttribute('data-way', 'separate')
  await expect(part.getByLabel('Its host label')).toHaveValue('mac-2-atlas')
  await expect(part.getByTestId('add-agent-way')).toContainText('Changed, so coord-1 gets a separate connection for Atlas with these permissions: a connection’s permissions apply in every workspace it holds, and mac-2’s stay as they are.')
  await part.getByRole('checkbox', { name: 'propose', exact: true }).check()
  await expect(part).toHaveAttribute('data-way', 'extend')

  // Add asks once for the powers that now apply in ATLAS too, and sends them as confirm.
  await dialog.getByTestId('add-agent-add').click()
  await expect(dialog.getByTestId('permission-confirm')).toContainText('Give coord-1 these permissions?')
  await expect(dialog.getByTestId('permission-confirm')).toContainText('They apply in Atlas too.')
  const sent = page.waitForRequest((r) => r.method() === 'POST' && new URL(r.url()).pathname === connectionPath('coord-1', coord.connectionId, '/workspaces'))
  await dialog.getByTestId('permission-confirm-give').click()
  const body = (await sent).postDataJSON()
  expect(body).toMatchObject({ workspace: 'ATLAS', roles: ['coordinator'], confirm: ['decide', 'propose'], expected_version: expect.any(Number) })
  await expect(dialog).toBeHidden()
  await expect(page.getByText('coord-1 is in ATLAS.')).toBeVisible()
  // One connection, now holding ATLAS; coord-1 a member of ATLAS; its row on Team, opened.
  expect(want(await lead.web.call('GET', connectionPath('coord-1', coord.connectionId)), 200, 'connection.get').connection.workspaces.sort()).toEqual(['ATLAS', 'PA', 'PB'])
  expect(want(await lead.web.call('GET', '/v1/workspaces/ATLAS/members/coord-1'), 200, 'member.get').member.roles).toEqual(['coordinator'])
  await expect(page.locator('[data-testid="team-connections"][data-agent="coord-1"]').getByTestId('connection')).toHaveCount(1)
})

test('changed permissions give coord-1 a separate connection for ATLAS, its code shown once, and mac-2 keeps its own @desktop', async ({ leadPage: page, lead, baton }) => {
  const { coord } = await world(lead.web, baton)
  await page.goto('/team?ws=ATLAS')
  await page.getByRole('button', { name: 'Add agent', exact: true }).click()
  const dialog = page.getByTestId('add-agent')
  await dialog.locator('[data-agent="coord-1"][role="option"]').click()
  await dialog.getByTestId('add-agent-next').click()
  const part = dialog.locator('[data-testid="add-agent-join"][data-agent="coord-1"]')
  await part.getByRole('checkbox', { name: 'decide', exact: true }).uncheck()
  await part.getByRole('checkbox', { name: 'propose', exact: true }).uncheck()
  await expect(part).toHaveAttribute('data-way', 'separate')
  // Only read and write: nothing to confirm.
  await dialog.getByTestId('add-agent-add').click()
  const code = page.getByRole('dialog', { name: 'Enrol mac-2-atlas' })
  await expect(code).toBeVisible()
  await expect(code.getByTestId('enrolment-code')).toBeVisible()
  await expect(code.getByTestId('enroll-command')).toBeVisible()
  const conns = want(await lead.web.call('GET', '/v1/connections?agent=coord-1'), 200, 'connection.list').connections
  expect(conns.map((c: { host_label: string; workspaces: string[]; scopes: string[] }) => [c.host_label, [...c.workspaces].sort(), [...c.scopes].sort()]).sort()).toEqual([
    ['mac-2', ['PA', 'PB'], ['decide', 'propose', 'read', 'write']],
    ['mac-2-atlas', ['ATLAS'], ['read', 'write']],
  ])
  expect(want(await lead.web.call('GET', connectionPath('coord-1', coord.connectionId)), 200, 'connection.get').connection.workspaces.sort()).toEqual(['PA', 'PB'])
})

test("an agent's row offers Add to a workspace…, the workspaces it is not in, and its connection gains the one chosen @desktop", async ({ leadPage: page, lead, baton }) => {
  const { impl } = await world(lead.web, baton)
  await page.goto('/team?open=impl-2')
  await page.getByRole('button', { name: 'Add impl-2 to a workspace…' }).click()
  const dialog = page.getByTestId('add-agent')
  await expect(dialog.getByRole('heading', { name: 'Add impl-2 to a workspace' })).toBeVisible()
  const ws = dialog.getByLabel('Workspace')
  await expect(ws.locator('option')).toHaveText(['ATLAS · Atlas', 'BASIC · Basic', 'PB · Project B'])
  await ws.selectOption('PB')
  const part = dialog.locator('[data-testid="add-agent-join"][data-agent="impl-2"]')
  await expect(part).toHaveAttribute('data-way', 'extend')
  await expect(part.getByLabel('Role in Project B')).toHaveValue('implementer')
  await dialog.getByRole('button', { name: 'Add to Project B' }).click()
  await expect(dialog).toBeHidden()
  expect(want(await lead.web.call('GET', connectionPath('impl-2', impl.connectionId)), 200, 'connection.get').connection.workspaces.sort()).toEqual(['PA', 'PB'])
})

test("an admin of ATLAS who is only a member of PA adds coord-1 from its row: no connection of its they can see, so a separate one, the dialog saying so @desktop", async ({ page, context, lead, baton }) => {
  await world(lead.web, baton)
  const erin = await humanOn(lead.web, 'PA', 'erin', 'member')
  want(await lead.web.call('POST', '/v1/workspaces/ATLAS/members', { handle: 'erin', access: 'admin' }), 201, 'member.add ATLAS')
  await context.addCookies([erin.browserCookie(baton.url)])
  await page.goto('/team?open=coord-1')
  await page.getByRole('button', { name: 'Add coord-1 to a workspace…' }).click()
  const dialog = page.getByTestId('add-agent')
  await expect(dialog.getByRole('heading', { name: 'Add coord-1 to a workspace' })).toBeVisible()
  await expect(dialog.getByLabel('Workspace').locator('option')).toHaveText(['ATLAS · Atlas'])
  const part = dialog.locator('[data-testid="add-agent-join"][data-agent="coord-1"]')
  await expect(part).toHaveAttribute('data-way', 'separate')
  await expect(part.getByTestId('add-agent-none')).toHaveText('No connection of coord-1’s you can see can hold Atlas; it gets a separate connection here.')
  await expect(part.getByTestId('add-agent-way')).toHaveText('coord-1 gets a separate connection for Atlas with these permissions.')
  // With no role of coord-1's in sight, the role starts on Atlas's default role for new agents.
  await expect(part.getByLabel('Role in Atlas', { exact: true })).toHaveValue('implementer')
  await part.getByLabel('Role in Atlas', { exact: true }).fill('coordinator')
  await dialog.getByRole('button', { name: 'Add to Atlas' }).click()
  await expect(page.getByRole('dialog', { name: 'Enrol coord-1-atlas' })).toBeVisible()
  // mac-2's connection stays as it was; a separate one, to be enrolled, holds ATLAS.
  const conns = want(await lead.web.call('GET', '/v1/connections?agent=coord-1'), 200, 'connection.list').connections
  expect(conns.map((c: { host_label: string; workspaces: string[] }) => [c.host_label, [...c.workspaces].sort()]).sort()).toEqual([
    ['coord-1-atlas', ['ATLAS']],
    ['mac-2', ['PA', 'PB']],
  ])
})

test('creating a workspace asks Who works here?, with the same picker and Skip @desktop', async ({ leadPage: page, lead, baton }) => {
  const { impl } = await world(lead.web, baton)
  await page.goto('/admin')
  await page.getByRole('button', { name: 'Create workspace' }).click()
  const create = page.getByRole('dialog', { name: 'Create a workspace' })
  await create.getByLabel('Key').fill('BOLT')
  await create.getByLabel('Name').fill('Bolt')
  await create.getByRole('button', { name: 'Create' }).click()
  const who = page.getByTestId('add-agent')
  await expect(who.getByRole('heading', { name: 'Who works in Bolt?' })).toBeVisible()
  await expect(who).toContainText('Step 2 of 2')
  await expect(who.getByRole('button', { name: 'Skip' })).toBeVisible()
  await who.locator('[data-agent="impl-2"][role="option"]').click()
  await who.getByTestId('add-agent-next').click()
  await who.getByTestId('add-agent-add').click()
  await expect(who).toBeHidden()
  expect(want(await lead.web.call('GET', connectionPath('impl-2', impl.connectionId)), 200, 'connection.get').connection.workspaces.sort()).toEqual(['BOLT', 'PA'])
})
