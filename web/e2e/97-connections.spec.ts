// Playwright test 97 (R113a; R95(a)): an agent's connections on Team and
// Server admin, as lead, an operator. Add agent's A new agent… makes the agent
// (agent.create) and adds its connection under its path, and the
// confirmation of decide is sent as confirm; the connection enrols through
// the API; Details lists its session; propose is added, confirmed, and sent
// as confirm; Disconnect revokes it. A proposal that gives another agent's
// connection decide is approved on /p/:key, its card saying what decide
// lets the agent do, and the approval sends confirm. Server admin disables
// and enables an agent through agent.update, and issues a person's reset
// link through person.reset_link.
import type { Page, Request } from '@playwright/test'
import { agentOn, connectionPath, enrolAndStart, humanOn, want } from './support/api'
import { propose, proposal } from './support/approve'
import { undoWindow } from './support/decision'
import { expect, test } from './support/fixtures'
import { openEnrol } from './support/team'

/** The next request the page sends with this method to this path. */
function sent(page: Page, method: string, path: string): Promise<Request> {
  return page.waitForRequest((r) => r.method() === method && new URL(r.url()).pathname === path)
}

test('Enrol an agent sends confirm for decide; Edit permissions confirms propose; Disconnect revokes the connection @desktop', async ({ leadPage: page, lead, baton }) => {
  test.setTimeout(90_000)
  await page.goto('/team?ws=PA&chip=agents&open=all')
  const add = await openEnrol(page)
  await add.getByLabel('Agent', { exact: true }).selectOption({ label: 'Another agent, not in PA yet…' })
  await add.getByLabel("Agent's handle").fill('impl-7')
  await add.getByLabel('Role').fill('implementer')
  await add.getByLabel('Host label').fill('box-c')
  await add.getByRole('checkbox', { name: 'decide', exact: true }).check()
  await add.getByRole('button', { name: 'Add connection' }).click()
  // Adding decide asks once, in words, before anything is sent.
  await expect(add.getByTestId('permission-confirm')).toContainText('impl-7 may answer the decisions its roles cover.')
  const created = sent(page, 'POST', '/v1/agents')
  const connected = sent(page, 'POST', '/v1/agents/impl-7/connections')
  await add.getByTestId('permission-confirm-give').click()
  expect((await created).postDataJSON()).toMatchObject({ handle: 'impl-7' })
  const body = (await connected).postDataJSON()
  expect(body).toMatchObject({ host_label: 'box-c', workspaces: ['PA'], scopes: ['read', 'write', 'attach', 'decide'], confirm: ['decide'], responsible: 'lead' })
  expect(body).not.toHaveProperty('agent')

  const shown = page.getByRole('dialog', { name: 'Enrol box-c' })
  const code = (await shown.getByTestId('enrolment-code').textContent())?.trim() ?? ''
  await shown.getByRole('button', { name: 'Done' }).click()
  const impl = await enrolAndStart(baton, code, 'box-c', { PA: 'implementer' })
  expect(impl.connectionId).toMatch(/^c_/)

  const connection = page.locator('[data-testid="connection"][data-host="box-c"]')
  await expect(connection.getByTestId('connection-status')).toHaveText(/in use now|not in use/, { timeout: 8000 })
  // The poll that saw it enrolled may predate its session: read the row again.
  await page.reload()
  await expect(connection.locator('[data-scope="decide"][data-held]')).toBeVisible()
  await connection.getByRole('button', { name: 'Details' }).click()
  await expect(connection.getByTestId('live-session')).toHaveCount(1)

  // Adding propose confirms once, at Save, and Save sends it as confirm.
  await connection.getByTestId('connection-rescope').click()
  const dialog = page.getByRole('dialog', { name: 'Permissions of box-c' })
  await dialog.getByRole('checkbox', { name: 'propose', exact: true }).check()
  await dialog.getByTestId('rescope-save').click()
  await expect(dialog.getByTestId('permission-confirm')).toContainText('impl-7 may put admin changes in front of humans to approve.')
  const updated = sent(page, 'PATCH', connectionPath('impl-7', impl.connectionId))
  await dialog.getByRole('button', { name: 'Give these permissions' }).click()
  expect((await updated).postDataJSON()).toMatchObject({ scopes: ['read', 'write', 'attach', 'decide', 'propose'], confirm: ['propose'] })
  await expect(dialog).toBeHidden({ timeout: 10_000 })
  expect(want(await lead.web.call('GET', connectionPath('impl-7', impl.connectionId)), 200, 'connection.get').connection.scopes).toEqual(['attach', 'decide', 'propose', 'read', 'write'])

  // Disconnect: the revoke goes to the connection's own path.
  const revoked = sent(page, 'POST', connectionPath('impl-7', impl.connectionId, '/revoke'))
  await connection.getByRole('button', { name: 'Disconnect box-c' }).click()
  const revoke = page.getByRole('dialog', { name: 'Disconnect box-c' })
  await revoke.getByLabel('Reason').fill('The host was replaced')
  await revoke.getByRole('button', { name: 'Disconnect' }).click()
  expect((await revoked).postDataJSON()).toMatchObject({ reason: 'The host was replaced' })
  await expect(connection.getByTestId('connection-status')).toContainText('revoked just now: The host was replaced')
  const after = await impl.session.call('GET', '/v1/tickets/PA-1')
  expect(after.status).toBe(401)
  expect(after.body.end_reason).toBe('connection_revoked')
})

test('a proposal that gives a connection decide says what decide allows, and its approval sends confirm @desktop', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 1_000)
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'propose'])
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const conn = want(await lead.web.call('GET', connectionPath('impl-1', impl.connectionId)), 200, 'connection.get').connection
  const key = await propose(coord.session, 'PA', 'connection.update', { expected_version: conn.version, scopes: ['read', 'write', 'decide'] }, { handle: 'impl-1', id: impl.connectionId }, 'impl-1 answers technical decisions on box-a.')

  await page.goto(`/p/${key}`)
  const card = page.getByTestId('proposal-card')
  await expect(card).toHaveAttribute('data-state', 'pending')
  // The change in a few words, the agent named by its path; who asks, why it waits and what approving does under it.
  await expect(page.getByTestId('proposal-what')).toHaveText('Change box-a (impl-1)’s permissions')
  await expect(card.getByTestId('proposal-why')).toHaveText(
    'coord-1, an agent, asks for this. An agent’s change to a connection’s permissions waits for an admin of every workspace it reaches, a person who runs this server, or an agent allowed to approve. Approving gives it the new permissions at once, in the session it is in.',
  )
  const decide = card.getByTestId('proposal-permissions').locator('[data-scope="decide"]')
  await expect(decide).toContainText('new')
  await expect(decide).toContainText('impl-1 may answer the decisions its roles cover. Decisions only humans may answer stay refused.')

  const approved = sent(page, 'PATCH', connectionPath('impl-1', impl.connectionId))
  await page.getByTestId('proposal-send-bar').getByTestId('send').click()
  expect((await approved).postDataJSON()).toMatchObject({ proposal: key, scopes: ['read', 'write', 'decide'], confirm: ['decide'] })
  await expect(card.getByTestId('proposal-approved')).toContainText('Approved by lead', { timeout: 10_000 })
  expect((await proposal(lead.web, key)).state).toBe('approved')
  expect(want(await lead.web.call('GET', connectionPath('impl-1', impl.connectionId)), 200, 'connection.get').connection.scopes).toEqual(['decide', 'read', 'write'])
})

test('Server admin disables and enables an agent through agent.update, and issues a person’s reset link through person.reset_link @desktop', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  await humanOn(lead.web, 'PA', 'dev-1', 'member')
  await page.goto('/admin')
  const row = (handle: string) => page.getByRole('row').filter({ has: page.getByText(handle, { exact: true }) })
  await expect(row('impl-1').locator('td[data-label="Kind"]')).toHaveText('agent')
  await expect(row('dev-1').locator('td[data-label="Kind"]')).toHaveText('human')
  // An agent has no operator flag and no password.
  await expect(row('impl-1').getByRole('button', { name: /operator/ })).toHaveCount(0)
  await expect(row('impl-1').getByRole('button', { name: /reset link/i })).toHaveCount(0)

  const disabled = sent(page, 'PATCH', '/v1/agents/impl-1')
  await row('impl-1').getByRole('button', { name: 'Disable' }).click()
  expect((await disabled).postDataJSON()).toMatchObject({ disabled: true })
  await expect(row('impl-1')).toContainText('disabled')
  expect((await impl.session.call('GET', '/v1/tickets/PA-1')).body.end_reason).toBe('actor_disabled')
  const enabled = sent(page, 'PATCH', '/v1/agents/impl-1')
  await row('impl-1').getByRole('button', { name: 'Enable' }).click()
  expect((await enabled).postDataJSON()).toMatchObject({ disabled: false })
  await expect(row('impl-1')).not.toContainText('disabled')

  const reset = sent(page, 'POST', '/v1/people/dev-1/reset-link')
  await row('dev-1').getByRole('button', { name: /reset link/i }).click()
  await reset
  const shown = page.getByRole('dialog', { name: 'Password reset link for dev-1' })
  await expect(shown.getByTestId('person-link')).toContainText('/reset#bt_')
})
