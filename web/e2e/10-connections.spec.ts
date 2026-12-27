// Playwright test 10 (plan section 9): add a connection, see the code once,
// enrol through the API, see "enrolled"; lead confirms it under /me;
// disconnect it, and its session ends. The page is Team, scoped to PA, with
// the agents' connections open (ruling R102). On the account page a revoked
// connection is then under Revoked, never under Confirmed, whether it was
// confirmed first or not, and is never offered for confirmation.
import { enrolAndStart, want } from './support/api'
import { expect, test } from './support/fixtures'
import { openEnrol } from './support/team'

test('adds a connection, shows its code once, confirms and revokes it', async ({ leadPage: page, lead, baton }) => {
  want(await lead.web.call('POST', '/v1/agents', { handle: 'impl-1' }), 201, 'agent.create')
  want(await lead.web.call('POST', '/v1/workspaces/PA/members', { handle: 'impl-1', access: 'agent', roles: ['implementer'] }), 201, 'member.add')

  await page.goto('/team?ws=PA&chip=agents&open=all')
  // The page's name is its heading; its scope, PA, is the line under it (round 1, R1-10).
  await expect(page.getByRole('heading', { name: 'Team', exact: true })).toBeVisible()
  await expect(page.getByTestId('page-sub')).toContainText('PA · Project A')
  const add = await openEnrol(page)
  // It opens on a new agent; impl-1, which PA has, is chosen instead.
  await expect(add.getByLabel('Agent', { exact: true })).toHaveValue('*other')
  await add.getByLabel('Agent', { exact: true }).selectOption('impl-1')
  await add.getByLabel('Host label').fill('box-a')
  await expect(add.getByLabel('Responsible human')).toHaveValue('lead')
  await add.getByRole('button', { name: 'Add connection' }).click()

  // The code, the command and a countdown, shown once.
  const shown = page.getByRole('dialog', { name: 'Enrol box-a' })
  await expect(shown).toBeVisible()
  const code = (await shown.getByTestId('enrolment-code').textContent())?.trim() ?? ''
  expect(code).toMatch(/^bt_e_cr_[0-9A-Z]{26}_[0-9A-Z]{26}$/)
  await expect(shown.getByTestId('enroll-command')).toHaveText(`baton enroll --server ${baton.apiUrl} --code ${code} --host-label box-a`)
  await expect(shown.getByTestId('code-countdown')).toContainText(/expires in 1[45]:\d\d/)
  await shown.getByRole('button', { name: 'Done' }).click()
  await expect(shown).toBeHidden()

  // Not shown again, even after a reload: the connection waits for enrolment.
  const connection = page.locator('[data-testid="connection"][data-host="box-a"]')
  await expect(connection.getByTestId('connection-status')).toContainText('waiting for enrolment, code expires in 15 min')
  await expect(connection).toContainText('not confirmed')
  await page.reload()
  await expect(connection.getByTestId('connection-status')).toContainText('waiting for enrolment')
  expect(await page.content()).not.toContain(code)

  // Enrol through the API with the code shown, and start a session: the page sees both.
  const impl = await enrolAndStart(baton, code, 'box-a', { PA: 'implementer' })
  want(await impl.session.call('GET', '/v1/tickets/PA-1'), 200, 'ticket.get')
  await expect(connection.getByTestId('connection-status')).toHaveText(/in use now|not in use/, { timeout: 8000 })
  await page.reload()
  // The card says it is in use and when it was last seen;
  // Details (connection.get) says from where, and lists the sessions.
  await expect(connection.getByTestId('connection-last-use')).toContainText('just now')
  await expect(connection.getByTestId('connection-status')).toHaveText('in use now')
  await connection.getByRole('button', { name: 'Details' }).click()
  await expect(connection).toContainText('1 live session')
  await expect(connection.getByTestId('connection-used-from')).toContainText('from 127.0.0.1')
  await expect(connection.getByTestId('live-session')).toHaveCount(1)
  await expect(connection.getByTestId('live-session')).toContainText(`s_…${impl.sessionId.slice(-4)}`)
  // Where its token works from, in plain words (round 3, R3-60).
  await expect(connection.getByRole('definition').filter({ hasText: 'the same network (/24 or /64)' })).toBeVisible()

  // lead, the responsible human, confirms it under /me.
  await page.goto('/me')
  const mine = page.locator('[data-testid="my-connection"][data-host="box-a"]')
  await expect(mine).toContainText('box-a for impl-1 in PA')
  await mine.getByRole('button', { name: 'Confirm' }).click()
  await expect(mine).toContainText('confirmed')
  await expect(mine.getByRole('button', { name: 'Confirm' })).toHaveCount(0)

  // Disconnect it: its session ends, and the agent's next call is refused.
  await page.goto('/team?ws=PA&chip=agents&open=all')
  await expect(connection).not.toContainText('not confirmed')
  await connection.getByRole('button', { name: 'Details' }).click()
  await expect(connection).toContainText('lead · confirmed')
  await connection.getByRole('button', { name: 'Disconnect box-a' }).click()
  const revoke = page.getByRole('dialog', { name: 'Disconnect box-a' })
  await revoke.getByLabel('Reason').fill('The laptop was replaced')
  await revoke.getByRole('button', { name: 'Disconnect' }).click()
  await expect(revoke).toBeHidden()
  await expect(connection.getByTestId('connection-status')).toContainText('revoked just now: The laptop was replaced')
  await expect(connection.getByTestId('live-session')).toHaveCount(0)

  const after = await impl.session.call('GET', '/v1/tickets/PA-1')
  expect(after.status).toBe(401)
  expect(after.body.code).toBe('session_ended')
  expect(after.body.end_reason).toBe('connection_revoked')
  const again = await impl.connection.call('POST', '/v1/sessions', { acting_roles: { PA: 'implementer' }, install_id: impl.installId, host_label: 'box-a', client_version: '0.1.0' })
  expect(again.status).toBe(401)
  expect(again.body.code).toBe('token_revoked')

  // A second connection, enrolled and revoked before lead confirmed it.
  const added = want(await lead.web.call('POST', '/v1/agents/impl-1/connections', { host_label: 'box-b', workspaces: ['PA'], scopes: ['read'], responsible: 'lead' }), 201, 'connection.add')
  const other = await enrolAndStart(baton, added.enrolment_code, 'box-b', { PA: 'implementer' })
  want(await lead.web.call('POST', `/v1/agents/impl-1/connections/${other.connectionId}/revoke`, { reason: 'Never used' }), 200, 'connection.revoke')

  // Both are under Revoked on the account page, each saying so, neither
  // under Confirmed nor offered for confirmation.
  await page.goto('/me')
  const revoked = page.getByTestId('my-connections-revoked')
  await expect(revoked.getByRole('heading', { name: /^Revoked/ })).toBeVisible()
  for (const host of ['box-a', 'box-b']) {
    const r = revoked.locator(`[data-testid="my-connection"][data-host="${host}"]`)
    await expect(r).toContainText('revoked just now')
    await expect(r.getByRole('button', { name: 'Confirm' })).toHaveCount(0)
  }
  await expect(page.getByTestId('my-connections-confirmed')).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Confirm' })).toHaveCount(0)
})

// BAT-22, BAT-265: until the dialog's agent list arrives, Add connection says
// the agents are loading and cannot be pressed: a press then sends nothing,
// and once they arrive it adds the connection to the agent the dialog shows.
test('Add connection waits for the agents, and adds the connection only when pressed with one shown', async ({ leadPage: page, lead }) => {
  want(await lead.web.call('POST', '/v1/agents', { handle: 'impl-1' }), 201, 'agent.create')
  for (const ws of ['PA', 'BASIC']) want(await lead.web.call('POST', `/v1/workspaces/${ws}/members`, { handle: 'impl-1', access: 'agent', roles: ['implementer'] }), 201, 'member.add')

  // All workspaces: the dialog reads its first workspace's members, BASIC's,
  // itself, and they are held from the moment it opens until after the press.
  await page.goto('/team')
  await expect(page.getByRole('button', { name: 'Add agent', exact: true })).toBeVisible()
  let hold = false
  let release = () => {}
  const held = new Promise<void>((r) => (release = r))
  await page.route(/\/v1\/workspaces\/BASIC\/members(\?|$)/, async (route) => {
    if (hold) await held
    await route.continue()
  })
  hold = true
  const add = await openEnrol(page)
  await expect(add.getByLabel('Workspace')).toHaveValue('BASIC')
  // An agent chosen in PA is not kept for BASIC: none is on show there until its members arrive.
  await add.getByLabel('Workspace').selectOption('PA')
  await add.getByLabel('Agent', { exact: true }).selectOption('impl-1')
  await add.getByLabel('Workspace').selectOption('BASIC')
  await add.getByLabel('Host label').fill('box-a')
  const press = add.getByRole('button', { name: 'Add connection' })
  await expect(press).toHaveAccessibleDescription('Loading the members of BASIC…')
  await expect(add.getByLabel('Agent', { exact: true })).toHaveValue('')
  const sent: string[] = []
  page.on('request', (r) => r.method() !== 'GET' && sent.push(r.url()))
  await press.click({ force: true })
  await add.getByLabel('Host label').press('Enter')

  release()
  await expect(add.getByLabel('Agent', { exact: true })).toHaveValue('impl-1')
  await expect(press).not.toHaveAttribute('aria-disabled')
  expect(sent).toEqual([])
  await press.click()
  const shown = page.getByRole('dialog', { name: 'Enrol box-a' })
  await expect(shown).toBeVisible()
  await expect(shown.getByTestId('enroll-command')).toContainText('--host-label box-a')
  const listed = want(await lead.web.call('GET', '/v1/connections?workspace=BASIC'), 200, 'connection.list')
  expect(listed.connections.map((c: { agent: string; host_label: string }) => `${c.agent} ${c.host_label}`)).toEqual(['impl-1 box-a'])
})
