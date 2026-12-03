// Playwright test p16 (r-37; BAT-180): the request card's role is Team's
// role picker, on a desktop and a phone: PA's roles, each with what the
// config lets it do and who holds it, from the role the agent asked for. A
// role the config names would be the agent's first; one nobody holds or
// names is flagged. Approving gives the role chosen. SHOTS_35D names a
// folder for the pictures (the approver's view).
import { want } from './support/api'
import { askToEnrol, request } from './support/approve'
import { undoWindow } from './support/decision'
import { expect, test } from './support/fixtures'

const shots = process.env.SHOTS_35D

test('the request card offers PA’s roles with what each allows, flags a typo, and approving gives the one chosen', async ({ leadPage: page, baton, lead }, info) => {
  const c = want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: c.config_version, config: { ...c.config, grants: { ...(c.config.grants ?? {}), finding_decline: ['keeper'] } } }), 200, 'config.change keeper declines findings')
  const ask = await askToEnrol(baton, { agent: 'coord-2', newAgent: true, host: 'box-q' })
  await undoWindow(page, 1_000)
  await page.goto(`/approve/${ask.id}`)
  const card = page.getByTestId('request-card')
  // The role sits under "Role, address and token", folded as the blend's request card draws it.
  await card.getByTestId('grant-more').locator('summary').click()
  const role = card.getByRole('combobox', { name: 'Role in PA' })
  await expect(role).toHaveValue('coordinator')
  await role.click()
  const list = card.getByRole('listbox', { name: 'Labels in use in PA' })
  // Every role in PA, the one asked for active, so Enter keeps it.
  const asked = list.getByRole('option', { name: /^coordinator/ })
  await expect(asked).toContainText('may take over a stalled claim')
  await expect(role).toHaveAttribute('aria-activedescendant', (await asked.getAttribute('id'))!)
  const keeper = list.getByRole('option', { name: /^keeper/ })
  await expect(keeper).toContainText('may decline a finding')
  await expect(keeper).toContainText('no member holds it yet')
  await expect(list.getByRole('option', { name: /held by/ }).first()).toBeVisible()
  // Each row holds its words: past the list's height the list scrolls, its rows are not squeezed.
  const squeezed = await list.getByRole('option').evaluateAll((os) => os.filter((o) => o.scrollHeight > o.clientHeight + 1).map((o) => o.getAttribute('data-role')))
  expect(squeezed).toEqual([])
  if (shots) await page.screenshot({ path: `${shots}/request-role-picker-${info.project.name}.png` })
  await keeper.click()
  await expect(role).toHaveValue('keeper')
  await expect(list).toBeHidden()
  await expect(card.getByText('Asked for coordinator. No one in PA holds keeper yet; coord-2 would be the first.')).toBeVisible()
  // A role nobody holds and the config does not name is offered as new, and flagged.
  await role.fill('keeperx')
  await expect(list.getByRole('option', { name: /^A new role “keeperx”/ })).toBeVisible()
  await expect(card.getByText('Nobody in PA holds keeperx: check the spelling.')).toBeVisible()
  await role.fill('kee')
  await list.getByRole('option', { name: /^keeper/ }).click()
  await expect(role).toHaveValue('keeper')
  await card.getByTestId('tick-new_agent').check()
  await card.getByTestId('card-code').fill(ask.userCode)
  await page.getByTestId('approve-send-bar').getByTestId('send').click()
  await expect(card.getByTestId('request-waiting')).toBeVisible({ timeout: 10_000 })
  const r = await request(lead.web, ask.id)
  expect(r.granted.workspaces).toEqual([{ workspace: 'PA', role: 'keeper' }])
})
