// Slice 1 ruling R14: a list row over its 360-byte budget at the write
// limits is cut and says truncated, with a count beside each list it
// shortened; the UI shows that count and a way to see the row whole, and
// pages through a list to its end.
import { agentOn, want } from './support/api'
import { expect, test } from './support/fixtures'

/** Twenty role labels of 40 characters: the write limits. */
const roles = Array.from({ length: 20 }, (_, i) => `r${String(i).padStart(2, '0')}-`.padEnd(40, 'x'))

test('a member row cut to its budget shows how many roles it left out, and all of them on request @desktop', async ({ leadPage: page, lead }) => {
  want(await lead.web.call('POST', '/v1/agents', { handle: 'many-roles', display_name: 'Many roles' }), 201, 'agent.create')
  want(await lead.web.call('POST', '/v1/workspaces/PA/members', { handle: 'many-roles', access: 'agent', roles }), 201, 'member.add')
  const listed = (await lead.web.call('GET', '/v1/workspaces/PA/members')).body.members.find((m: { handle: string }) => m.handle === 'many-roles')
  expect(listed.truncated).toBe(true)
  expect(listed.roles_count).toBe(20)
  const more = 20 - listed.roles.length

  // The row's chip counts every role; the opened row lists them, and the rest on request.
  await page.goto('/team?ws=PA&open=many-roles')
  await expect(page.locator('[data-testid="team-row"][data-row="many-roles"] td[data-label="Access"]')).toHaveText(`PA ${roles[0]} +19`)
  const row = page.locator('[data-testid="team-detail"][data-row="many-roles"] [data-testid="team-membership"]')
  await expect(row.getByRole('button', { name: `+${more} more` })).toBeVisible()
  await expect(row).not.toContainText(roles[19])
  await row.getByRole('button', { name: `+${more} more` }).click()
  await expect(row).toContainText(roles[19])
  await expect(row.getByTestId('show-whole')).toHaveCount(0)

  // Editing starts from every role, not the cut row's.
  await page.reload()
  await row.getByRole('button', { name: 'Edit many-roles in PA' }).click()
  await expect(page.getByRole('dialog', { name: 'Edit many-roles' }).getByLabel('Roles')).toHaveValue(roles.join(', '))
})

test('a workspace card cut to its budget shows how many roles it left out, and all of them on request', async ({ leadPage: page, lead }) => {
  const m = want(await lead.web.call('GET', '/v1/workspaces/PA/members/lead'), 200, 'member.get').member
  // lead keeps owner: slice 2b refuses a change that leaves no human able to
  // answer the humans-only kinds that need it (ruling 11).
  const leadRoles = ['owner', ...roles.slice(0, 19)]
  want(await lead.web.call('PATCH', '/v1/workspaces/PA/members/lead', { expected_version: m.version, roles: leadRoles }), 200, 'member.update')

  await page.goto('/workspaces')
  const card = page.getByRole('listitem').filter({ has: page.getByText('Project A') })
  const more = card.getByTestId('show-whole')
  await expect(more).toHaveText(/^\+\d+ more/)
  await expect(card).not.toContainText(roles[18])
  await more.click()
  await expect(card).toContainText(roles[18])
})

/** An 80-character display name or label in a three-byte script: 240 bytes, more than a row holds beside the rest. */
const wide = (tag: string) => tag + '漢'.repeat(80 - tag.length)
/** An 80-character display name in a four-byte script: 308 bytes, more than an agent's row holds beside a 40-character handle. */
const wider = (tag: string) => tag + '𝔸'.repeat(80 - tag.length)

test('an agent and a token cut to their rows show whole on request @desktop', async ({ leadPage: page, lead }) => {
  const handle = 'wide-name-'.padEnd(40, 'x')
  want(await lead.web.call('POST', '/v1/agents', { handle, display_name: wider('Wide') }), 201, 'agent.create')
  await page.goto('/admin')
  const row = page.getByRole('row').filter({ has: page.getByText(handle, { exact: true }) })
  await expect(row).not.toContainText(wider('Wide'))
  await row.getByRole('button', { name: /^Show all/ }).click()
  await expect(row).toContainText(wider('Wide'))

  want(await lead.web.call('POST', '/v1/me/tokens', { label: wide('CLI'), workspaces: ['PA'], scopes: ['read'], expires_in_days: 30 }), 201, 'token.create')
  await page.goto('/me/tokens')
  const tok = page.getByRole('row').filter({ has: page.getByTestId('token-label') })
  await expect(tok.getByTestId('token-label')).not.toHaveText(wide('CLI'))
  await tok.getByRole('button', { name: /^Show all/ }).click()
  await expect(tok.getByTestId('token-label')).toHaveText(wide('CLI'))
})

test('a connection row shows its latest session and how many more, and lists them all on request @desktop', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const more: string[] = []
  for (let i = 0; i < 2; i++) {
    const r = want(
      await impl.connection.call('POST', '/v1/sessions', { acting_roles: { PA: 'implementer' }, install_id: impl.installId, host_label: 'box-a', client_version: '0.1.0' }),
      201,
      'session.start',
    )
    more.push(r.session.id)
  }
  await page.goto('/team?ws=PA&open=impl-1')
  const connection = page.locator('[data-testid="connection"][data-host="box-a"]')
  await expect(connection).toContainText('3 live sessions')
  // Details lists the latest, and the rest on request.
  await connection.getByRole('button', { name: 'Details' }).click()
  await expect(connection.getByTestId('live-session')).toHaveCount(1)
  await connection.getByRole('button', { name: /^\+2 more/ }).click()
  await expect(connection.getByTestId('live-session')).toHaveCount(3)
  for (const id of [impl.sessionId, ...more]) await expect(connection.getByTestId('live-session').filter({ hasText: `s_…${id.slice(-4)}` })).toHaveCount(1)
})

test('a connection row cut to its budget shows every workspace before the responsible human confirms it @desktop', async ({ leadPage: page, lead }) => {
  const keys = Array.from({ length: 30 }, (_, i) => `CW${String(i).padStart(8, '0')}`)
  want(await lead.web.call('POST', '/v1/agents', { handle: 'wide-agent' }), 201, 'agent.create')
  for (const key of keys) {
    want(await lead.web.call('POST', '/v1/workspaces', { key, name: key, admin: 'lead' }), 201, 'workspace.create')
    want(await lead.web.call('POST', `/v1/workspaces/${key}/members`, { handle: 'wide-agent', access: 'agent', roles: ['implementer'] }), 201, 'member.add')
  }
  want(await lead.web.call('POST', '/v1/agents/wide-agent/connections', { host_label: 'box-wide', workspaces: keys, scopes: ['read'], responsible: 'lead' }), 201, 'connection.add')
  const row = (await lead.web.call('GET', '/v1/connections?responsible=me')).body.connections.find((m: { host_label: string }) => m.host_label === 'box-wide')
  expect(row.workspaces_count).toBe(30)
  const more = 30 - row.workspaces.length
  expect(more).toBeGreaterThan(0)

  await page.goto('/me')
  const item = page.locator('[data-testid="my-connection"][data-host="box-wide"]')
  await expect(item).toContainText(`and ${more} more`)
  await expect(item.getByRole('button', { name: 'Confirm', exact: true })).toHaveCount(0)
  await item.getByRole('button', { name: new RegExp(`^\\+${more} more`) }).click()
  await expect(item).toContainText(keys[29])
  await item.getByRole('button', { name: 'Confirm', exact: true }).click()
  await expect(item.getByText('confirmed', { exact: true })).toBeVisible()
})

test('a session row cut to its budget shows whole on request @desktop', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const model = 'Model 漢'.padEnd(80, '漢')
  want(
    await impl.connection.call('POST', '/v1/sessions', { acting_roles: { PA: 'implementer' }, install_id: impl.installId, host_label: 'box-a', client_version: '0.1.0', model }),
    201,
    'session.start',
  )
  await page.goto('/team?ws=PA&open=impl-1')
  const connection = page.locator('[data-testid="connection"][data-host="box-a"]')
  await connection.getByRole('button', { name: 'Details' }).click()
  await connection.getByRole('button', { name: /^\+1 more/ }).click()
  await expect(connection.getByTestId('live-session')).toHaveCount(2)
  const cut = connection.getByTestId('live-session').filter({ has: page.getByTestId('show-whole') })
  await expect(cut).toHaveCount(1)
  await expect(cut).not.toContainText(model)
  await cut.getByTestId('show-whole').click()
  await expect(connection.getByTestId('live-session').filter({ hasText: model })).toHaveCount(1)
})
