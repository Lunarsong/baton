// Playwright test 9 (plan section 9): members: add an agent with a role
// (Add agent's A new agent…, which gives it its first connection too), invite a
// person, edit a member, and see the last admin refused. Members are on
// Team, scoped to one workspace (ruling R102); Edit and Remove are in a
// member's opened row (R121b).
import { want } from './support/api'
import { expect, test } from './support/fixtures'
import { openEnrol } from './support/team'

test('adds an agent with a role, invites a person, edits a member, and refuses to lose the last admin', async ({ leadPage: page, lead }) => {
  want(await lead.web.call('POST', '/v1/agents', { handle: 'rev-1' }), 201, 'agent.create')

  await page.goto('/team?ws=PA')
  // The page's name is its heading; its scope, PA, is the line under it (round 1, R1-10).
  await expect(page.getByRole('heading', { name: 'Team', exact: true })).toBeVisible()
  await expect(page.getByTestId('page-sub')).toContainText('PA · Project A')
  const row = (handle: string) => page.locator(`[data-testid="team-row"][data-row="${handle}"]`)
  const detail = (handle: string) => page.locator(`[data-testid="team-detail"][data-row="${handle}"]`)
  const open = async (handle: string) => {
    await row(handle).getByTestId('team-row-toggle').click()
    await expect(detail(handle)).toBeVisible()
  }

  // Add the agent with a role: Add agent, A new agent…, another agent, joining PA.
  const add = await openEnrol(page)
  await add.getByLabel('Agent', { exact: true }).selectOption({ label: 'Another agent, not in PA yet…' })
  await add.getByLabel("Agent's handle").fill('rev-1')
  await add.getByLabel('Role').fill('reviewer')
  await add.getByLabel('Host label').fill('box-r')
  await add.getByRole('button', { name: 'Add connection' }).click()
  await page.getByRole('dialog', { name: 'Enrol box-r' }).getByRole('button', { name: 'Done' }).click()
  await expect(add).toBeHidden()
  // The Agent tag beside the face, as team.html draws it (the owner's report F3).
  await expect(row('rev-1')).toContainText('Agent')
  await expect(row('rev-1')).toContainText('reviewer')
  const added = (await lead.web.call('GET', '/v1/workspaces/PA/members')).body.members.find((x: { handle: string }) => x.handle === 'rev-1')
  expect(added).toMatchObject({ access: 'agent', roles: ['reviewer'] })

  // Edit it, from its row, which opens with its new connection: a second role.
  await expect(detail('rev-1').locator('[data-testid="connection"][data-host="box-r"]')).toBeVisible()
  await detail('rev-1').getByRole('button', { name: 'Edit rev-1 in PA' }).click()
  const edit = page.getByRole('dialog', { name: 'Edit rev-1' })
  await expect(edit.getByLabel('Roles')).toHaveValue('reviewer')
  // The access follows the kind: an agent's is agent, and only agent is offered.
  await expect(edit.getByLabel('Access').locator('option')).toHaveText(['agent'])
  await edit.getByLabel('Roles').fill('reviewer, implementer')
  await edit.getByRole('button', { name: 'Save' }).click()
  await expect(edit).toBeHidden()
  await expect(detail('rev-1').getByTestId('team-membership')).toContainText('reviewer, implementer')
  await expect(row('rev-1').locator('td[data-label="Access"]')).toHaveText('PA reviewer +1')
  const m = (await lead.web.call('GET', '/v1/workspaces/PA/members')).body.members.find((x: { handle: string }) => x.handle === 'rev-1')
  expect(m).toMatchObject({ access: 'agent', roles: ['reviewer', 'implementer'] })

  // Invite a person who has an account: they join PA with the access chosen.
  want(await lead.web.call('POST', '/v1/people', { handle: 'pat' }), 201, 'person.create')
  await page.getByRole('button', { name: 'Invite a person' }).click()
  const invite = page.getByRole('dialog', { name: 'Invite a person to PA' })
  await expect(invite.getByLabel('Workspace')).toHaveCount(0)
  await invite.getByLabel('Handle').fill('pat')
  await invite.getByLabel('Access').selectOption('viewer')
  await invite.getByRole('button', { name: 'Invite' }).click()
  await expect(invite).toBeHidden()
  await expect(row('pat').locator('td[data-label="Access"]')).toHaveText('PA viewer')
  // An agent is enrolled, not invited.
  await page.getByRole('button', { name: 'Invite a person' }).click()
  await invite.getByLabel('Handle').fill('rev-1')
  await invite.getByRole('button', { name: 'Invite' }).click()
  await expect(invite).toContainText('rev-1 is an agent: enrol it instead.')
  await invite.getByRole('button', { name: 'Cancel' }).click()

  // lead is PA's only human admin: making them a member is refused, and so is removing them.
  await open('lead')
  await detail('lead').getByRole('button', { name: 'Edit lead in PA' }).click()
  const self = page.getByRole('dialog', { name: 'Edit lead' })
  await self.getByLabel('Access').selectOption('member')
  await self.getByRole('button', { name: 'Save' }).click()
  await expect(self.getByTestId('last-admin')).toBeVisible()
  await self.getByRole('button', { name: 'Cancel' }).click()
  await expect(self).toBeHidden()

  await detail('lead').getByRole('button', { name: 'Remove lead from PA' }).click()
  const remove = page.getByRole('dialog', { name: 'Remove lead from PA' })
  await remove.getByRole('button', { name: 'Remove' }).click()
  await expect(remove.getByTestId('last-admin')).toBeVisible()
  await remove.getByRole('button', { name: 'Cancel' }).click()

  await expect(row('lead')).toContainText('admin')
  const leadRow = (await lead.web.call('GET', '/v1/workspaces/PA/members')).body.members.find((x: { handle: string }) => x.handle === 'lead')
  expect(leadRow.access).toBe('admin')

  // Removing the agent works, and its row goes.
  await detail('rev-1').getByRole('button', { name: 'Remove rev-1 from PA' }).click()
  await page.getByRole('dialog', { name: 'Remove rev-1 from PA' }).getByRole('button', { name: 'Remove' }).click()
  await expect(row('rev-1')).toHaveCount(0)
})
