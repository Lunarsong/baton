// Playwright test 45 (slice 2b follow-up plan, sections 6 and 7; ruling
// 10): provisioning grants. The switch is off by default and the grant
// form appears only once an admin turns it on; the ceiling form grants a
// named agent a bounded right; the grantee's use is listed ("box-m for
// impl-4 · by coord-1"); Revoke starts with "also revoke what it made"
// ticked, and the server then revokes the connection it added and ends its
// session. The facts are the server's.
import { agentOn, BearerClient, CLIENT_VERSION, connectionPath, installID, want } from './support/api'
import { config } from './support/approve'
import { expect, test } from './support/fixtures'
import { key } from './support/ticket'

test('an admin turns grants on, grants coord-1 three uses, sees its uses, and revokes it with what it made', async ({ leadPage: page, baton, lead }) => {
  test.setTimeout(120_000)
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'provision'])
  await page.goto('/w/PA/admin/grants')
  const sw = page.getByTestId('grants-switch')
  // The kit's switch, as account.html draws one: the setting's name, and its state in the switch.
  await expect(sw).toContainText('Provisioning grants')
  await expect(sw.getByRole('switch')).not.toBeChecked()
  await expect(page.getByTestId('grant-new')).toHaveCount(0)
  // Off by default, and no grant exists: the grantee's attempt names none, and makes nothing.
  const early = await coord.session.call('POST', '/v1/provision/members', { idempotency_key: key('prov'), grant: 'g_01JA6Z3E4M7Q8R2S5T6V7W8X9Y', agent: 'impl-4', new_agent: true, workspace: 'PA', roles: ['implementer'] })
  expect(early.body.code).toBe('invalid_reference')
  expect((await lead.web.call('GET', '/v1/agents/impl-4')).status).toBe(404)

  await sw.getByRole('switch').click()
  await expect(sw.getByRole('switch')).toBeChecked({ timeout: 10_000 })
  await expect(sw).toHaveAttribute('data-on', 'true')
  expect((await config(lead.web)).config.provisioning_grants).toBe(true)

  await page.getByTestId('grant-new').click()
  const form = page.getByTestId('grant-form')
  await form.getByTestId('grant-grantee').fill('coord-1')
  await form.getByTestId('grant-form-roles').fill('implementer')
  await form.getByTestId('grant-form-new-agents').check()
  await form.getByTestId('grant-form-max').fill('3')
  await form.getByTestId('grant-form-days').fill('1')
  await page.getByTestId('grant-submit').click()
  const card = page.getByTestId('grant').first()
  await expect(card.getByTestId('grant-line')).toContainText('0 of 3 uses', { timeout: 10_000 })
  // The section's heading names its count after a comma, with no space before it.
  await expect(page.getByRole('heading', { name: 'Live grants, 1', exact: true })).toBeVisible()
  const grantId = await card.getAttribute('data-id')

  // coord-1 uses it: a new agent, then a connection for it.
  want(await coord.session.call('POST', '/v1/provision/members', { idempotency_key: key('prov'), grant: grantId, agent: 'impl-4', new_agent: true, workspace: 'PA', roles: ['implementer'] }), 201, 'provision.member_add')
  const m = want(await coord.session.call('POST', '/v1/provision/connections', { idempotency_key: key('prov'), grant: grantId, agent: 'impl-4', host_label: 'box-m', workspaces: ['PA'], scopes: ['read', 'write'] }), 201, 'provision.connection_add')
  const installId = installID()
  const enrol = want(await new BearerClient(baton, m.enrolment_code).call('POST', '/v1/enroll', { install_id: installId, host_label: 'box-m', client_version: CLIENT_VERSION }), 201, 'connection.enroll')
  const connection = new BearerClient(baton, enrol.connection_token)
  const started = want(await connection.call('POST', '/v1/sessions', { acting_roles: { PA: 'implementer' }, install_id: installId, host_label: 'box-m', client_version: CLIENT_VERSION }), 201, 'session.start')
  const session = new BearerClient(baton, started.session_token)

  await page.reload()
  await expect(card.getByTestId('grant-line')).toContainText('2 of 3 uses')
  await expect(card.getByTestId('grant-use')).toHaveCount(2)
  await expect(card.getByTestId('grant-use').filter({ hasText: 'impl-4 created and added to PA · by coord-1' })).toHaveCount(1)
  await expect(card.getByTestId('grant-use').filter({ hasText: 'box-m for impl-4 · by coord-1' })).toHaveCount(1)

  // Team says box-m came in under the grant, under its agent.
  await page.goto('/team?ws=PA&chip=agents&open=all')
  const boxM = page.locator('[data-testid="connection"][data-host="box-m"]')
  await boxM.getByRole('button', { name: 'Details', exact: true }).click()
  await expect(boxM.getByTestId('connection-came-in')).toHaveText(`under coord-1's grant g_…${grantId!.slice(-4)}, given by lead`)
  await page.goto('/w/PA/admin/grants')

  // Revoke, with "also revoke what it made" ticked from the start.
  await card.getByTestId('grant-revoke').click()
  await expect(page.getByTestId('grant-revoke-cascade')).toBeChecked()
  await page.getByTestId('grant-revoke-reason').fill('Setup done.')
  await page.getByTestId('grant-revoke-confirm').click()
  await expect(page.locator(`[data-testid="grant"][data-id="${grantId}"][data-state="live"]`)).toHaveCount(0, { timeout: 10_000 })
  expect(want(await lead.web.call('GET', connectionPath('impl-4', m.connection.id)), 200, 'connection.get').connection.revoked_at).toBeTruthy()
  expect((await session.call('GET', '/v1/workspaces/PA/board')).status).toBe(401)
  expect((await lead.web.call('GET', '/v1/workspaces/PA/members/impl-4')).status).toBe(404)
})

test('Revoke starts with "also revoke what it made" ticked', async ({ leadPage: page, lead }) => {
  await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'provision'])
  const c = await config(lead.web)
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: c.config_version, config: { ...c.config, provisioning_grants: true } }), 200, 'config.change')
  const g = want(await lead.web.call('POST', '/v1/grants', { idempotency_key: key('grant'), grantee: 'coord-1', workspaces: ['PA'], scopes: ['read', 'write'], max_count: 2, expires_in_days: 1 }), 201, 'grant.create')
  await page.goto('/w/PA/admin/grants')
  const card = page.locator(`[data-testid="grant"][data-id="${g.grant.id}"]`)
  await card.getByTestId('grant-revoke').click()
  await expect(page.getByTestId('grant-revoke-cascade')).toBeChecked()
  await page.getByTestId('grant-revoke-reason').fill('Not needed after all.')
  await page.getByTestId('grant-revoke-confirm').click()
  await expect(page.locator(`[data-testid="grant"][data-id="${g.grant.id}"]`)).toHaveCount(0, { timeout: 10_000 })
  const v = want(await lead.web.call('GET', `/v1/grants/${g.grant.id}`), 200, 'grant.get').grant
  expect(v.revoked.by.handle).toBe('lead')
  expect(v.revoke_reason).toBe('Not needed after all.')
})

test('a grant revoked without cascade still offers to undo what it made, the dialog focused on Why (findings r-08, r-36)', async ({ leadPage: page, baton, lead }) => {
  test.setTimeout(90_000)
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'provision'])
  const c = await config(lead.web)
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: c.config_version, config: { ...c.config, provisioning_grants: true } }), 200, 'config.change')
  const g = want(await lead.web.call('POST', '/v1/grants', { idempotency_key: key('grant'), grantee: 'coord-1', workspaces: ['PA'], scopes: ['read', 'write'], max_count: 2, expires_in_days: 1 }), 201, 'grant.create')
  const m = want(await coord.session.call('POST', '/v1/provision/connections', { idempotency_key: key('prov'), grant: g.grant.id, agent: 'coord-1', host_label: 'box-p', workspaces: ['PA'], scopes: ['read'] }), 201, 'provision.connection_add')
  want(await new BearerClient(baton, m.enrolment_code).call('POST', '/v1/enroll', { install_id: installID(), host_label: 'box-p', client_version: CLIENT_VERSION }), 201, 'connection.enroll')
  want(await lead.web.call('POST', `/v1/grants/${g.grant.id}/revoke`, { idempotency_key: key('revoke'), reason: 'Stop using it.', cascade: false }), 200, 'grant.revoke')

  await page.goto('/w/PA/admin/grants')
  // Ended grants fold in the kit's disclosure (round 1, R1-37).
  await page.getByTestId('grants-ended').locator('summary').click()
  const card = page.locator(`[data-testid="grant"][data-id="${g.grant.id}"]`)
  await expect(card.getByTestId('grant-live-made')).toContainText('1 thing it made is still in place')
  await card.getByTestId('grant-revoke').click()
  // Focus is on Why, not on the cascade's checkbox, which is ticked and fixed.
  await expect(page.getByTestId('grant-revoke-reason')).toBeFocused()
  await expect(page.getByTestId('grant-revoke-cascade')).toBeChecked()
  await expect(page.getByTestId('grant-revoke-cascade')).toBeDisabled()
  await page.getByTestId('grant-revoke-confirm').click()
  await expect(page.getByText('Say why: it is kept with the revocation.')).toBeVisible()
  await page.getByTestId('grant-revoke-reason').fill('Undo the connection too.')
  await page.getByTestId('grant-revoke-confirm').click()
  await expect.poll(async () => want(await lead.web.call('GET', connectionPath('coord-1', m.connection.id)), 200, 'connection.get').connection.revoked_at, { timeout: 10_000 }).toBeTruthy()
  const v = want(await lead.web.call('GET', `/v1/grants/${g.grant.id}`), 200, 'grant.get').grant
  expect(v.revoke_reason).toBe('Stop using it.')
  expect(v.live_made ?? 0).toBe(0)
})

test('an admin gives provision on the web, confirmed once at Save, and the grant form warns until a grantee connection holds it (finding r-21, R95(a)) @desktop', async ({ leadPage: page, lead }) => {
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write'])
  const c = await config(lead.web)
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: c.config_version, config: { ...c.config, provisioning_grants: true, grants: { ...(c.config.grants ?? {}), finding_decline: ['keeper'] } } }), 200, 'config.change')
  await page.goto('/w/PA/admin/grants')
  await page.getByTestId('grant-new').click()
  await page.getByTestId('grant-form').getByTestId('grant-grantee').fill('coord-1')
  await expect(page.getByTestId('grant-no-provision')).toContainText('None of coord-1')
  // A role nobody holds here is flagged, a likely typo (finding r-37).
  await page.getByTestId('grant-form').getByTestId('grant-form-roles').fill('implmenter')
  await expect(page.getByTestId('grant-form')).toContainText('Nobody here holds implmenter: check the spelling.')
  // A role the config names only as a decliner of findings is a check box, as the role picker lists it (BAT-180).
  await expect(page.getByTestId('grant-form').getByRole('checkbox', { name: 'keeper', exact: true })).toBeVisible()
  await page.keyboard.press('Escape')

  await page.goto('/team?ws=PA&open=coord-1')
  const box = page.locator('[data-testid="connection"][data-host="box-k"]')
  await box.getByRole('button', { name: 'Details', exact: true }).click()
  await box.getByTestId('connection-rescope').click()
  const dialog = page.getByRole('dialog', { name: 'Permissions of box-k' })
  // Each permission says what it does; adding provision confirms once, at Save (R95(a), revised).
  await expect(dialog.getByRole('checkbox', { name: 'provision', exact: true })).toHaveAccessibleDescription('Adds connections and agents under a grant, and makes workspaces where someone who runs the server allows it.')
  await dialog.getByRole('checkbox', { name: 'provision', exact: true }).check()
  await dialog.getByTestId('rescope-save').click()
  await expect(dialog.getByTestId('permission-confirm')).toContainText('coord-1 may add connections and agents under any grant that names it, and make workspaces where someone who runs the server allows it.')
  await dialog.getByRole('button', { name: 'Give these permissions' }).click()
  await expect(dialog).toBeHidden({ timeout: 10_000 })
  const m = want(await lead.web.call('GET', connectionPath(coord.handle, coord.connectionId)), 200, 'connection.get').connection
  expect(m.scopes).toEqual(['provision', 'read', 'write'])

  await page.goto('/w/PA/admin/grants')
  await page.getByTestId('grant-new').click()
  await page.getByTestId('grant-form').getByTestId('grant-grantee').fill('coord-1')
  await expect(page.getByTestId('grant-grantee-connections')).toContainText('box-k (provision, read, write)')
  await expect(page.getByTestId('grant-no-provision')).toHaveCount(0)
})
