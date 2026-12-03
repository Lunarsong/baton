// Playwright test 11 (plan section 9): tokens: create one, see its last use
// straight after an API call (token.list includes uses not yet flushed),
// revoke it, and the next call gets 401. A personal token only starts
// human CLI sessions, so its API call is session.start.
import { BearerClient, installID, want } from './support/api'
import { expect, test } from './support/fixtures'

test('creates a personal token, shows its last use at once, and revokes it', async ({ leadPage: page, baton }) => {
  await page.goto('/me/tokens')
  await expect(page.getByRole('heading', { name: 'Personal tokens' })).toBeVisible()
  await page.getByRole('button', { name: 'Create token' }).first().click()
  const create = page.getByRole('dialog', { name: 'Create a personal token' })
  await create.getByLabel('Label').fill('laptop CLI')
  await create.getByRole('checkbox', { name: /^PA/ }).check()
  await create.getByRole('button', { name: 'Create token' }).click()

  const shown = page.getByRole('dialog', { name: 'Token “laptop CLI”' })
  const token = (await shown.getByTestId('personal-token').textContent())?.trim() ?? ''
  expect(token).toMatch(/^bt_p_[0-9A-Z]+$/)
  await shown.getByRole('button', { name: 'Done' }).click()
  await expect(page.getByTestId('personal-token')).toHaveCount(0)
  const row = page.getByRole('row').filter({ hasText: 'laptop CLI' })
  await expect(row.getByTestId('token-last-use')).toHaveText('never')

  // A human CLI session started with the token: its use shows straight away.
  const cli = new BearerClient(baton, token)
  const install = installID()
  const started = want(
    await cli.call('POST', '/v1/sessions', { acting_roles: { PA: 'owner' }, install_id: install, host_label: 'box-d', client_version: '0.1.0' }),
    201,
    'session.start',
  )
  const session = new BearerClient(baton, started.session_token)
  want(await session.call('GET', '/v1/tickets/PA-1'), 200, 'ticket.get')
  await page.reload()
  await expect(row.getByTestId('token-last-use')).toHaveText(`just now from 127.0.0.1 · install ${install}`)

  // Revoke it: the token and the session it started stop working.
  await row.getByRole('button', { name: 'Revoke' }).click()
  const revoke = page.getByRole('dialog', { name: 'Revoke “laptop CLI”' })
  await revoke.getByLabel('Reason').fill('The laptop was lost')
  await revoke.getByRole('button', { name: 'Revoke token' }).click()
  await expect(revoke).toBeHidden()
  await expect(page.getByText('Token revoked; 1 session ended.')).toBeVisible()
  await expect(row).toContainText('revoked')
  await expect(row.getByRole('button', { name: 'Revoke' })).toHaveCount(0)

  const after = await session.call('GET', '/v1/tickets/PA-1')
  expect(after.status).toBe(401)
  expect(after.body.code).toBe('session_ended')
  expect(after.body.end_reason).toBe('token_revoked')
  const again = await cli.call('POST', '/v1/sessions', { acting_roles: { PA: 'owner' }, install_id: install, host_label: 'box-d', client_version: '0.1.0' })
  expect(again.status).toBe(401)
  expect(again.body.code).toBe('token_revoked')
})
