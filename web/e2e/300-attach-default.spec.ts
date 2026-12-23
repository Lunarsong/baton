// Playwright test 300 (BAT-D120): a person who adds an agent sees attach
// ticked beside read and write and may untick it; the connection holds what
// the form showed. Unticking write unticks attach with it, so a connection
// left to read stores no file. Add to a workspace… starts the same for an
// agent with no connection to extend, and a connection the agent has keeps
// exactly what it holds.
import type { Locator } from '@playwright/test'
import { agentOn, want, type WebClient } from './support/api'
import { expect, test } from './support/fixtures'
import { openEnrol } from './support/team'

const PERMISSIONS = ['read', 'write', 'attach', 'decide', 'propose', 'provision']

async function ticked(form: Locator): Promise<string[]> {
  const on: string[] = []
  for (const name of PERMISSIONS) if (await form.getByRole('checkbox', { name, exact: true }).isChecked()) on.push(name)
  return on
}

/** The permissions of agent's connection on host, as the server holds them. */
async function held(lead: WebClient, agent: string, host: string): Promise<string[]> {
  const rows = want(await lead.call('GET', `/v1/connections?agent=${agent}`), 200, 'connection.list').connections as { host_label: string; scopes: string[] }[]
  return [...rows.find((c) => c.host_label === host)!.scopes].sort()
}

test('Enrol an agent starts with attach ticked, which the person may untick, and off with write', async ({ leadPage: page, lead }) => {
  want(await lead.web.call('POST', '/v1/agents', { handle: 'impl-7' }), 201, 'agent.create')
  want(await lead.web.call('POST', '/v1/workspaces/PA/members', { handle: 'impl-7', access: 'agent', roles: ['implementer'] }), 201, 'member.add')
  const cases: { host: string; untick?: string; want: string[] }[] = [
    { host: 'box-default', want: ['read', 'write', 'attach'] },
    { host: 'box-no-files', untick: 'attach', want: ['read', 'write'] },
    { host: 'box-read', untick: 'write', want: ['read'] },
  ]
  for (const c of cases) {
    await page.goto('/team?ws=PA')
    const add = await openEnrol(page)
    await add.getByLabel('Agent', { exact: true }).selectOption('impl-7')
    await expect(add.getByRole('checkbox', { name: 'attach', exact: true })).toBeChecked()
    await expect(add.getByRole('checkbox', { name: 'attach', exact: true })).toHaveAccessibleDescription(/^Attaches files and pictures to tickets and to the documents it imports/)
    expect(await ticked(add)).toEqual(['read', 'write', 'attach'])
    if (c.untick) await add.getByRole('checkbox', { name: c.untick, exact: true }).uncheck()
    expect(await ticked(add)).toEqual(c.want)
    await add.getByLabel('Host label').fill(c.host)
    await add.getByRole('button', { name: 'Add connection' }).click()
    // attach is no power: nothing more is asked.
    await expect(page.getByRole('dialog', { name: `Enrol ${c.host}` })).toBeVisible({ timeout: 10_000 })
    expect(await held(lead.web, 'impl-7', c.host)).toEqual([...c.want].sort())
  }
})

test('Add to a workspace starts a new connection with attach ticked, and leaves a connection the agent has as it is', async ({ leadPage: page, lead }) => {
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'ATLAS', name: 'Atlas', admin: 'lead' }), 201, 'workspace.create ATLAS')
  await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  want(await lead.web.call('POST', '/v1/agents', { handle: 'impl-8' }), 201, 'agent.create')
  const dialog = page.getByTestId('add-agent')
  const part = (agent: string) => dialog.locator(`[data-testid="add-agent-join"][data-agent="${agent}"]`)
  const choose = async (agent: string) => {
    await page.goto('/team?ws=ATLAS')
    await page.getByRole('button', { name: 'Add agent', exact: true }).click()
    await dialog.locator(`[data-agent="${agent}"][role="option"]`).click()
    await dialog.getByTestId('add-agent-next').click()
  }
  await choose('impl-8')
  await expect(part('impl-8')).toHaveAttribute('data-way', 'separate')
  expect(await ticked(part('impl-8'))).toEqual(['read', 'write', 'attach'])

  await choose('impl-1')
  await expect(part('impl-1')).toHaveAttribute('data-way', 'extend')
  expect(await ticked(part('impl-1'))).toEqual(['read', 'write'])
  await dialog.getByTestId('add-agent-add').click()
  await expect(dialog).toBeHidden({ timeout: 10_000 })
  expect(await held(lead.web, 'impl-1', 'box-a')).toEqual(['read', 'write'])
})
