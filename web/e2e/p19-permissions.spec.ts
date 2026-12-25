// Playwright test p19 (the polish batch, round 0's second stage; ruling
// R95(a) as revised): each permission says what it does under its
// checkbox, and adding decide, propose or provision confirms once, at Save,
// in the same dialog: each added power in plain words, then "Give these
// permissions" or Cancel. Taking one away asks nothing more. On the
// request card, decide is said as its consequence and confirmed by Approve
// (42 and 43 cover that).
import { agentOn, connectionPath, want } from './support/api'
import { expect, test } from './support/fixtures'
import { openEnrol } from './support/team'

test('Edit permissions: helper text under each, one confirmation when decide is added, none when one is taken away', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  await page.goto('/team?ws=PA&open=impl-1')
  const box = page.locator('[data-testid="connection"][data-host="box-a"]')
  await box.getByRole('button', { name: 'Details', exact: true }).click()
  await box.getByTestId('connection-rescope').click()
  const dialog = page.getByRole('dialog', { name: 'Permissions of box-a' })
  const decide = dialog.getByRole('checkbox', { name: 'decide', exact: true })
  await expect(decide).toHaveAccessibleDescription('Answers the decisions its roles cover; decisions only humans may answer stay refused.')
  // No second checkbox appears for decide: one checkbox per permission,
  // attach among them (slice 4, ruling 36).
  await decide.check()
  await expect(dialog.getByRole('checkbox')).toHaveCount(6)
  await expect(dialog.getByRole('checkbox', { name: 'attach', exact: true })).toBeVisible()

  // Save asks once, naming the power in words; Cancel goes back to the choice.
  await dialog.getByTestId('rescope-save').click()
  const confirm = dialog.getByTestId('permission-confirm')
  await expect(confirm).toContainText('Give impl-1 this permission?')
  await expect(confirm).toContainText('decide: impl-1 may answer the decisions its roles cover. Decisions only humans may answer stay refused.')
  await expect(confirm).toBeFocused()
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(confirm).toHaveCount(0)
  await expect(dialog).toBeVisible()
  await expect(decide).toBeChecked()
  expect(want(await lead.web.call('GET', connectionPath(impl.handle, impl.connectionId)), 200, 'connection.get').connection.scopes).toEqual(['read', 'write'])

  // Confirmed, it is saved.
  await dialog.getByTestId('rescope-save').click()
  await dialog.getByRole('button', { name: 'Give these permissions' }).click()
  await expect(dialog).toBeHidden({ timeout: 10_000 })
  expect(want(await lead.web.call('GET', connectionPath(impl.handle, impl.connectionId)), 200, 'connection.get').connection.scopes).toEqual(['decide', 'read', 'write'])

  // Taking decide away asks nothing more, and says the live sessions end.
  await box.getByTestId('connection-rescope').click()
  await dialog.getByRole('checkbox', { name: 'decide', exact: true }).uncheck()
  await expect(dialog.getByTestId('rescope-narrowing')).toContainText('Taking away decide ends box-a')
  await dialog.getByTestId('rescope-save').click()
  await expect(dialog).toBeHidden({ timeout: 10_000 })
  await expect(dialog.getByTestId('permission-confirm')).toHaveCount(0)
  expect(want(await lead.web.call('GET', connectionPath(impl.handle, impl.connectionId)), 200, 'connection.get').connection.scopes).toEqual(['read', 'write'])
})

test('Enrol an agent with propose confirms once before the code is shown', async ({ leadPage: page, lead }) => {
  want(await lead.web.call('POST', '/v1/agents', { handle: 'coord-1' }), 201, 'agent.create')
  want(await lead.web.call('POST', '/v1/workspaces/PA/members', { handle: 'coord-1', access: 'agent', roles: ['coordinator'] }), 201, 'member.add')
  await page.goto('/team?ws=PA')
  const add = await openEnrol(page)
  await expect(add.getByLabel('Agent', { exact: true })).toHaveValue('coord-1')
  await add.getByLabel('Host label').fill('box-p')
  await add.getByRole('checkbox', { name: 'propose', exact: true }).check()
  await add.getByRole('button', { name: 'Add connection' }).click()
  await expect(add.getByTestId('permission-confirm')).toContainText('propose: coord-1 may put admin changes in front of humans to approve.')
  await add.getByRole('button', { name: 'Give these permissions' }).click()
  await expect(page.getByRole('dialog', { name: 'Enrol box-p' })).toBeVisible({ timeout: 10_000 })
  const m = (await lead.web.call('GET', '/v1/connections?workspace=PA')).body.connections.find((x: { host_label: string }) => x.host_label === 'box-p')
  expect(m.scopes).toEqual(['attach', 'propose', 'read', 'write'])
})
